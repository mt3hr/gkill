package semantic

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// ggufReader は、書いたファイルを、llama.cpp と同じ順に読む。
type ggufReader struct {
	t       *testing.T
	content []byte
	at      int
}

func (r *ggufReader) take(size int) []byte {
	r.at += size
	return r.content[r.at-size : r.at]
}
func (r *ggufReader) uint32() uint32 { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *ggufReader) uint64() int    { return int(binary.LittleEndian.Uint64(r.take(8))) }
func (r *ggufReader) text() string   { return string(r.take(r.uint64())) }

func (r *ggufReader) value(kind uint32) any {
	switch kind {
	case ggufUint32:
		return r.uint32()
	case ggufInt32:
		return int32(r.uint32())
	case ggufFloat32:
		return math.Float32frombits(r.uint32())
	case ggufBool:
		return r.take(1)[0] != 0
	case ggufString:
		return r.text()
	case ggufArray:
		kind, values := r.uint32(), []any{}
		for range r.uint64() {
			values = append(values, r.value(kind))
		}
		return values
	}
	r.t.Fatalf("値の種類 = %d", kind)
	return nil
}

func float16value(bits uint16) float64 {
	exponent, fraction := int(bits>>10&0x1f), float64(bits&0x3ff)
	value := math.Ldexp(1+fraction/1024, exponent-15)
	if exponent == 0 {
		value = math.Ldexp(fraction, -24)
	}
	if bits&0x8000 != 0 {
		return -value
	}
	return value
}

