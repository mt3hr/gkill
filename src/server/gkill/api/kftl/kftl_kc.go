package kftl

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// ─── KFTLKCRequest ────────────────────────────────────────────────────────────

// kftlKCRequest records a KC (key-counter) entry.
// Mirrors: kftl-kc-request.ts
type kftlKCRequest struct {
	KFTLRequestBase
	title    string
	numValue json.Number
}

func newKFTLKCRequest(requestID string, ctx *KFTLStatementLineContext) *kftlKCRequest {
	return &kftlKCRequest{
		KFTLRequestBase: KFTLRequestBase{
			RequestID:  requestID,
			Ctx:        ctx,
			CreateTime: nowFromCtx(ctx),
		},
	}
}

// ValidateContent はタイトルか数値の欠けた数値記録を入力エラーにする。
//
// rep（insertKCRow）は空のタイトル・空の値を fmt.Errorf で拒むので、ここで止めないと
// ERR000351（HTTP 500）「メモ帳のテキストの記録に失敗しました」になり、行番号も理由も出ない
// （実測: `ーか`+「！」と `ーか`,`タイトル`（値の行無し）がこれだった。ADR-0508）。
// 通常は start 行とタイトル行の requireNextLineText が先に止める。
func (r *kftlKCRequest) ValidateContent() error {
	if r.title == "" || r.numValue.String() == "" {
		return newKFTLInputError("KFTL_KC_INVALID_NUM_VALUE_MESSAGE_TITLE",
			fmt.Errorf("kc title or num_value is empty: id=%s title=%q num_value=%q", r.RequestID, r.title, r.numValue.String()))
	}
	return nil
}

func (r *kftlKCRequest) DoRequest(ctx context.Context) error {
	if err := r.ValidateContent(); err != nil {
		return err
	}
	if err := r.doBaseRequest(ctx, r.RequestID, r.GetRelatedTime()); err != nil {
		return err
	}
	relatedTime := r.GetRelatedTime()
	now := r.CreateTime
	kc := reps.KC{
		ID:           r.RequestID,
		Title:        r.title,
		NumValue:     r.numValue,
		RelatedTime:  relatedTime,
		CreateTime:   now,
		CreateApp:    r.Ctx.ApplicationName,
		CreateDevice: r.Ctx.RecordDevice,
		CreateUser:   r.Ctx.UserID,
		UpdateTime:   now,
		UpdateApp:    r.Ctx.ApplicationName,
		UpdateDevice: r.Ctx.RecordDevice,
		UpdateUser:   r.Ctx.UserID,
	}
	if err := r.Ctx.Repositories.TempReps.KCTempRep.AddKCInfo(ctx, kc, r.Ctx.TXID, r.Ctx.UserID, r.Ctx.Device); err != nil {
		return err
	}
	r.recordCreated("kc", kc.ID, r.GetRelatedTime())
	return nil
}

// CloneForRepeat は繰り返しの1回ぶんを作る。日時は related_time だけなので基底に任せる。
func (r *kftlKCRequest) CloneForRepeat(newRequestID string, dayShift int) KFTLRequest {
	c := *r
	c.KFTLRequestBase = r.cloneBase(newRequestID, dayShift)
	return &c
}

// ─── Statement lines ──────────────────────────────────────────────────────────

// kftlStartKCStatementLine handles "ーか".
// Mirrors: kftl-start-kc-statement-line.ts
type kftlStartKCStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
	req      *kftlKCRequest
}

func newKFTLStartKCStatementLine(lineText string, ctx *KFTLStatementLineContext) *kftlStartKCStatementLine {
	prevLine := ctx.GetPrevLine()
	var targetID string
	if prevLine != nil && prevLine.GetContext().ThisIsPrototype {
		targetID = prevLine.GetContext().ThisStatementLineTargetID
	} else {
		targetID = sqlite3impl.GenerateNewID()
	}
	ctx.ThisStatementLineTargetID = targetID
	ctx.NextStatementLineTargetID = &targetID

	req := newKFTLKCRequest(targetID, ctx)
	ctx.NextStatementLineConstructor = func(lt string, c *KFTLStatementLineContext) KFTLStatementLine {
		return newKFTLKCTitleStatementLine(lt, c, req)
	}
	return &kftlStartKCStatementLine{lineText: lineText, ctx: ctx, req: req}
}

