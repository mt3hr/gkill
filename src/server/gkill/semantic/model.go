package semantic

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

// モデルのフォルダーに要るファイル。配布元の名前のまま置く。
const (
	ConfigFileName    = "config.json"
	TokenizerFileName = "tokenizer.model"
	WeightsFileName   = "model.safetensors"
)

// FileNames はモデルのフォルダーに要るファイルの一覧。
var FileNames = []string{ConfigFileName, TokenizerFileName, WeightsFileName}

// maxWeightsHeaderBytes は重みのファイルの目次の上限。破損したファイルで巨大なメモリを確保しないため。
const maxWeightsHeaderBytes = 16 << 20

// config は config.json のうち計算に使う値。
type config struct {
	ModelType     string  `json:"model_type"`
	Dim           int     `json:"hidden_size"`
	Heads         int     `json:"num_attention_heads"`
	Layers        int     `json:"num_hidden_layers"`
	FFN           int     `json:"intermediate_size"`
	Vocab         int     `json:"vocab_size"`
	MaxPositions  int     `json:"max_position_embeddings"`
	LocalWindow   int     `json:"local_attention"`
	GlobalEvery   int     `json:"global_attn_every_n_layers"`
	GlobalTheta   float64 `json:"global_rope_theta"`
	LocalTheta    float64 `json:"local_rope_theta"`
	NormEpsilon   float64 `json:"norm_eps"`
	BOS           int32   `json:"bos_token_id"`
	EOS           int32   `json:"eos_token_id"`
	Activation    string  `json:"hidden_activation"`
	AttentionBias bool    `json:"attention_bias"`
	MLPBias       bool    `json:"mlp_bias"`
	NormBias      bool    `json:"norm_bias"`
}

func loadConfig(path string) (config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return config{}, fmt.Errorf("error at read model config: %w", err)
	}
	c := config{}
	if err := json.Unmarshal(b, &c); err != nil {
		return config{}, fmt.Errorf("error at parse model config: %w", err)
	}
	// 形が違うモデルを読むと、エラーも出ずにでたらめな近さが返る。計算できる形だけを通す
	supported := c.ModelType == "modernbert" && c.Activation == "gelu" &&
		!c.AttentionBias && !c.MLPBias && !c.NormBias &&
		c.Layers > 0 && c.FFN > 0 && c.FFN%2 == 0 && c.Vocab > 0 && c.Heads > 0 &&
		c.Dim > 0 && c.Dim%4 == 0 && c.Dim%(c.Heads*2) == 0 &&
		c.MaxPositions > 0 && c.LocalWindow > 0 && c.GlobalEvery > 0 &&
		c.GlobalTheta > 1 && c.LocalTheta > 1 && c.NormEpsilon > 0 &&
		c.BOS >= 0 && int(c.BOS) < c.Vocab && c.EOS >= 0 && int(c.EOS) < c.Vocab
	if !supported {
		return config{}, errors.New("unsupported semantic model config")
	}
	return c, nil
}

type layer struct {
	attentionNorm []float32 // 最初の層には無い
	qkv           []float32
	attentionOut  []float32
	mlpNorm       []float32
	mlpIn         []float32
	mlpOut        []float32
}

// rotary は「何番目の言葉か」を混ぜるための cos / sin の表（位置 × headDim/2）。
type rotary struct{ cos, sin []float32 }

// Model は読み込んだモデル。読み込んだ後は書き換えないので、同時に何本でも計算できる。
//
// 言葉の表（全体の半分以上を占める）はメモリに載せず、要る行だけをファイルから読む。
// そのため使い終わったら Close すること（Windows では、開いている間はファイルを消せない）。
type Model struct {
	config    config
	maxTokens int
	tokenizer *tokenizer

	weights         *os.File
	embeddingOffset int64
	// offsets は、重みの名前 → ファイルの中の場所
	offsets map[string]int64

	embeddingNorm []float32
	finalNorm     []float32
	layers        []layer
	globalRotary  rotary
	localRotary   rotary
}

// Load はフォルダー dir のモデルを読み込む。
func Load(dir string) (*Model, error) {
	c, err := loadConfig(filepath.Join(dir, ConfigFileName))
	if err != nil {
		return nil, err
	}
	tokenizer, err := loadTokenizer(filepath.Join(dir, TokenizerFileName))
	if err != nil {
		return nil, err
	}
	if len(tokenizer.scores) > c.Vocab {
		return nil, errors.New("tokenizer does not match the semantic model")
	}
	weights, err := os.Open(filepath.Join(dir, WeightsFileName))
	if err != nil {
		return nil, fmt.Errorf("error at open model weights: %w", err)
	}
	m := &Model{config: c, maxTokens: min(maxTokens, c.MaxPositions), tokenizer: tokenizer, weights: weights}
	if err := m.loadWeights(); err != nil {
		return nil, errors.Join(err, weights.Close())
	}
	headDim := c.Dim / c.Heads
	m.globalRotary = newRotary(c.GlobalTheta, m.maxTokens, headDim)
	m.localRotary = newRotary(c.LocalTheta, m.maxTokens, headDim)
	return m, nil
}

