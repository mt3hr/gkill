package semantic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
)

// GGUFVersion は WriteGGUF の書き方のバージョン。書く中身を変えたら上げる（前に書いたファイルを使い続けないように）。
const GGUFVersion = 1

// ggufArchitecture は、llama.cpp での、このモデルの形の名前。
const ggufArchitecture = "modern-bert"

// GGUF の値の種類と、重みの精度の番号。
const (
	ggufUint32  uint32 = 4
	ggufInt32   uint32 = 5
	ggufFloat32 uint32 = 6
	ggufBool    uint32 = 7
	ggufString  uint32 = 8
	ggufArray   uint32 = 9

	ggufTensorF32 uint32 = 0
	ggufTensorF16 uint32 = 1

	ggufFileTypeMostlyF16 uint32 = 1
	ggufPoolingMean       uint32 = 1
	ggufAlignment                = 32
)

// llama.cpp での、言葉の種類の番号。
const (
	ggufTokenNormal int32 = 1
	ggufTokenUnused int32 = 5
	ggufTokenByte   int32 = 6
)

// DocumentTokens は、記録の文を EmbedDocument と同じように分けた番号の列を返す。
// GPU で計算するプログラム（semantic_engine）には、文ではなくこれを渡す。分け方の違いで値がずれないようにするため。
func (m *Model) DocumentTokens(text string) []int32 {
	return m.tokenize(documentPrefix + text)
}

// ggufTensor は、書き出す重みの1つ。
type ggufTensor struct {
	name string
	// source は、元のファイル（WeightsFileName）での名前
	source string
	// rows が 0 なら、columns 個の並び。そうでなければ rows × columns の表
	rows, columns int
}

func (t ggufTensor) size() int { return max(1, t.rows) * t.columns }

// precision は、大きい表だけを16ビットにする。計算の結果は、32ビットのままのときと変わらない（ADR-0136 のベンチ）。
func (t ggufTensor) precision() (kind uint32, bytes int) {
	if t.rows > 0 {
		return ggufTensorF16, 2
	}
	return ggufTensorF32, 4
}

func (m *Model) ggufTensors() []ggufTensor {
	c := m.config
	tensors := []ggufTensor{
		{"token_embd.weight", "embeddings.tok_embeddings.weight", c.Vocab, c.Dim},
		{"token_embd_norm.weight", "embeddings.norm.weight", 0, c.Dim},
		{"output_norm.weight", "final_norm.weight", 0, c.Dim},
	}
	for i := range c.Layers {
		to, from := fmt.Sprintf("blk.%d.", i), fmt.Sprintf("layers.%d.", i)
		if i > 0 { // 最初の層には無い
			tensors = append(tensors, ggufTensor{to + "attn_norm.weight", from + "attn_norm.weight", 0, c.Dim})
		}
		tensors = append(tensors,
			ggufTensor{to + "attn_qkv.weight", from + "attn.Wqkv.weight", 3 * c.Dim, c.Dim},
			ggufTensor{to + "attn_output.weight", from + "attn.Wo.weight", c.Dim, c.Dim},
			ggufTensor{to + "ffn_norm.weight", from + "mlp_norm.weight", 0, c.Dim},
			ggufTensor{to + "ffn_up.weight", from + "mlp.Wi.weight", 2 * c.FFN, c.Dim},
			ggufTensor{to + "ffn_down.weight", from + "mlp.Wo.weight", c.Dim, c.FFN},
		)
	}
	return tensors
}

// WriteGGUF は、このモデルを llama.cpp が読む形（GGUF）で path に書く。
// 書き終えてから名前を変えるので、途中で止まっても、書きかけのファイルが path に残ることはない。
func (m *Model) WriteGGUF(ctx context.Context, path string) (err error) {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("error at create gguf file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = file.Close() // 閉じた後なら、エラーになるだけ
			_ = os.Remove(file.Name())
		}
	}()
	w := bufio.NewWriterSize(file, 1<<20)
	if err := m.writeGGUF(ctx, w); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("error at write gguf file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("error at close gguf file: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("error at rename gguf file: %w", err)
	}
	return nil
}

func (m *Model) writeGGUF(ctx context.Context, w io.Writer) error {
	tensors := m.ggufTensors()
	count, settings := m.ggufSettings()

	header := &bytes.Buffer{}
	header.WriteString("GGUF")
	put(header, uint32(3), uint64(len(tensors)), uint64(count))
	header.Write(settings)
	offset := 0
	for _, t := range tensors {
		putString(header, t.name)
		if t.rows > 0 {
			put(header, uint32(2), uint64(t.columns), uint64(t.rows)) // 細かいほうが先
		} else {
			put(header, uint32(1), uint64(t.columns))
		}
		kind, bytes := t.precision()
		put(header, kind, uint64(offset))
		offset = align(offset + t.size()*bytes)
	}
	header.Write(make([]byte, align(header.Len())-header.Len()))
	if _, err := w.Write(header.Bytes()); err != nil {
		return fmt.Errorf("error at write gguf header: %w", err)
	}
	for _, t := range tensors {
		if err := m.writeGGUFTensor(ctx, w, t); err != nil {
			return fmt.Errorf("error at write gguf weight %s: %w", t.name, err)
		}
	}
	return nil
}