func (l *kftlStartKCStatementLine) ApplyThisLineToRequestMap(_ context.Context, requestMap *KFTLRequestMap) error {
	// 値の行が無いと、タイトルも数値も空の数値記録が、エラーも出ずに1件書かれていた。
	if err := requireNextLineText(l.ctx); err != nil {
		return err
	}
	return requestMap.Set(l.ctx.ThisStatementLineTargetID, l.req)
}
func (l *kftlStartKCStatementLine) GetLabelName() string                  { return "kc" }
func (l *kftlStartKCStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlStartKCStatementLine) GetStatementLineText() string          { return l.lineText }

// kftlKCTitleStatementLine reads the KC title.
// Mirrors: kftl-kc-title-statement-line.ts
type kftlKCTitleStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
	req      *kftlKCRequest
}

func newKFTLKCTitleStatementLine(lineText string, ctx *KFTLStatementLineContext, req *kftlKCRequest) *kftlKCTitleStatementLine {
	targetID := ctx.ThisStatementLineTargetID
	ctx.NextStatementLineTargetID = &targetID
	ctx.NextStatementLineConstructor = func(lt string, c *KFTLStatementLineContext) KFTLStatementLine {
		return newKFTLKCNumValueStatementLine(lt, c, req)
	}
	return &kftlKCTitleStatementLine{lineText: lineText, ctx: ctx, req: req}
}

func (l *kftlKCTitleStatementLine) ApplyThisLineToRequestMap(_ context.Context, _ *KFTLRequestMap) error {
	// タイトルの次は数値の行。無いまま終わると、rep が空の値を拒んで 500 になっていた（ADR-0508）。
	if err := requireNextLineText(l.ctx); err != nil {
		return err
	}
	l.req.title = l.lineText
	return nil
}
func (l *kftlKCTitleStatementLine) GetLabelName() string                  { return "kcTitle" }
func (l *kftlKCTitleStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlKCTitleStatementLine) GetStatementLineText() string          { return l.lineText }

// kftlKCNumValueStatementLine reads the KC numeric value.
// Mirrors: kftl-kc-num-value-statement-line.ts
type kftlKCNumValueStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
	req      *kftlKCRequest
}

func newKFTLKCNumValueStatementLine(lineText string, ctx *KFTLStatementLineContext, req *kftlKCRequest) *kftlKCNumValueStatementLine {
	targetID := ctx.ThisStatementLineTargetID
	ctx.NextStatementLineTargetID = &targetID
	ctx.NextStatementLineConstructor = ctx.factory.generateNoneConstructor(ctx.NextStatementLineText)
	return &kftlKCNumValueStatementLine{lineText: lineText, ctx: ctx, req: req}
}

func (l *kftlKCNumValueStatementLine) ApplyThisLineToRequestMap(_ context.Context, _ *KFTLRequestMap) error {
	if l.lineText == "" {
		return newKFTLInputError("KFTL_KC_INVALID_NUM_VALUE_MESSAGE_TITLE",
			fmt.Errorf("kc num_value is empty"))
	}
	numValue, err := parseKFTLKCNumValue(l.lineText)
	if err != nil {
		return newKFTLInputError("KFTL_KC_INVALID_NUM_VALUE_MESSAGE_TITLE", err)
	}
	l.req.numValue = numValue
	return nil
}

// parseKFTLKCNumValue は、JSON の数値としてそのまま書ける値だけを通す。
// json.Number.Float64 は strconv.ParseFloat で読むので、NaN・Inf・16進数・先頭の余分な 0（064.2）まで通る。
// そのまま保存すると、記録を返すときの JSON への変換が失敗し、その記録を含む検索の応答が作れなくなる。
func parseKFTLKCNumValue(text string) (json.Number, error) {
	numValue := json.Number(normalizeKFTLNumberText(text))
	if _, err := numValue.Float64(); err != nil {
		return "", fmt.Errorf("invalid kc num_value %q: %w", text, err)
	}
	if _, err := json.Marshal(numValue); err != nil {
		return "", fmt.Errorf("invalid kc num_value %q: %w", text, err)
	}
	return numValue, nil
}
func (l *kftlKCNumValueStatementLine) GetLabelName() string                  { return "kcNumValue" }
func (l *kftlKCNumValueStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlKCNumValueStatementLine) GetStatementLineText() string          { return l.lineText }