// Close はモデルのファイルを閉じる。計算中に呼ばないこと。
func (m *Model) Close() error {
	return m.weights.Close()
}

// Dim はベクトルの長さ（要素の数）。
func (m *Model) Dim() int {
	return m.config.Dim
}

// tensorInfo は safetensors の目次の1件。
type tensorInfo struct {
	DType   string   `json:"dtype"`
	Offsets [2]int64 `json:"data_offsets"`
}

func (m *Model) loadWeights() error {
	info, err := m.weights.Stat()
	if err != nil {
		return fmt.Errorf("error at stat model weights: %w", err)
	}
	var headerBytes uint64
	if err := binary.Read(m.weights, binary.LittleEndian, &headerBytes); err != nil {
		return fmt.Errorf("error at read model weights header: %w", err)
	}
	if headerBytes > maxWeightsHeaderBytes {
		return errors.New("model weights header is too large")
	}
	header := make([]byte, headerBytes)
	if _, err := io.ReadFull(m.weights, header); err != nil {
		return fmt.Errorf("error at read model weights header: %w", err)
	}
	// 目次には "__metadata__" という形の違う項目も入るので、使う名前だけを後から読む
	tensors := map[string]json.RawMessage{}
	if err := json.Unmarshal(header, &tensors); err != nil {
		return fmt.Errorf("error at parse model weights header: %w", err)
	}
	base := int64(8 + headerBytes)
	m.offsets = map[string]int64{}
	locate := func(name string, size int) (int64, error) {
		tensor := tensorInfo{}
		if err := json.Unmarshal(tensors[name], &tensor); err != nil {
			return 0, fmt.Errorf("error at find model weight %s: %w", name, err)
		}
		if tensor.DType != "F32" || tensor.Offsets[0] < 0 ||
			tensor.Offsets[1]-tensor.Offsets[0] != int64(size)*4 || base+tensor.Offsets[1] > info.Size() {
			return 0, fmt.Errorf("unexpected shape of model weight %s", name)
		}
		m.offsets[name] = base + tensor.Offsets[0]
		return m.offsets[name], nil
	}
	var errs []error
	read := func(name string, size int) []float32 {
		offset, err := locate(name, size)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		b := make([]byte, size*4)
		if _, err := m.weights.ReadAt(b, offset); err != nil {
			errs = append(errs, fmt.Errorf("error at read model weight %s: %w", name, err))
			return nil
		}
		values := make([]float32, size)
		decodeFloat32s(values, b)
		return values
	}

	c := m.config
	if m.embeddingOffset, err = locate("embeddings.tok_embeddings.weight", c.Vocab*c.Dim); err != nil {
		return err
	}
	m.embeddingNorm = read("embeddings.norm.weight", c.Dim)
	m.finalNorm = read("final_norm.weight", c.Dim)
	m.layers = make([]layer, c.Layers)
	for i := range m.layers {
		prefix := fmt.Sprintf("layers.%d.", i)
		l := &m.layers[i]
		if i > 0 {
			l.attentionNorm = read(prefix+"attn_norm.weight", c.Dim)
		}
		l.qkv = read(prefix+"attn.Wqkv.weight", 3*c.Dim*c.Dim)
		l.attentionOut = read(prefix+"attn.Wo.weight", c.Dim*c.Dim)
		l.mlpNorm = read(prefix+"mlp_norm.weight", c.Dim)
		l.mlpIn = read(prefix+"mlp.Wi.weight", 2*c.FFN*c.Dim)
		l.mlpOut = read(prefix+"mlp.Wo.weight", c.Dim*c.FFN)
	}
	return errors.Join(errs...)
}

func decodeFloat32s(dst []float32, src []byte) {
	for i := range dst {
		dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(src[i*4:]))
	}
}

func newRotary(theta float64, positions int, headDim int) rotary {
	half := headDim / 2
	r := rotary{cos: make([]float32, positions*half), sin: make([]float32, positions*half)}
	for p := range positions {
		for j := range half {
			angle := float64(p) / math.Pow(theta, float64(2*j)/float64(headDim))
			r.cos[p*half+j], r.sin[p*half+j] = float32(math.Cos(angle)), float32(math.Sin(angle))
		}
	}
	return r
}

func (m *Model) tokenize(text string) []int32 {
	return m.tokenizer.encode(text, m.config.BOS, m.config.EOS, m.maxTokens)
}

