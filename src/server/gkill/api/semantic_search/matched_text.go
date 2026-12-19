package semantic_search

import (
	"context"
	"fmt"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// MatchedText は、検索文にいちばん近かった文と、それが記録のどの欄のものか。
type MatchedText struct {
	Field string
	Text  string
}

// fieldOfKind は記録の種類 → 意味検索の対象になる欄。textReaders の読み方と対になる。
var fieldOfKind = map[string]string{
	"kmemo":          "content",
	"kc":             "title",
	"timeis":         "title",
	"nlog":           "title,shop",
	"urlog":          "title,description",
	"mi":             "title",
	"git_commit_log": "commit_message",
}

const (
	attachedTextField = "texts"
	// repostFieldPrefix は、リポスト（rekyou / mirekyou）の元の記録の欄であることを表す
	repostFieldPrefix = "target."
)

// ReadMatchedTexts は、残った記録のうち kyous のものについて、検索文にいちばん近かった文を読む。
// 検索では文の見分けしか持ち回らないので、応答に載せる頁の分だけをここで読む。
// 検索した後に記録が直されて文が無くなっていたら、その記録は載らない。
func (r *Result) ReadMatchedTexts(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou) (map[string]MatchedText, error) {
	matched := map[string]MatchedText{}
	// 文の持ち主の ID → その文を待っている記録の ID（リポストは元の記録の文を待つ）
	waiting := map[string][]string{}
	idsByKind := map[string][]string{}
	repostIDs := map[string]struct{}{}
	for i := range kyous {
		id := kyous[i].ID
		if _, isMatch := r.Matches[id]; !isMatch || len(waiting[id]) != 0 {
			continue
		}
		kind := kindOfDataType(kyous[i].DataType)
		if kind == kindReKyou || kind == kindMiReKyou {
			repostIDs[id] = struct{}{}
		} else if textReaders[kind] != nil {
			waiting[id] = []string{id}
			idsByKind[kind] = append(idsByKind[kind], id)
		}
	}
	if len(repostIDs) != 0 {
		targets, err := readRepostTargets(ctx, repositories, func(id string) bool { _, exist := repostIDs[id]; return exist })
		if err != nil {
			return nil, err
		}
		for id, targetID := range targets {
			if len(waiting[targetID]) == 0 {
				for kind := range textReaders {
					idsByKind[kind] = append(idsByKind[kind], targetID)
				}
			}
			waiting[targetID] = append(waiting[targetID], id)
		}
	}
	for kind, ids := range idsByKind {
		texts, err := readTexts(ctx, repositories, kind, ids)
		if err != nil {
			return nil, err
		}
		for _, text := range texts {
			for _, id := range waiting[text.ID] {
				if r.Matches[id].key != keyOfText(text.Text) {
					continue
				}
				field := fieldOfKind[kind]
				if id != text.ID {
					field = repostFieldPrefix + field
				}
				matched[id] = MatchedText{Field: field, Text: text.Text}
			}
		}
	}
	for i := range kyous {
		id := kyous[i].ID
		match, isMatch := r.Matches[id]
		if _, isFound := matched[id]; isFound || !isMatch {
			continue
		}
		attached, err := repositories.TextReps.GetTextsByTargetID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("error at read attached texts of matched record: %w", err)
		}
		for _, row := range attached {
			if text := newRecordText(id, row.RelatedTime, row.Text, row.IsDeleted); keyOfText(text.Text) == match.key {
				matched[id] = MatchedText{Field: attachedTextField, Text: text.Text}
				break
			}
		}
	}
	return matched, nil
}
