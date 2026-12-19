package semantic

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

const tinyModelDir = "testdata/tiny"

// realModelDirEnv を指定すると、本物のモデルでも同じテストをする（モデルは大きいのでリポジトリに入れていない）。
// フォルダーの中に expected.json が要る。作り方は testdata/make_expected.py。
const realModelDirEnv = "GKILL_TEST_SEMANTIC_MODEL_DIR"

type expectedVector struct {
	Text   string    `json:"text"`
	IDs    []int32   `json:"ids"`
	Vector []float32 `json:"vector"`
}

func readExpected(t *testing.T, dir string) []expectedVector {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	expected := []expectedVector{}
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) == 0 {
		t.Fatal("expected.json is empty")
	}
	for i := range expected {
		// 小数4桁に丸めてあるので、長さを1に揃え直す
		vector, err := averageToUnitLength(expected[i].Vector, len(expected[i].Vector))
		if err != nil {
			t.Fatal(err)
		}
		expected[i].Vector = vector
	}
	return expected
}

func loadModelForTest(t *testing.T, dir string) *Model {
	t.Helper()
	model, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := model.Close(); err != nil {
			t.Error(err)
		}
	})
	return model
}

// TestEmbedMatchesReferenceImplementation は、文の分け方とベクトルが本家（transformers と sentencepiece）と
// 同じになることを確かめる。ずれてもエラーにはならず「なんとなく違う記録が出る」だけなので、ここで止める。
func TestEmbedMatchesReferenceImplementation(t *testing.T) {
	dirs := []string{tinyModelDir}
	if realModelDir := os.Getenv(realModelDirEnv); realModelDir != "" {
		dirs = append(dirs, realModelDir)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			model := loadModelForTest(t, dir)
			for _, want := range readExpected(t, dir) {
				name := string([]rune(want.Text)[:min(12, len([]rune(want.Text)))])
				ids := model.tokenizer.encode(documentPrefix+want.Text, model.config.BOS, model.config.EOS, model.maxTokens)
				if !slices.Equal(ids, want.IDs) {
					t.Errorf("%q: ids = %v, want %v", name, ids, want.IDs)
					continue
				}
				got, err := model.EmbedDocument(context.Background(), want.Text)
				if err != nil {
					t.Fatalf("%q: %v", name, err)
				}
				if similarity := Dot(got, want.Vector); similarity < 0.99999 || len(got) != model.Dim() {
					t.Errorf("%q: similarity = %v (length %d)", name, similarity, len(got))
				}
			}
		})
	}
}

func TestQueryAndDocumentUseDifferentPrefixes(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	query, err := model.EmbedQuery(context.Background(), "買い物")
	if err != nil {
		t.Fatal(err)
	}
	document, err := model.EmbedDocument(context.Background(), "買い物")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(query, document) {
		t.Error("query and document vectors are the same; a prefix is missing")
	}
}

func TestModelIsSafeForConcurrentUse(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	expected := readExpected(t, tinyModelDir)
	wg := sync.WaitGroup{}
	for range 4 {
		wg.Go(func() {
			for _, want := range expected {
				got, err := model.EmbedDocument(context.Background(), want.Text)
				if err != nil || Dot(got, want.Vector) < 0.99999 {
					t.Errorf("concurrent result differs: err = %v", err)
				}
			}
		})
	}
	wg.Wait()
}

