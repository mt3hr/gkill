package kftl

import (
	"context"
	"testing"
)

// 支出(「ーん」のブロック)。支払い(品名と金額のペア)1組ごとに1つのリクエストになるので、
// 金額の行のあとに書いたタグ・テキストは「直前の支払い」だけに付く。
// 店名と関連時刻だけがブロック全体で共有される。
// Mirrors: src/client/__tests__/unit/kftl/kftl-request-generation.test.ts の describe('Nlog (ーん)')

// helperNlogRequests はリクエストマップから支払いのリクエストだけを順番に取り出す。
func helperNlogRequests(t *testing.T, requestMap *KFTLRequestMap) []*kftlNlogRequest {
	t.Helper()
	nlogRequests := make([]*kftlNlogRequest, 0)
	for _, request := range requestMap.All() {
		if nlogRequest, ok := request.(*kftlNlogRequest); ok {
			nlogRequests = append(nlogRequests, nlogRequest)
		}
	}
	return nlogRequests
}

func TestNlogBlock_OneRequestPerPayment(t *testing.T) {
	text := "ーん\nコンビニ\nおにぎり\n150\nお茶\n120"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	if nlogRequests[0].title != "おにぎり" || nlogRequests[0].amount.String() != "150" {
		t.Errorf("payment 0: got %q / %q", nlogRequests[0].title, nlogRequests[0].amount)
	}
	if nlogRequests[1].title != "お茶" || nlogRequests[1].amount.String() != "120" {
		t.Errorf("payment 1: got %q / %q", nlogRequests[1].title, nlogRequests[1].amount)
	}
	for i, nlogRequest := range nlogRequests {
		if nlogRequest.block.shop != "コンビニ" {
			t.Errorf("payment %d: shop is %q", i, nlogRequest.block.shop)
		}
	}
	if nlogRequests[0].GetRequestID() == nlogRequests[1].GetRequestID() {
		t.Error("payments must not share a request id")
	}
}

func TestNlogBlock_TagAfterAmountBelongsToThatPayment(t *testing.T) {
	text := "ーん\nコンビニ\nおにぎり\n150\n。食費\nお茶\n120\n。飲み物"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	if len(nlogRequests[0].GetTags()) != 1 || nlogRequests[0].GetTags()[0] != "食費" {
		t.Errorf("payment 0 tags: %v", nlogRequests[0].GetTags())
	}
	if len(nlogRequests[1].GetTags()) != 1 || nlogRequests[1].GetTags()[0] != "飲み物" {
		t.Errorf("payment 1 tags: %v", nlogRequests[1].GetTags())
	}
}

// タグ行でブロックが切れると、以降の品名行が読まれず誤りのある行になっていた
func TestNlogBlock_TitleFollowsTagLine(t *testing.T) {
	text := "ーん\nコンビニ\nおにぎり\n150\n。食費\n。朝食\nお茶\n120"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	if len(nlogRequests[0].GetTags()) != 2 {
		t.Errorf("payment 0 tags: %v", nlogRequests[0].GetTags())
	}
	if nlogRequests[1].title != "お茶" {
		t.Errorf("payment 1 title: %q", nlogRequests[1].title)
	}
}

func TestNlogBlock_TextBlockBelongsToThatPayment(t *testing.T) {
	text := "ーん\nコンビニ\nおにぎり\n150\nーー\n朝ごはん用\nーー\nお茶\n120"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	if len(nlogRequests[0].GetTextsMap()) != 1 {
		t.Errorf("payment 0 texts: %v", nlogRequests[0].GetTextsMap())
	}
	for _, text := range nlogRequests[0].GetTextsMap() {
		if text != "朝ごはん用" {
			t.Errorf("payment 0 text: %q", text)
		}
	}
	if len(nlogRequests[1].GetTextsMap()) != 0 {
		t.Errorf("payment 1 texts: %v", nlogRequests[1].GetTextsMap())
	}
	if nlogRequests[1].title != "お茶" {
		t.Errorf("payment 1 title: %q", nlogRequests[1].title)
	}
}

