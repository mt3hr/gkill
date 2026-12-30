package semantic_search

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// recordText は1つの記録から取り出した、意味検索の対象になる文。
type recordText struct {
	// ID は記録の ID（付随テキストは、付いている先の記録の ID）
	ID          string
	RelatedTime time.Time
	Text        string
	IsDeleted   bool
}

// textReaders は記録の種類 → その文を読む処理。ここに無い種類のうち、ファイルとプラグインの本文は、中身を区切ったもの（fileIndex）を使う。気分値は対象外。
//
// 金額・ボード名・URL を入れないのは、文の意味と関係がなく、近さを乱すだけだから。
// リポスト（rekyou / mirekyou）は自分の文を持たないので、元の記録の文を使う（resolveRepostTargets）。
var textReaders = map[string]func(context.Context, *reps.GkillRepositories, *find.FindQuery) ([]recordText, error){
	"kmemo": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		rows, err := repositories.KmemoReps.FindKmemo(ctx, query)
		return toRecordTexts(rows, err, func(row *reps.Kmemo) recordText {
			return newRecordText(row.ID, row.RelatedTime, row.Content, row.IsDeleted)
		})
	},
	"kc": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		rows, err := repositories.KCReps.FindKC(ctx, query)
		return toRecordTexts(rows, err, func(row *reps.KC) recordText {
			return newRecordText(row.ID, row.RelatedTime, row.Title, row.IsDeleted)
		})
	},
	"timeis": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		rows, err := repositories.TimeIsReps.FindTimeIs(ctx, query)
		return toRecordTexts(rows, err, func(row *reps.TimeIs) recordText {
			return newRecordText(row.ID, row.StartTime, row.Title, row.IsDeleted)
		})
	},
	"nlog": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		rows, err := repositories.NlogReps.FindNlog(ctx, query)
		return toRecordTexts(rows, err, func(row *reps.Nlog) recordText {
			return newRecordText(row.ID, row.RelatedTime, row.Title+" "+row.Shop, row.IsDeleted)
		})
	},
	"urlog": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		// サムネイル（base64 の画像）は使わないので、DB から読む段階で外す
		queryForURLog := *query
		queryForURLog.ExcludeURLogThumbnailImage = true
		rows, err := repositories.URLogReps.FindURLog(ctx, &queryForURLog)
		return toRecordTexts(rows, err, func(row *reps.URLog) recordText {
			return newRecordText(row.ID, row.RelatedTime, row.Title+"\n"+row.Description, row.IsDeleted)
		})
	},
	"mi": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		// IncludeXxxMi が全部 false だと、Mi の検索は必ず0件になる
		queryForMi := *query
		queryForMi.IncludeCreateMi = true
		rows, err := repositories.MiReps.FindMi(ctx, &queryForMi)
		return toRecordTexts(rows, err, func(row *reps.Mi) recordText {
			return newRecordText(row.ID, row.CreateTime, row.Title, row.IsDeleted)
		})
	},
	"git_commit_log": func(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]recordText, error) {
		rows, err := repositories.GitCommitLogReps.FindGitCommitLog(ctx, query)
		return toRecordTexts(rows, err, func(row *reps.GitCommitLog) recordText {
			return newRecordText(row.ID, row.RelatedTime, row.CommitMessage, row.IsDeleted)
		})
	},
}

func toRecordTexts[T any](rows []T, err error, convert func(*T) recordText) ([]recordText, error) {
	if err != nil {
		return nil, err
	}
	texts := make([]recordText, 0, len(rows))
	for i := range rows {
		if text := convert(&rows[i]); text.Text != "" {
			texts = append(texts, text)
		}
	}
	return texts, nil
}

func newRecordText(id string, relatedTime time.Time, text string, isDeleted bool) recordText {
	return recordText{ID: id, RelatedTime: relatedTime, Text: strings.TrimSpace(text), IsDeleted: isDeleted}
}

const (
	kindReKyou   = "rekyou"
	kindMiReKyou = "mirekyou"
	// kindFile はファイルの記録（中身は files.go が扱う）
	kindFile = "idf"
)

// kindOfProjection は検索結果での data_type 名（mi_create / timeis_start など）→ 記録の種類。
var kindOfProjection = func() map[string]string {
	kinds := map[string]string{}
	for kind, projections := range find.EntityDataTypeProjections {
		for _, projection := range projections {
			kinds[projection] = kind
		}
	}
	return kinds
}()

// kindOfDataType は検索結果の data_type を記録の種類へ変換する。
func kindOfDataType(dataType string) string {
	if kind, isProjection := kindOfProjection[dataType]; isProjection {
		return kind
	}
	return dataType
}

// maxIDsToReadByID を超えたら、ID で絞らずに全部読む。
// ID の指定は数千件ごとに分けて検索するので（dao/reps の findChunkedByIDs）、多いと全部読むより遅い。
const maxIDsToReadByID = 4000

// readTexts は種類 kind の文を読む。ids が nil なら全部。
func readTexts(ctx context.Context, repositories *reps.GkillRepositories, kind string, ids []string) ([]recordText, error) {
	if len(ids) > maxIDsToReadByID {
		ids = nil
	}
	texts, err := textReaders[kind](ctx, repositories, &find.FindQuery{IDs: ids, OnlyLatestData: true})
	if err != nil {
		return nil, fmt.Errorf("error at read %s texts for semantic search: %w", kind, err)
	}
	return texts, nil
}

// readAttachedTexts は付随テキストを全部読む。ID は付いている先の記録のもの。
//
// 記録と文の対応を覚える仕組み（userState.texts）には載せない。付随テキストを足しても直しても、
// 付いている先の記録の更新時刻は変わらないので、古くなったことに気付けない。
func readAttachedTexts(ctx context.Context, repositories *reps.GkillRepositories) ([]recordText, error) {
	rows, err := repositories.TextReps.FindTexts(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		return nil, fmt.Errorf("error at read attached texts for semantic search: %w", err)
	}
	texts := make([]recordText, 0, len(rows))
	for i := range rows {
		text := newRecordText(rows[i].TargetID, rows[i].RelatedTime, rows[i].Text, rows[i].IsDeleted)
		if !text.IsDeleted && text.Text != "" {
			texts = append(texts, text)
		}
	}
	return texts, nil
}

// readRepostTargets は「リポストの ID → 元の記録の ID」を返す。isWanted が false の ID は飛ばす。
func readRepostTargets(ctx context.Context, repositories *reps.GkillRepositories, isWanted func(id string) bool) (map[string]string, error) {
	targets := map[string]string{}
	// FindReKyou は検索条件を見ずに全件返すので、ここで絞る
	rekyous, err := repositories.ReKyouReps.FindReKyou(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		return nil, fmt.Errorf("error at read rekyou targets for semantic search: %w", err)
	}
	for i := range rekyous {
		if isWanted(rekyous[i].ID) {
			targets[rekyous[i].ID] = rekyous[i].TargetID
		}
	}
	mirekyous, err := repositories.MiReKyouReps.FindMiReKyou(ctx, &find.FindQuery{OnlyLatestData: true, IncludeCreateMi: true})
	if err != nil {
		return nil, fmt.Errorf("error at read mirekyou targets for semantic search: %w", err)
	}
	for i := range mirekyous {
		if isWanted(mirekyous[i].ID) {
			targets[mirekyous[i].ID] = mirekyous[i].TargetID
		}
	}
	return targets, nil
}