func TestEmbedStopsWhenCanceled(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := model.EmbedDocument(ctx, "買い物"); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// TestLoadRejectsBrokenModel は、破損したモデルや形の違うモデルを、でたらめな結果を返さずに拒否することを確かめる。
func TestLoadRejectsBrokenModel(t *testing.T) {
	replace := func(old string, new string) func([]byte) []byte {
		return func(b []byte) []byte {
			if !bytes.Contains(b, []byte(old)) {
				panic("test is out of date: " + old)
			}
			return bytes.Replace(b, []byte(old), []byte(new), 1)
		}
	}
	firstHalf := func(b []byte) []byte { return b[:len(b)/2] }
	for _, test := range []struct {
		name string
		file string
		edit func([]byte) []byte
	}{
		{"設定が無い", ConfigFileName, nil},
		{"トークナイザーが無い", TokenizerFileName, nil},
		{"重みが無い", WeightsFileName, nil},
		{"別の種類のモデル", ConfigFileName, replace("modernbert", "bert")},
		{"割り切れない寸法", ConfigFileName, replace(`"num_attention_heads": 2`, `"num_attention_heads": 3`)},
		{"層の数が違う", ConfigFileName, replace(`"num_hidden_layers": 4`, `"num_hidden_layers": 5`)},
		{"寸法が違う", ConfigFileName, replace(`"hidden_size": 16`, `"hidden_size": 32`)},
		{"設定が JSON でない", ConfigFileName, firstHalf},
		{"トークナイザーが途中で切れている", TokenizerFileName, firstHalf},
		{"トークナイザーが空", TokenizerFileName, func([]byte) []byte { return nil }},
		{"重みが途中で切れている", WeightsFileName, firstHalf},
		{"重みが空", WeightsFileName, func([]byte) []byte { return nil }},
		{"重みの目次が巨大", WeightsFileName, func(b []byte) []byte {
			return append(binary.LittleEndian.AppendUint64(nil, math.MaxInt64), b[8:]...)
		}},
		{"重みの精度が違う", WeightsFileName, replace(`"F32"`, `"F16"`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range FileNames {
				b, err := os.ReadFile(filepath.Join(tinyModelDir, name))
				if err != nil {
					t.Fatal(err)
				}
				if name == test.file {
					if test.edit == nil {
						continue
					}
					b = test.edit(b)
				}
				if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			model, err := Load(dir)
			if err == nil {
				_ = model.Close()
				t.Fatal("broken model was loaded")
			}
			// 開いたままにすると Windows ではファイルを消せない（t.TempDir の後始末が失敗する）
		})
	}
}

func TestEncodeKeepsEndMarkerWhenTruncated(t *testing.T) {
	model := loadModelForTest(t, tinyModelDir)
	ids := model.tokenizer.encode(strings.Repeat("買い物", 100), 1, 2, 10)
	if len(ids) != 10 || ids[0] != 1 || ids[9] != 2 {
		t.Errorf("ids = %v", ids)
	}
	// 不正な UTF-8 でも止まらない
	if ids := model.tokenizer.encode("\xff\xfe買い物", 1, 2, 100); len(ids) < 3 {
		t.Errorf("ids = %v", ids)
	}
}

// TestMultiplyMatchesPlainCalculation は、速く計算するための分け方とまとめ計算の命令（matrix_amd64.s・matrix_arm64.s）が、
// 素直に掛けて足した結果と合うことを見る。列の数は、命令で計算する8の倍数と、余りの出る数の両方。
func TestMultiplyMatchesPlainCalculation(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	randoms := func(size int) []float32 {
		values := make([]float32, size)
		for i := range values {
			values[i] = float32(random.NormFloat64())
		}
		return values
	}
	blockRows := multiplyBlockFloats / 512
	for _, in := range []int{1, 3, 4, 8, 12, 16, 31, 512} {
		for _, rows := range []int{1, 2, 3, blockRows, blockRows + 1, 2*blockRows + 3} {
			for _, out := range []int{4, 12} {
				x, w := randoms(rows*in), randoms(out*in)
				got := make([]float32, rows*out)
				multiply(got, x, w, rows, in, out)
				for k, v := range got {
					want := 0.0
					for i := range in {
						want += float64(x[k/out*in+i]) * float64(w[k%out*in+i])
					}
					if math.Abs(float64(v)-want) > 1e-3 {
						t.Fatalf("in = %d rows = %d out = %d: y[%d] = %v, want %v", in, rows, out, k, v, want)
					}
				}
			}
		}
	}
}

// TestDots2x4GenericMatchesSIMD は、まとめ計算の命令が無い CPU 用の計算も同じ結果になることを見る。
// 命令のある PC では、これを動かさないと無い側が一度も通らない。
func TestDots2x4GenericMatchesSIMD(t *testing.T) {
	if !hasDots2x4SIMD {
		t.Skip("この CPU には、まとめ計算の命令が無い")
	}
	const in = 24
	values := make([]float32, 6*in)
	for i := range values {
		values[i] = float32(i%7) - 3
	}
	xa, xb, w4 := values[:in], values[in:2*in], values[2*in:]
	var simd, generic [8]float32
	dots2x4SIMD(&simd, &xa[0], &xb[0], &w4[0], in, in)
	dots2x4Generic(&generic, xa, xb, w4)
	if simd != generic { // 小さい整数どうしなので、誤差は出ない
		t.Errorf("simd = %v, generic = %v", simd, generic)
	}
}

func TestGelu(t *testing.T) {
	for _, x := range []float64{-20, -8, -7.99, -3.3, -1, -0.001, 0, 0.001, 1, 3.3, 7.99, 8, 20} {
		want := 0.5 * x * (1 + math.Erf(x/math.Sqrt2))
		if got := gelu(float32(x)); math.Abs(float64(got)-want) > 1e-5 {
			t.Errorf("gelu(%v) = %v, want %v", x, got, want)
		}
	}
	if got := gelu(float32(math.NaN())); got != 0 {
		t.Errorf("gelu(NaN) = %v", got)
	}
}