// embed は1つの文を計算する。長い文は秒単位でかかるので、層の境目で ctx を見る。
func (m *Model) embed(ctx context.Context, text string) ([]float32, error) {
	c := m.config
	ids := m.tokenize(text)
	n, dim, ffn := len(ids), c.Dim, c.FFN

	x := make([]float32, n*dim)
	row := make([]byte, dim*4)
	for i, id := range ids {
		if _, err := m.weights.ReadAt(row, m.embeddingOffset+int64(id)*int64(len(row))); err != nil {
			return nil, fmt.Errorf("error at read token embedding: %w", err)
		}
		decodeFloat32s(x[i*dim:(i+1)*dim], row)
	}
	layerNorm(x, x, m.embeddingNorm, c.NormEpsilon)

	normalized, output := make([]float32, n*dim), make([]float32, n*dim)
	qkv, attended := make([]float32, n*3*dim), make([]float32, n*dim)
	gates, hidden := make([]float32, n*2*ffn), make([]float32, n*ffn)
	scores := make([]float32, n)
	for i := range m.layers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		l := &m.layers[i]
		input := x
		if l.attentionNorm != nil {
			layerNorm(normalized, x, l.attentionNorm, c.NormEpsilon)
			input = normalized
		}
		multiply(qkv, input, l.qkv, n, dim, 3*dim)
		// 何層かに1つだけ文の全体を見て、残りは前後の近くだけを見る
		table, window := &m.localRotary, c.LocalWindow/2
		if i%c.GlobalEvery == 0 {
			table, window = &m.globalRotary, n
		}
		m.attend(attended, qkv, scores, table, window)
		multiply(output, attended, l.attentionOut, n, dim, dim)
		for j, v := range output {
			x[j] += v
		}

		layerNorm(normalized, x, l.mlpNorm, c.NormEpsilon)
		multiply(gates, normalized, l.mlpIn, n, dim, 2*ffn)
		for t := range n {
			a, b := gates[t*2*ffn:t*2*ffn+ffn], gates[t*2*ffn+ffn:(t+1)*2*ffn]
			y := hidden[t*ffn : (t+1)*ffn]
			for j := range y {
				y[j] = gelu(a[j]) * b[j]
			}
		}
		multiply(output, hidden, l.mlpOut, n, ffn, dim)
		for j, v := range output {
			x[j] += v
		}
	}
	layerNorm(x, x, m.finalNorm, c.NormEpsilon)
	return averageToUnitLength(x, dim)
}

// attend は、言葉どうしがどれだけ関係するかの重みで混ぜた結果を dst へ書く。qkv は書き換える。
func (m *Model) attend(dst, qkv, scores []float32, table *rotary, window int) {
	dim, heads := m.config.Dim, m.config.Heads
	headDim := dim / heads
	half := headDim / 2
	n := len(scores)
	for t := range n {
		cos, sin := table.cos[t*half:(t+1)*half], table.sin[t*half:(t+1)*half]
		for h := range 2 * heads { // 回すのは q と k だけ（v はそのまま）
			v := qkv[t*3*dim+h*headDim : t*3*dim+(h+1)*headDim]
			a, b := v[:half], v[half:]
			for j := range cos {
				p, q := a[j], b[j]
				a[j], b[j] = p*cos[j]-q*sin[j], q*cos[j]+p*sin[j]
			}
		}
	}
	scale := float32(1 / math.Sqrt(float64(headDim)))
	clear(dst)
	for h := range heads {
		for t := range n {
			from, to := max(0, t-window), min(n, t+window+1)
			q := qkv[t*3*dim+h*headDim : t*3*dim+(h+1)*headDim]
			top := float32(math.Inf(-1))
			for u := from; u < to; u++ {
				k := u*3*dim + dim + h*headDim
				scores[u] = Dot(q, qkv[k:k+headDim]) * scale
				top = max(top, scores[u])
			}
			sum := float32(0)
			for u := from; u < to; u++ {
				scores[u] = float32(math.Exp(float64(scores[u] - top)))
				sum += scores[u]
			}
			out := dst[t*dim+h*headDim : t*dim+(h+1)*headDim]
			for u := from; u < to; u++ {
				p := scores[u] / sum
				if p < 1e-9 { // 足しても結果が変わらない
					continue
				}
				k := u*3*dim + 2*dim + h*headDim
				v := qkv[k : k+headDim][:len(out)]
				for j := range out {
					out[j] += p * v[j]
				}
			}
		}
	}
}

func averageToUnitLength(x []float32, dim int) ([]float32, error) {
	out := make([]float32, dim)
	for t := 0; t < len(x); t += dim {
		for j, v := range x[t : t+dim] {
			out[j] += v
		}
	}
	squares := 0.0
	for _, v := range out {
		squares += float64(v) * float64(v)
	}
	if !(squares > 0) || math.IsInf(squares, 0) {
		// 重みが破損していると NaN になる。そのまま返すと、どの文とも「近くない」になって気付けない
		return nil, errors.New("semantic model returned an invalid vector")
	}
	scale := float32(1 / math.Sqrt(squares))
	for j := range out {
		out[j] *= scale
	}
	return out, nil
}
