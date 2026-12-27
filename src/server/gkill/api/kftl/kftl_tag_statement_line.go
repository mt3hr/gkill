package kftl

import (
	"context"
	"strings"
)

// splitTagNames は、1行に並べて書いたタグの名前を分ける。前後の空白を取り、空の名前は捨てる。
// 区切りは「、」「,」「，」の3文字で、画面のタグ欄（kyou-tags.ts の tag_name_separators）と同じにする。
// タグの名前を書ける行はどれもこの関数を使う（行の種類ごとに書くと、区切れる文字が食い違う）。
func splitTagNames(text string) []string {
	names := []string{}
	for _, name := range strings.FieldsFunc(text, func(r rune) bool { return r == '、' || r == ',' || r == '，' }) {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// kftlTagStatementLine handles tag lines (starting with "。").
// Mirrors: src/classes/kftl/kftl_tag/kftl-tag-statement-line.ts
type kftlTagStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
}

func newKFTLTagStatementLine(lineText string, ctx *KFTLStatementLineContext, prevLineIsMetaInfo bool, resume resumeConstructorFunc) *kftlTagStatementLine {
	// next target is same as this; prototype flag is inherited
	ctx.NextIsPrototype = ctx.ThisIsPrototype
	targetID := ctx.ThisStatementLineTargetID
	ctx.NextStatementLineTargetID = &targetID

	ctx.NextStatementLineConstructor = afterMetaInfoConstructor(ctx.factory, ctx.NextStatementLineText, prevLineIsMetaInfo, resume)

	return &kftlTagStatementLine{lineText: lineText, ctx: ctx}
}

func (l *kftlTagStatementLine) ApplyThisLineToRequestMap(_ context.Context, requestMap *KFTLRequestMap) error {
	targetID := l.ctx.ThisStatementLineTargetID

	// Get or create prototype request for this target
	req, ok := requestMap.Get(targetID)
	if !ok {
		proto := newKFTLPrototypeRequest(targetID, l.ctx)
		if err := requestMap.Set(targetID, proto); err != nil {
			return err
		}
		req, _ = requestMap.Get(targetID)
	}

	// Parse tags: remove "。" or "#" prefix
	tagStr := strings.TrimPrefix(l.lineText, splitterTag)
	tagStr = strings.TrimPrefix(tagStr, splitterTagAscii)
	for _, tag := range splitTagNames(tagStr) {
		req.AddTag(tag)
	}
	return nil
}

func (l *kftlTagStatementLine) GetLabelName() string                  { return "tag" }
func (l *kftlTagStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlTagStatementLine) GetStatementLineText() string          { return l.lineText }