// タグはブロックの中・金額の行のあとに書かせる。前に書かれたら、捨てずにエラーにする
func TestNlogBlock_TagBeforeBlockIsRejected(t *testing.T) {
	text := "。買い物\nーん\nコンビニ\nおにぎり\n150"
	if _, err := helperApplyToRequestMapAllowError(t, text); err == nil {
		t.Fatal("expected an error for a tag written before the block, got nil")
	}
}

func TestNlogBlock_TextBeforeBlockIsRejected(t *testing.T) {
	text := "ーー\nメモ\nーー\nーん\nコンビニ\nおにぎり\n150"
	if _, err := helperApplyToRequestMapAllowError(t, text); err == nil {
		t.Fatal("expected an error for a text block written before the block, got nil")
	}
}

func TestNlogBlock_TagAtShopOrFirstTitlePositionIsRejected(t *testing.T) {
	if _, err := helperApplyToRequestMapAllowError(t, "ーん\n。食費\nおにぎり\n150"); err == nil {
		t.Error("expected an error for a tag at the shop name position, got nil")
	}
	if _, err := helperApplyToRequestMapAllowError(t, "ーん\nコンビニ\n。食費\n150"); err == nil {
		t.Error("expected an error for a tag at the first title position, got nil")
	}
}

// 関連時刻だけは支払いごとではなくブロック全体。書いた位置より前の支払いにも適用される
func TestNlogBlock_RelatedTimeBeforeBlockAppliesToAllPayments(t *testing.T) {
	text := "？2025-01-15 10:00:00\nーん\nコンビニ\nおにぎり\n150\nお茶\n120"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	for i, nlogRequest := range nlogRequests {
		relatedTime := nlogRequest.GetRelatedTime()
		if relatedTime.Year() != 2025 || relatedTime.Month() != 1 || relatedTime.Day() != 15 {
			t.Errorf("payment %d related time: %v", i, relatedTime)
		}
	}
}

func TestNlogBlock_RelatedTimeInsideBlockAppliesToAllPayments(t *testing.T) {
	text := "ーん\nコンビニ\nおにぎり\n150\n？2025-01-15 10:00:00\nお茶\n120"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	for i, nlogRequest := range nlogRequests {
		if nlogRequest.GetRelatedTime().Year() != 2025 {
			t.Errorf("payment %d related time: %v", i, nlogRequest.GetRelatedTime())
		}
	}
}

// 末尾の改行が品名行として解釈されるだけなので、エラーにも支払いにもしない
func TestNlogBlock_TrailingBlankLineIsIgnored(t *testing.T) {
	text := "ーん\nコンビニ\nおにぎり\n150\n"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	nlogRequests := helperNlogRequests(t, requestMap)
	blank := nlogRequests[len(nlogRequests)-1]
	if blank.title != "" {
		t.Fatalf("expected a blank payment, got %q", blank.title)
	}
	if err := blank.DoRequest(context.Background()); err != nil {
		t.Fatalf("a blank payment must be ignored, got: %v", err)
	}
}

func TestNlogBlock_NegativeIntegerAmountIsAccepted(t *testing.T) {
	text := "ーん\nカフェ\nコーヒー\n-150"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 1 {
		t.Fatalf("expected 1 payment, got %d", len(nlogRequests))
	}
	if nlogRequests[0].amount.String() != "-150" {
		t.Errorf("amount: %q", nlogRequests[0].amount)
	}
}

// `064` や `+5` は整数として読めるが、文字のまま持つと JSON の数値として正しくない。読んだ値で持つ。
func TestNlogBlock_AmountIsHeldAsJSONNumber(t *testing.T) {
	for text, want := range map[string]string{
		"064": "64", "+5": "5", "-0": "0",
		"－４８０": "-480", "-480円": "-480", "480 円": "480", "-1,280円": "-1280", "¥480": "480", "-￥480": "-480",
	} {
		t.Run(text, func(t *testing.T) {
			nlogRequests := helperNlogRequests(t, helperApplyToRequestMap(t, "ーん\nカフェ\nコーヒー\n"+text))
			if len(nlogRequests) != 1 {
				t.Fatalf("expected 1 payment, got %d", len(nlogRequests))
			}
			if got := nlogRequests[0].amount.String(); got != want {
				t.Errorf("amount = %q, want %q", got, want)
			}
		})
	}
}

