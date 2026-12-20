package semantic_search

import (
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// 概念に名前を付けるための言葉の表。
//
// 名前の候補であって、分類の枠ではない（どの言葉が使われるか、どこに置かれるかは、利用者の記録から決まる）。
// 言葉のベクトルは先に計算して埋め込んである。モデルの版が違えば使わない（近さが意味を持たないので）。
// 作り直し方: cluster_vocabulary_test.go の TestWriteClusterVocabulary
//
//go:embed cluster_vocabulary/*
var clusterVocabularyFiles embed.FS

const (
	vocabularyDir   = "cluster_vocabulary/"
	vocabularyMagic = "GKSVOC01"
)

// 言葉の広さ。広い言葉ほど上の階層に、具体的な言葉ほど下の階層に選ばれやすくする。
const (
	wordWide     = 1
	wordMiddle   = 2
	wordSpecific = 3
)

type vocabularyWord struct {
	breadth int
	// word は日本語の言葉。保存にも使う（番号で保存すると、表を直したときに別の言葉になる）
	word string
}

// clusterVocabulary は1つのモデルでの言葉の表。vectors は、表全体の平均を引いて長さ1に揃えてある。
type clusterVocabulary struct {
	words   []vocabularyWord
	vectors []float32
	dim     int
	numbers map[string]int
}

func (v *clusterVocabulary) vector(i int) []float32 { return v.vectors[i*v.dim : (i+1)*v.dim] }

// readVocabularyWords は words.tsv（広さ・日本語）を読む。
var readVocabularyWords = sync.OnceValues(func() ([]vocabularyWord, error) {
	content, err := clusterVocabularyFiles.ReadFile(vocabularyDir + "words.tsv")
	if err != nil {
		return nil, err
	}
	words := []vocabularyWord{}
	for line := range strings.Lines(string(content)) {
		breadth, word, isPair := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		b, err := strconv.Atoi(breadth)
		if !isPair || err != nil || word == "" || b < wordWide || b > wordSpecific {
			return nil, fmt.Errorf("broken line in cluster vocabulary: %q", line)
		}
		words = append(words, vocabularyWord{breadth: b, word: word})
	}
	return words, nil
})

var vocabularyFileOf = map[space]string{spaceText: "text.bin", spaceImage: "image.bin"}

// vocabularyChecksum は言葉の並びの見分け。表だけを直して、ベクトルを作り直し忘れたことに気付くため。
func vocabularyChecksum(words []vocabularyWord) uint32 {
	sum := uint32(0)
	for _, word := range words {
		sum = crc32.Update(sum, crc32.IEEETable, []byte(word.word+"\n"))
	}
	return sum
}

// encodeVocabulary は、言葉のベクトルをファイルの形にする。
//
//	目印8 | 長さ uint32 | 言葉の見分け uint32 | 版の長さ uint32 | 版 | ベクトル（int8×長さ）の繰り返し
func encodeVocabulary(modelVersion string, words []vocabularyWord, vectors [][]float32) []byte {
	dim := len(vectors[0])
	mean := make([]float32, dim)
	for _, vector := range vectors {
		for d, v := range vector {
			mean[d] += v / float32(len(vectors))
		}
	}
	b := []byte(vocabularyMagic)
	b = binary.LittleEndian.AppendUint32(b, uint32(dim))
	b = binary.LittleEndian.AppendUint32(b, vocabularyChecksum(words))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(modelVersion)))
	b = append(b, modelVersion...)
	for _, vector := range vectors {
		centered, largest := make([]float32, dim), float32(0)
		for d, v := range vector {
			centered[d] = v - mean[d]
			largest = max(largest, float32(math.Abs(float64(centered[d]))))
		}
		for _, v := range centered {
			b = append(b, byte(int8(math.Round(float64(v/largest*127)))))
		}
	}
	return b
}

var errBrokenVocabulary = errors.New("cluster vocabulary file is broken")

func decodeVocabulary(content []byte, words []vocabularyWord) (*clusterVocabulary, string, error) {
	const fixed = len(vocabularyMagic) + 12
	if len(content) < fixed || string(content[:len(vocabularyMagic)]) != vocabularyMagic {
		return nil, "", errBrokenVocabulary
	}
	dim := int(binary.LittleEndian.Uint32(content[len(vocabularyMagic):]))
	checksum := binary.LittleEndian.Uint32(content[len(vocabularyMagic)+4:])
	body := content[fixed:]
	versionBytes := int(binary.LittleEndian.Uint32(content[len(vocabularyMagic)+8:]))
	if versionBytes > len(body) || checksum != vocabularyChecksum(words) || len(body)-versionBytes != dim*len(words) {
		return nil, "", errBrokenVocabulary
	}
	v := &clusterVocabulary{words: words, dim: dim, vectors: make([]float32, dim*len(words)), numbers: make(map[string]int, len(words))}
	for i, value := range body[versionBytes:] {
		v.vectors[i] = float32(int8(value))
	}
	for i, word := range words {
		normalize(v.vector(i))
		v.numbers[word.word] = i
	}
	return v, string(body[:versionBytes]), nil
}

// readVocabulary は、その空間の言葉の表と、ベクトルを計算したモデルの版を返す。
func readVocabulary(sp space) (*clusterVocabulary, string, error) {
	words, err := readVocabularyWords()
	if err != nil {
		return nil, "", err
	}
	content, err := clusterVocabularyFiles.ReadFile(vocabularyDir + vocabularyFileOf[sp])
	if err != nil {
		return nil, "", err
	}
	return decodeVocabulary(content, words)
}

// vocabularyFor は modelVersion で使える言葉の表を返す。無ければ nil（名前は、記録に出てくる語から付ける）。
func vocabularyFor(sp space, modelVersion string) *clusterVocabulary {
	vocabulary, version, err := readVocabulary(sp)
	if err != nil || version != modelVersion {
		return nil
	}
	return vocabulary
}

// imagePriorMean は、公開されている写真の平均の向き。画像が少ないうちは、平均がその少ない画像に引っ張られて、
// 何を比べても遠くなるので、これと混ぜる。
func imagePriorMean(dim int) []float32 {
	content, err := clusterVocabularyFiles.ReadFile(vocabularyDir + "image_mean.bin")
	if err != nil || len(content) != 4*dim {
		return nil
	}
	return bytesToFloats(content)
}

// commonWordPenalty は、どの概念にも近い言葉を選びにくくする強さ。
const commonWordPenalty = 0.5

// wordScores は、中心ごとに、言葉の合い具合を返す（中心の数 × 言葉の数）。
func (v *clusterVocabulary) wordScores(centers []float32) []float32 {
	n, w := len(centers)/v.dim, len(v.words)
	scores := make([]float32, n*w)
	semantic.MultiplyVectors(scores, centers, v.vectors, n, v.dim, w)
	// どの概念とも近い言葉は、何も言い表していない。近い上位1割の概念での近さの平均を差し引く
	top := max(1, n/10)
	column := make([]float32, n)
	for word := range w {
		for i := range n {
			column[i] = scores[i*w+word]
		}
		slices.Sort(column)
		sum := float32(0)
		for _, s := range column[n-top:] {
			sum += s
		}
		for i := range n {
			scores[i*w+word] -= commonWordPenalty * sum / float32(top)
		}
	}
	return scores
}
