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
	// Locator はファイルの中の場所（FileSegment.Locator）。ファイルでなければ空
	Locator string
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

// locatedText は、記録の文や画像のどれか1つ。
type locatedText struct {
	key textKey
	// segment はファイルの中か、プラグインの本文のどこか（どちらでもなければ nil）
	segment *indexedSegment
}

// ReadMatchedTexts は、残った記録のうち kyous のものについて、検索文にいちばん近かった文を読む。
// 検索では文の見分けしか持ち回らないので、応答に載せるページの分だけをここで読む。
// 検索した後に記録が直されて文が無くなっていたら、その記録は載らない。
func (r *Result) ReadMatchedTexts(ctx context.Context, repositories *reps.GkillRepositories, kyous []reps.Kyou) (map[string]MatchedText, error) {
	wanted, dataTypes := map[string]locatedText{}, map[string]string{}
	for i := range kyous {
		if match, isMatch := r.Matches[kyous[i].ID]; isMatch {
			wanted[kyous[i].ID] = locatedText{key: match.key, segment: match.segment}
			dataTypes[kyous[i].ID] = kyous[i].DataType
		}
	}
	return readLocatedTexts(ctx, repositories, wanted, dataTypes)
}

// readLocatedTexts は「記録の ID → その記録の文のどれか」について、その文と欄を読む。dataTypes は記録の ID → 種類。
func readLocatedTexts(ctx context.Context, repositories *reps.GkillRepositories, wanted map[string]locatedText, dataTypes map[string]string) (map[string]MatchedText, error) {
	found := map[string]MatchedText{}
	// 文の持ち主の ID → その文を待っている記録の ID（リポストは元の記録の文を待つ）
	waiting := map[string][]string{}
	idsByKind := map[string][]string{}
	repostIDs := map[string]struct{}{}
	for id, located := range wanted {
		kind := kindOfDataType(dataTypes[id])
		isRepost := kind == kindReKyou || kind == kindMiReKyou
		switch {
		case located.segment != nil:
			found[id] = matchedTextOfSegment(located.segment, isRepost)
		case isRepost:
			repostIDs[id] = struct{}{}
		case textReaders[kind] != nil:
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
				if wanted[id].key != keyOfText(text.Text) {
					continue
				}
				field := fieldOfKind[kind]
				if id != text.ID {
					field = repostFieldPrefix + field
				}
				found[id] = MatchedText{Field: field, Text: text.Text}
			}
		}
	}
	for id, located := range wanted {
		if _, isFound := found[id]; isFound {
			continue
		}
		attached, err := repositories.TextReps.GetTextsByTargetID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("error at read attached texts of matched record: %w", err)
		}
		for _, row := range attached {
			if text := newRecordText(id, row.RelatedTime, row.Text, row.IsDeleted); keyOfText(text.Text) == located.key {
				found[id] = MatchedText{Field: attachedTextField, Text: text.Text}
				break
			}
		}
	}
	return found, nil
}

func matchedTextOfSegment(segment *indexedSegment, isRepost bool) MatchedText {
	matched := MatchedText{Field: "file_content", Text: segment.excerpt, Locator: segment.locator}
	switch {
	case segment.isFileName():
		matched.Field, matched.Locator = "file_name", ""
	case segment.target == TargetImage:
		matched.Field = "image"
	case segment.target == TargetText:
		matched.Field = "plugin_content"
	}
	if isRepost {
		matched.Field = repostFieldPrefix + matched.Field
	}
	return matched
}
