package semantic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"unicode/utf8"
)

var errBrokenTokenizer = errors.New("tokenizer.model is broken")

// tokenizer は sentencepiece の Unigram を読む。
// 対応するのは「正規化なし・先頭に空白を足さない・表に無い文字はバイトに分ける」設定だけ（ruri-v3 の形）。
type tokenizer struct {
	pieces        map[string]int32
	scores        []float32
	byteIDs       [256]int32
	maxPieceBytes int
	unknownScore  float32
}

func readVarint(b []byte) (uint64, []byte, error) {
	v, n := binary.Uvarint(b)
	if n <= 0 {
		return 0, nil, errBrokenTokenizer
	}
	return v, b[n:], nil
}

// walkProtobuf は protobuf の1メッセージを、フィールドの番号と値で順に渡す。
// 長さ付きと固定長は raw に、可変長の整数は v に入れる。
func walkProtobuf(b []byte, f func(num int, raw []byte, v uint64) error) error {
	for len(b) > 0 {
		key, rest, err := readVarint(b)
		if err != nil {
			return err
		}
		b = rest
		var raw []byte
		var v uint64
		size := uint64(0)
		switch key & 7 {
		case 0:
			if v, b, err = readVarint(b); err != nil {
				return err
			}
		case 1:
			size = 8
		case 2:
			if size, b, err = readVarint(b); err != nil {
				return err
			}
		case 5:
			size = 4
		default:
			return errBrokenTokenizer
		}
		if key&7 != 0 {
			if uint64(len(b)) < size {
				return errBrokenTokenizer
			}
			raw, b = b[:size], b[size:]
		}
		if err := f(int(key>>3), raw, v); err != nil {
			return err
		}
	}
	return nil
}

const (
	sentencePieceFieldPieces = 1
	pieceFieldText           = 1
	pieceFieldScore          = 2
	pieceFieldType           = 3
	pieceTypeNormal          = 1
	pieceTypeByte            = 6
)

func loadTokenizer(path string) (*tokenizer, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("error at read tokenizer: %w", err)
	}
	t := &tokenizer{pieces: map[string]int32{}}
	minScore := float32(math.Inf(1))
	foundBytes := 0
	err = walkProtobuf(b, func(num int, raw []byte, _ uint64) error {
		if num != sentencePieceFieldPieces {
			return nil
		}
		piece, score, kind := "", float32(0), uint64(pieceTypeNormal)
		if err := walkProtobuf(raw, func(num int, raw []byte, v uint64) error {
			switch {
			case num == pieceFieldText:
				piece = string(raw)
			case num == pieceFieldScore && len(raw) == 4:
				score = math.Float32frombits(binary.LittleEndian.Uint32(raw))
			case num == pieceFieldType:
				kind = v
			}
			return nil
		}); err != nil {
			return err
		}
		id := int32(len(t.scores))
		t.scores = append(t.scores, score)
		switch kind {
		case pieceTypeNormal:
			t.pieces[piece] = id
			t.maxPieceBytes = max(t.maxPieceBytes, len(piece))
			minScore = min(minScore, score)
		case pieceTypeByte:
			var c uint8
			if _, err := fmt.Sscanf(piece, "<0x%02X>", &c); err != nil {
				return errBrokenTokenizer
			}
			t.byteIDs[c] = id
			foundBytes++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if foundBytes != len(t.byteIDs) || len(t.pieces) == 0 {
		return nil, errBrokenTokenizer
	}
	// 表に無い文字の点は sentencepiece と同じ「最小の点 − 10」
	t.unknownScore = minScore - 10
	return t, nil
}

// encode は、合計の点がいちばん高い分け方の番号の列を、前後に bos / eos を付けて返す。
// maxTokens を超える分は末尾を切る（eos は残す）。
func (t *tokenizer) encode(text string, bos int32, eos int32, maxTokens int) []int32 {
	s := strings.ReplaceAll(strings.ToValidUTF8(text, "�"), " ", "▁")
	type node struct {
		score float32
		start int32 // -1 はまだ届いていない
		id    int32 // -1 は表に無い文字
	}
	best := make([]node, len(s)+1)
	for i := range best {
		best[i].start = -1
	}
	best[0].start = 0
	for i := 0; i < len(s); {
		_, width := utf8.DecodeRuneInString(s[i:])
		foundSingle := false
		for j := i; j < len(s); {
			_, n := utf8.DecodeRuneInString(s[j:])
			j += n
			if j-i > t.maxPieceBytes {
				break
			}
			id, ok := t.pieces[s[i:j]]
			if !ok {
				continue
			}
			if score := best[i].score + t.scores[id]; best[j].start < 0 || score > best[j].score {
				best[j] = node{score: score, start: int32(i), id: id}
			}
			foundSingle = foundSingle || j == i+width
		}
		if !foundSingle {
			if score := best[i].score + t.unknownScore; best[i+width].start < 0 || score > best[i+width].score {
				best[i+width] = node{score: score, start: int32(i), id: -1}
			}
		}
		i += width
	}

	reversed := []int32{}
	for end := len(s); end > 0; {
		n := best[end]
		if n.id >= 0 {
			reversed = append(reversed, n.id)
		} else {
			for k := end - 1; k >= int(n.start); k-- {
				reversed = append(reversed, t.byteIDs[s[k]])
			}
		}
		end = int(n.start)
	}
	ids := make([]int32, 0, min(len(reversed)+2, maxTokens))
	ids = append(ids, bos)
	for i := len(reversed) - 1; i >= 0 && len(ids) < maxTokens-1; i-- {
		ids = append(ids, reversed[i])
	}
	return append(ids, eos)
}