// ggufSettings は、モデルの寸法と言葉の表を書いたものと、その項目の数を返す。
func (m *Model) ggufSettings() (count int, content []byte) {
	b := &bytes.Buffer{}
	add := func(name string, kind uint32, values ...any) {
		count++
		putString(b, name)
		put(b, kind)
		for _, value := range values {
			if text, ok := value.(string); ok {
				putString(b, text)
				continue
			}
			put(b, value)
		}
	}
	c := m.config
	add("general.architecture", ggufString, ggufArchitecture)
	add("general.file_type", ggufUint32, ggufFileTypeMostlyF16)
	for _, item := range []struct {
		name  string
		value int
	}{
		{"context_length", c.MaxPositions}, {"embedding_length", c.Dim}, {"feed_forward_length", c.FFN}, {"block_count", c.Layers},
		{"attention.head_count", c.Heads}, {"vocab_size", c.Vocab}, {"pooling_type", int(ggufPoolingMean)},
		{"attention.sliding_window", c.LocalWindow}, {"attention.sliding_window_pattern", c.GlobalEvery},
	} {
		add(ggufArchitecture+"."+item.name, ggufUint32, uint32(item.value))
	}
	add(ggufArchitecture+".attention.layer_norm_epsilon", ggufFloat32, float32(c.NormEpsilon))
	add(ggufArchitecture+".rope.freq_base", ggufFloat32, float32(c.GlobalTheta))
	add(ggufArchitecture+".rope.freq_base_swa", ggufFloat32, float32(c.LocalTheta))
	add(ggufArchitecture+".attention.causal", ggufBool, false)

	// 言葉の表。渡すのは番号の列（DocumentTokens）なので、分けるのには使われないが、無いと読み込まれない
	texts, kinds := make([]any, c.Vocab), slices.Repeat([]int32{ggufTokenUnused}, c.Vocab)
	for i := range texts {
		texts[i] = fmt.Sprintf("[UNUSED%d]", i)
	}
	for text, id := range m.tokenizer.pieces {
		texts[id], kinds[id] = text, ggufTokenNormal
	}
	for value, id := range m.tokenizer.byteIDs {
		texts[id], kinds[id] = fmt.Sprintf("<0x%02X>", value), ggufTokenByte
	}
	scores := make([]float32, c.Vocab)
	copy(scores, m.tokenizer.scores)
	add("tokenizer.ggml.model", ggufString, "llama")
	add("tokenizer.ggml.pre", ggufString, "default")
	add("tokenizer.ggml.tokens", ggufArray, append([]any{ggufString, uint64(c.Vocab)}, texts...)...)
	add("tokenizer.ggml.scores", ggufArray, ggufFloat32, uint64(c.Vocab), scores)
	add("tokenizer.ggml.token_type", ggufArray, ggufInt32, uint64(c.Vocab), kinds)
	add("tokenizer.ggml.bos_token_id", ggufUint32, uint32(c.BOS))
	add("tokenizer.ggml.eos_token_id", ggufUint32, uint32(c.EOS))
	return count, b.Bytes()
}

// writeGGUFTensor は、元のファイルから少しずつ読んで書く（言葉の表は 100 MB を超えるので、まとめてメモリに載せない）。
func (m *Model) writeGGUFTensor(ctx context.Context, w io.Writer, t ggufTensor) error {
	const chunk = 1 << 18
	kind, bytes := t.precision()
	source, converted := make([]byte, chunk*4), make([]byte, 0, chunk*4)
	for done := 0; done < t.size(); {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(chunk, t.size()-done)
		if _, err := m.weights.ReadAt(source[:n*4], m.offsets[t.source]+int64(done)*4); err != nil {
			return err
		}
		content := source[:n*4]
		if kind == ggufTensorF16 {
			converted = converted[:0]
			for i := range n {
				value := math.Float32frombits(binary.LittleEndian.Uint32(source[i*4:]))
				if math.IsNaN(float64(value)) || math.Abs(float64(value)) >= 65520 {
					return errors.New("the value does not fit in 16 bits")
				}
				converted = binary.LittleEndian.AppendUint16(converted, float16bits(value))
			}
			content = converted
		}
		if _, err := w.Write(content); err != nil {
			return err
		}
		done += n
	}
	size := t.size() * bytes
	_, err := w.Write(make([]byte, align(size)-size))
	return err
}

func align(size int) int { return (size + ggufAlignment - 1) / ggufAlignment * ggufAlignment }

func put(b *bytes.Buffer, values ...any) {
	for _, value := range values {
		if err := binary.Write(b, binary.LittleEndian, value); err != nil {
			panic(err) // 大きさの決まった値しか渡さない。メモリへの書き込みは失敗しない
		}
	}
}

func putString(b *bytes.Buffer, text string) {
	put(b, uint64(len(text)))
	b.WriteString(text)
}

// float16bits は、一番近い16ビットの小数（ちょうど真ん中なら、末尾が偶数のほう）のビットを返す。65520 以上は渡さない。
func float16bits(value float32) uint16 {
	bits := math.Float32bits(value)
	sign, rest := uint16(bits>>16&0x8000), bits&0x7fffffff
	const smallestNormal = 113 << 23 // 2の-14乗
	if rest < smallestNormal {
		// 16ビットでは、2の-24乗の何倍かで表す
		return sign | uint16(math.RoundToEven(math.Abs(float64(value))*(1<<24)))
	}
	rest -= 112 << 23
	half := rest >> 13
	if remainder := rest & 0x1fff; remainder > 0x1000 || (remainder == 0x1000 && half&1 == 1) {
		half++ // 桁が上がるときも、これで次の指数になる
	}
	return sign | uint16(half)
}