// 金額は書き込み（insertNlogRow）と同じく整数だけ。小数を解析で通すと、ピンクにもならないまま
// 確定の時点で行番号の無い 500 になっていた（以前はこのテストが小数を「受け付ける」動作として確かめていた）。
func TestNlogBlock_DecimalAmountIsInputError(t *testing.T) {
	for _, amount := range []string{"1.5", "-1.5", "1e3", "円", "1,28円", "約480円"} {
		t.Run(amount, func(t *testing.T) {
			inputErrors := helperSubmitExpectingInputErrors(t, "ーん\nカフェ\nコーヒー\n"+amount)
			if inputErrors[0].MessageID != "KFTL_NLOG_INVALID_AMOUNT_MESSAGE_TITLE" {
				t.Errorf("message id = %q", inputErrors[0].MessageID)
			}
			if inputErrors[0].LineNumber != 4 {
				t.Errorf("line = %d, want 4", inputErrors[0].LineNumber)
			}
		})
	}
}

// 品名が空白だけで金額がある支払いは、書き込みが「品名が空」で断る。書く前に入力エラーにする。
// 店名の直後（1件目）は店名行の requireNextLineText が先に見つけるので、見逃されるのは2件目以降。
func TestNlogBlock_BlankTitleWithAmountIsInputError(t *testing.T) {
	for name, title := range map[string]string{"empty": "", "spaces": "  ", "full-width space": "　"} {
		t.Run(name, func(t *testing.T) {
			inputErrors := helperSubmitExpectingInputErrors(t, "ーん\nカフェ\nコーヒー\n150\n"+title+"\n120")
			if inputErrors[0].MessageID != "KFTL_NLOG_INVALID_RECORD_COUNT_MESSAGE_TITLE" {
				t.Errorf("message id = %q", inputErrors[0].MessageID)
			}
		})
	}
}

// ブロックの中の関連時刻が読めないのは打ち間違いなので入力エラー（以前は fmt.Errorf で 500 と英語の生文言）。
func TestNlogBlock_InvalidRelatedTimeIsInputError(t *testing.T) {
	inputErrors := helperSubmitExpectingInputErrors(t, "ーん\nカフェ\nコーヒー\n150\n？2026-13-45")
	if inputErrors[0].MessageID != "KFTL_INVALID_PARSE_RELATED_TIME_ERROR_MESSAGE_TITLE" {
		t.Errorf("message id = %q", inputErrors[0].MessageID)
	}
	if inputErrors[0].LineNumber != 5 {
		t.Errorf("line = %d, want 5", inputErrors[0].LineNumber)
	}
}

func TestNlogBlock_AsciiPrefixes(t *testing.T) {
	text := "/expense\nConvenience store\nRice ball\n150\n#food\nTea\n120\n#drink"
	requestMap := helperApplyToRequestMap(t, text)
	nlogRequests := helperNlogRequests(t, requestMap)
	if len(nlogRequests) != 2 {
		t.Fatalf("expected 2 payments, got %d", len(nlogRequests))
	}
	if len(nlogRequests[0].GetTags()) != 1 || nlogRequests[0].GetTags()[0] != "food" {
		t.Errorf("payment 0 tags: %v", nlogRequests[0].GetTags())
	}
	if len(nlogRequests[1].GetTags()) != 1 || nlogRequests[1].GetTags()[0] != "drink" {
		t.Errorf("payment 1 tags: %v", nlogRequests[1].GetTags())
	}
}

// resume を渡さない経路(＝支出ブロックの外)は今までどおり Kmemo / None へ抜ける
func TestAfterMetaInfoConstructor_NilResumeKeepsLegacyBehavior(t *testing.T) {
	lines := helperGenerateLines(t, "メモ\n。タグ\nつづき")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[1].GetLabelName() != "tag" {
		t.Errorf("line 1: expected tag, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "none" {
		t.Errorf("line 2: expected none, got %s", lines[2].GetLabelName())
	}
}
