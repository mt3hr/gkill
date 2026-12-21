package kftl

import (
	"context"
	"fmt"
	"strconv"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// ─── KFTLLantanaRequest ───────────────────────────────────────────────────────

// kftlLantanaRequest records a mood value (0-10).
// Mirrors: kftl-lantana-request.ts
type kftlLantanaRequest struct {
	KFTLRequestBase
	mood int
	// hasMood は値の行を通ったか。0 は正当な気分値なので mood の値では「未入力」を判定できない。
	// 立っていないまま DoRequest に届くと**気分値0（最低）の記録が、エラーも出ずに書かれる**（ADR-0503 の事故）。
	hasMood bool
}

func newKFTLLantanaRequest(requestID string, ctx *KFTLStatementLineContext) *kftlLantanaRequest {
	return &kftlLantanaRequest{
		KFTLRequestBase: KFTLRequestBase{
			RequestID:  requestID,
			Ctx:        ctx,
			CreateTime: nowFromCtx(ctx),
		},
	}
}

// ValidateContent は値の行を通っていない気分記録を入力エラーにする。
// 通常は start 行の requireNextLineText が先に止める。ここは保存マーカーの不具合（ADR-0508）のような
// 経路で値の行を通らずに届いたときの防御線 —— 通すと気分値0が書かれる。
func (r *kftlLantanaRequest) ValidateContent() error {
	if !r.hasMood {
		return newKFTLInputError("KFTL_LANTANA_INVALID_MOOD_VALUE_MESSAGE_TITLE",
			fmt.Errorf("lantana mood line is missing: id=%s", r.RequestID))
	}
	return nil
}

func (r *kftlLantanaRequest) DoRequest(ctx context.Context) error {
	if err := r.ValidateContent(); err != nil {
		return err
	}
	if err := r.doBaseRequest(ctx, r.RequestID, r.GetRelatedTime()); err != nil {
		return err
	}
	relatedTime := r.GetRelatedTime()
	now := r.CreateTime
	lantana := reps.Lantana{
		ID:           r.RequestID,
		Mood:         r.mood,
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
	if err := r.Ctx.Repositories.TempReps.LantanaTempRep.AddLantanaInfo(ctx, lantana, r.Ctx.TXID, r.Ctx.UserID, r.Ctx.Device); err != nil {
		return err
	}
	r.recordCreated("lantana", lantana.ID, r.GetRelatedTime())
	return nil
}

// CloneForRepeat は繰り返しの1回ぶんを作る。日時は related_time だけなので基底に任せる。
func (r *kftlLantanaRequest) CloneForRepeat(newRequestID string, dayShift int) KFTLRequest {
	c := *r
	c.KFTLRequestBase = r.cloneBase(newRequestID, dayShift)
	return &c
}

// ─── Statement lines ──────────────────────────────────────────────────────────

// kftlStartLantanaStatementLine handles "ーら".
// Mirrors: kftl-start-lantana-statement-line.ts
type kftlStartLantanaStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
	req      *kftlLantanaRequest
}

func newKFTLStartLantanaStatementLine(lineText string, ctx *KFTLStatementLineContext) *kftlStartLantanaStatementLine {
	prevLine := ctx.GetPrevLine()
	var targetID string
	if prevLine != nil && prevLine.GetContext().ThisIsPrototype {
		targetID = prevLine.GetContext().ThisStatementLineTargetID
	} else {
		targetID = sqlite3impl.GenerateNewID()
	}
	ctx.ThisStatementLineTargetID = targetID
	ctx.NextStatementLineTargetID = &targetID

	req := newKFTLLantanaRequest(targetID, ctx)
	ctx.NextStatementLineConstructor = func(lt string, c *KFTLStatementLineContext) KFTLStatementLine {
		return newKFTLLantanaMoodStatementLine(lt, c, req)
	}
	return &kftlStartLantanaStatementLine{lineText: lineText, ctx: ctx, req: req}
}

func (l *kftlStartLantanaStatementLine) ApplyThisLineToRequestMap(_ context.Context, requestMap *KFTLRequestMap) error {
	// 値の行が無いと mood はゼロ値のまま DoRequest まで届き、
	// **気分値0(最低)の記録が、エラーも出ずに1件書かれていた**。
	if err := requireNextLineText(l.ctx); err != nil {
		return err
	}
	return requestMap.Set(l.ctx.ThisStatementLineTargetID, l.req)
}
func (l *kftlStartLantanaStatementLine) GetLabelName() string                  { return "lantana" }
func (l *kftlStartLantanaStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlStartLantanaStatementLine) GetStatementLineText() string          { return l.lineText }

// kftlLantanaMoodStatementLine reads the mood integer (0–10).
// Mirrors: kftl-lantana-mood-statement-line.ts
type kftlLantanaMoodStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
	req      *kftlLantanaRequest
}

func newKFTLLantanaMoodStatementLine(lineText string, ctx *KFTLStatementLineContext, req *kftlLantanaRequest) *kftlLantanaMoodStatementLine {
	targetID := ctx.ThisStatementLineTargetID
	ctx.NextStatementLineTargetID = &targetID
	ctx.NextStatementLineConstructor = ctx.factory.generateNoneConstructor(ctx.NextStatementLineText)
	return &kftlLantanaMoodStatementLine{lineText: lineText, ctx: ctx, req: req}
}

func (l *kftlLantanaMoodStatementLine) ApplyThisLineToRequestMap(_ context.Context, _ *KFTLRequestMap) error {
	n, err := strconv.Atoi(normalizeKFTLNumberText(l.lineText))
	if err != nil {
		return newKFTLInputError("KFTL_LANTANA_INVALID_MOOD_VALUE_MESSAGE_TITLE",
			fmt.Errorf("invalid lantana mood %q: %w", l.lineText, err))
	}
	if n < 0 || n > 10 {
		return newKFTLInputError("KFTL_LANTANA_OUT_OF_RANGE_MOOD_VALUE_MESSAGE_TITLE",
			fmt.Errorf("lantana mood must be 0-10, got %d", n))
	}
	l.req.mood = n
	l.req.hasMood = true
	return nil
}
func (l *kftlLantanaMoodStatementLine) GetLabelName() string                  { return "lantanaMood" }
func (l *kftlLantanaMoodStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlLantanaMoodStatementLine) GetStatementLineText() string          { return l.lineText }
