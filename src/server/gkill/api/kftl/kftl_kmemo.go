package kftl

import (
	"context"
	"fmt"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// ─── KFTLKmemoStatementLine ───────────────────────────────────────────────────

// kftlKmemoStatementLine handles plain text (default) lines and accumulates
// multi-line Kmemo content.
// Mirrors: src/classes/kftl/kftl_kmemo/kftl-kmemo-statement-line.ts
type kftlKmemoStatementLine struct {
	lineText string
	ctx      *KFTLStatementLineContext
}

func newKFTLKmemoStatementLine(lineText string, ctx *KFTLStatementLineContext) *kftlKmemoStatementLine {
	// Determine target_id:
	//   - if prev was prototype → reuse its target_id
	//   - if prev was also a Kmemo line → reuse its target_id
	//   - otherwise → generate new UUID
	prevLine := ctx.GetPrevLine()
	var targetID string
	if prevLine != nil && prevLine.GetContext().ThisIsPrototype {
		targetID = prevLine.GetContext().ThisStatementLineTargetID
	} else if prevLineIsKmemo(ctx) {
		targetID = prevLine.GetContext().ThisStatementLineTargetID
	} else {
		targetID = sqlite3impl.GenerateNewID()
	}
	ctx.ThisStatementLineTargetID = targetID
	// next line keeps same target_id (continuation)
	ctx.NextStatementLineTargetID = &targetID

	return &kftlKmemoStatementLine{lineText: lineText, ctx: ctx}
}

// prevLineIsKmemo checks if the previous statement line was a Kmemo line.
func prevLineIsKmemo(ctx *KFTLStatementLineContext) bool {
	lines := ctx.KFTLStatementLines
	if len(lines) >= 1 {
		_, ok := lines[len(lines)-1].(*kftlKmemoStatementLine)
		return ok
	}
	return false
}

func (l *kftlKmemoStatementLine) ApplyThisLineToRequestMap(_ context.Context, requestMap *KFTLRequestMap) error {
	// 「既知のプレフィックス＋同じ行に引数」はここで処理される。
	// プレフィックスの判定は完全一致なので `/mood 8` は本文扱いになり、
	// 気分記録のつもりが本文「/mood 8」のメモ1件になっていた（エラーも警告も無し）。
	// 本文として正当な行と区別できるのはこの1点だけなので、ここで捕まえる。
	if prefix, ok := prefixWrittenWithArgument(l.lineText); ok {
		return newKFTLInputError("KFTL_PREFIX_MUST_BE_ALONE_ON_LINE_MESSAGE_TITLE",
			fmt.Errorf("prefix %q must be alone on its line; put the value on the next line", prefix))
	}

	targetID := l.ctx.ThisStatementLineTargetID

	// Mirrors TS try/catch: if the existing entry is not a KmemoRequest (e.g. PrototypeRequest),
	// create a new KmemoRequest; requestMap.Set inherits tags/texts from the prototype.
	var kmemoReq *kftlKmemoRequest
	if existing, ok := requestMap.Get(targetID); ok {
		kmemoReq, _ = existing.(*kftlKmemoRequest)
	}
	if kmemoReq == nil {
		newReq := newKFTLKmemoRequest(targetID, l.ctx)
		if err := requestMap.Set(targetID, newReq); err != nil {
			return err
		}
		found, _ := requestMap.Get(targetID)
		kmemoReq = found.(*kftlKmemoRequest)
	}
	kmemoReq.addKmemoLine(l.lineText)
	return nil
}

func (l *kftlKmemoStatementLine) GetLabelName() string                  { return "kmemo" }
func (l *kftlKmemoStatementLine) GetContext() *KFTLStatementLineContext { return l.ctx }
func (l *kftlKmemoStatementLine) GetStatementLineText() string          { return l.lineText }

// ─── KFTLKmemoRequest ────────────────────────────────────────────────────────

// kftlKmemoRequest accumulates Kmemo content and writes it to the repository.
// Mirrors: src/classes/kftl/kftl_kmemo/kftl-kmemo-request.ts
type kftlKmemoRequest struct {
	KFTLRequestBase
	contentLines []string
}

func newKFTLKmemoRequest(requestID string, ctx *KFTLStatementLineContext) *kftlKmemoRequest {
	return &kftlKmemoRequest{
		KFTLRequestBase: KFTLRequestBase{
			RequestID:  requestID,
			Ctx:        ctx,
			CreateTime: nowFromCtx(ctx),
		},
	}
}

func (r *kftlKmemoRequest) addKmemoLine(line string) {
	r.contentLines = append(r.contentLines, line)
}

// ValidateContent は本文が空白だけのメモを入力エラーにする。
//
// 2026-09-15 まで DoRequest が「空なら何も書かずに nil」で済ませていて、本文無しで「！」を打つ・
// `。タグ` の後ろに空行だけ・`、` の後ろが空行、のどれも 200「保存しました」でタブが閉じていた
// （旧 Web の TS は ERR900012 で送信を止めていた）。
// 判定は「全行が空白」。joinLines は ["",""] を "\n" にするので `== ""` では
// 改行だけのメモが本文 "\n" として書かれてしまう（旧 TS の add_kmemo_line は空行をまとめていた）。
// 本文があれば末尾の空行はそのまま（`メモ\n\n\n` はエラーにしない。TestAnalyze_BlankKmemoIsNotAnError）。
func (r *kftlKmemoRequest) ValidateContent() error {
	if strings.TrimSpace(joinLines(r.contentLines)) == "" {
		return newKFTLInputError("KFTL_KMEMO_BLANK_SKIP_SAVE_MESSAGE_TITLE",
			fmt.Errorf("kmemo content is blank: id=%s", r.RequestID))
	}
	return nil
}

func (r *kftlKmemoRequest) DoRequest(ctx context.Context) error {
	// prepareRequests が先に弾く。ここは書き込みフェーズまで来てしまった経路の二重の防御線
	if err := r.ValidateContent(); err != nil {
		return err
	}
	content := joinLines(r.contentLines)

	if err := r.doBaseRequest(ctx, r.RequestID, r.GetRelatedTime()); err != nil {
		return err
	}

	relatedTime := r.GetRelatedTime()
	now := r.CreateTime
	kmemo := reps.Kmemo{
		ID:           r.RequestID,
		Content:      content,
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
	err := r.Ctx.Repositories.TempReps.KmemoTempRep.AddKmemoInfo(ctx, kmemo, r.Ctx.TXID, r.Ctx.UserID, r.Ctx.Device)
	if err != nil {
		return fmt.Errorf("error at add kmemo info id=%s: %w", r.RequestID, err)
	}
	r.recordCreated("kmemo", kmemo.ID, r.GetRelatedTime())
	return nil
}

// CloneForRepeat は繰り返しの1回ぶんを作る。日時は related_time だけなので基底に任せる。
func (r *kftlKmemoRequest) CloneForRepeat(newRequestID string, dayShift int) KFTLRequest {
	c := *r
	c.KFTLRequestBase = r.cloneBase(newRequestID, dayShift)
	c.contentLines = append([]string(nil), r.contentLines...)
	return &c
}

// joinLines joins content lines with newline, mirroring TS add_kmemo_line behaviour.
func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	result := lines[0]
	for i := 1; i < len(lines); i++ {
		result += "\n" + lines[i]
	}
	return result
}