// 書いたファイルに、元のモデルと同じ寸法・言葉・重みが、llama.cpp の読む場所に入っている。
func TestWriteGGUF(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	path := filepath.Join(t.TempDir(), "model.gguf")
	for range 2 { // 前に書いたものがあっても、書き直せる
		if err := model.WriteGGUF(t.Context(), path); err != nil {
			t.Fatal(err)
		}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r := &ggufReader{t: t, content: content}
	if magic, version := string(r.take(4)), r.uint32(); magic != "GGUF" || version != 3 {
		t.Fatalf("先頭 = %q %d", magic, version)
	}
	tensorCount, settingCount := r.uint64(), r.uint64()
	settings := map[string]any{}
	for range settingCount {
		name := r.text()
		settings[name] = r.value(r.uint32())
	}
	c := model.config
	for name, want := range map[string]any{
		"general.architecture":                         "modern-bert",
		"modern-bert.embedding_length":                 uint32(c.Dim),
		"modern-bert.block_count":                      uint32(c.Layers),
		"modern-bert.attention.sliding_window":         uint32(c.LocalWindow),
		"modern-bert.attention.sliding_window_pattern": uint32(c.GlobalEvery),
		"modern-bert.rope.freq_base":                   float32(c.GlobalTheta),
		"modern-bert.rope.freq_base_swa":               float32(c.LocalTheta),
		"modern-bert.attention.causal":                 false,
		"tokenizer.ggml.eos_token_id":                  uint32(c.EOS),
	} {
		if settings[name] != want {
			t.Errorf("%s = %v, want %v", name, settings[name], want)
		}
	}
	tokens, kinds := settings["tokenizer.ggml.tokens"].([]any), settings["tokenizer.ggml.token_type"].([]any)
	if id := model.tokenizer.pieces["買い物"]; len(tokens) != c.Vocab || tokens[id] != "買い物" || kinds[id] != ggufTokenNormal {
		t.Errorf("言葉の表: %d 個、%v", len(tokens), tokens[id])
	}
	if id := model.tokenizer.byteIDs[0x41]; tokens[id] != "<0x41>" || kinds[id] != ggufTokenByte {
		t.Errorf("バイトの言葉 = %v %v", tokens[id], kinds[id])
	}

	type entry struct {
		name         string
		size         int
		kind         uint32
		offset       int
		firstDimSize int
	}
	entries := []entry{}
	for range tensorCount {
		e := entry{name: r.text(), size: 1}
		for i := range r.uint32() {
			dim := r.uint64()
			if e.size *= dim; i == 0 {
				e.firstDimSize = dim
			}
		}
		e.kind, e.offset = r.uint32(), r.uint64()
		entries = append(entries, e)
	}
	base, end := align(r.at), 0
	read := func(name string) (values []float32, firstDimSize int) {
		for _, e := range entries {
			if e.name != name {
				continue
			}
			bytes := map[uint32]int{ggufTensorF32: 4, ggufTensorF16: 2}[e.kind]
			if e.offset%ggufAlignment != 0 {
				t.Errorf("%s の場所 = %d", name, e.offset)
			}
			end = max(end, align(base+e.offset+e.size*bytes))
			for i := range e.size {
				b := content[base+e.offset+i*bytes:]
				if e.kind == ggufTensorF16 {
					values = append(values, float32(float16value(binary.LittleEndian.Uint16(b))))
				} else {
					values = append(values, math.Float32frombits(binary.LittleEndian.Uint32(b)))
				}
			}
			return values, e.firstDimSize
		}
		t.Fatalf("%s が無い", name)
		return nil, 0
	}
	last := model.layers[c.Layers-1]
	for name, want := range map[string]struct {
		values       []float32
		firstDimSize int
	}{
		"token_embd_norm.weight":   {model.embeddingNorm, c.Dim},
		"output_norm.weight":       {model.finalNorm, c.Dim},
		"blk.3.attn_norm.weight":   {last.attentionNorm, c.Dim},
		"blk.3.attn_qkv.weight":    {last.qkv, c.Dim},
		"blk.3.attn_output.weight": {last.attentionOut, c.Dim},
		"blk.3.ffn_norm.weight":    {last.mlpNorm, c.Dim},
		"blk.3.ffn_up.weight":      {last.mlpIn, c.Dim},
		"blk.3.ffn_down.weight":    {last.mlpOut, c.FFN},
	} {
		got, firstDimSize := read(name)
		if firstDimSize != want.firstDimSize || !slices.EqualFunc(got, want.values, func(a, b float32) bool { return math.Abs(float64(a-b)) <= max(math.Abs(float64(b))/2000, 1.0/(1<<25)) }) {
			t.Errorf("%s が元の重みと違う（%d 個、並び %d）", name, len(got), firstDimSize)
		}
	}
	if embeddings, _ := read("token_embd.weight"); len(embeddings) != c.Vocab*c.Dim {
		t.Errorf("言葉の重み = %d 個", len(embeddings))
	}
	for _, e := range entries {
		read(e.name)
		if e.name == "blk.0.attn_norm.weight" {
			t.Error("最初の層に無いはずの重みを書いた")
		}
	}
	if end != len(content) {
		t.Errorf("ファイルの大きさ = %d, want %d", len(content), end)
	}
}

// 途中で止めたら、書きかけのファイルを残さない。
func TestWriteGGUFLeavesNothingWhenCanceled(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	if err := model.WriteGGUF(ctx, filepath.Join(dir, "model.gguf")); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("残ったファイル = %v, %v", entries, err)
	}
}

func TestDocumentTokens(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	for _, want := range readExpected(t, tinyModelDir) {
		if got := model.DocumentTokens(want.Text); !slices.Equal(got, want.IDs) {
			t.Errorf("%q: ids = %v, want %v", want.Text, got, want.IDs)
		}
	}
}

func TestFloat16bits(t *testing.T) {
	for bits := range uint16(0x7c00) { // 表せる値は、全部そのまま戻る
		value := float32(float16value(bits))
		if got := float16bits(value); got != bits {
			t.Fatalf("%v = %#x, want %#x", value, got, bits)
		}
		if got := float16bits(-value); got != bits|0x8000 {
			t.Fatalf("%v = %#x, want %#x", -value, got, bits|0x8000)
		}
	}
	for value, want := range map[float32]uint16{
		1 + 1.0/2048:       0x3c00, // 真ん中は、末尾が偶数のほう
		1 + 3.0/2048:       0x3c02,
		1 + 1.1/2048:       0x3c01,
		2 - 1.0/4096:       0x4000, // 桁が上がる
		1.0 / (1 << 26):    0,
		3.0 / (1 << 25):    2,
		(1 - 1e-6) / 16384: 0x0400,
	} {
		if got := float16bits(value); got != want {
			t.Errorf("%v = %#x, want %#x", value, got, want)
		}
	}
}
