package api

// data_types による rep の絞り込み（find_filter_data_types.go）の単体テスト。
//
// 守ること:
//   - 要求した data_type を1つも出しえない rep だけを外す（出しうる rep は残す）
//   - 迷ったら外さない規則: nil は何もしない / 予測できない値が混ざれば外さない /
//     表に無い rep・manifest の data_type が空のプラグインは外さない / rep 名が取れなければ外さない
//   - 同名の rep は出しうる値を合わせる（プラグイン本体と型別アダプタが同じ名前を使う）

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 各スタブは対応する rep インタフェースを nil で埋め込み、GetRepName だけを実装する。
// この絞り込みは rep 名と所属する一覧しか見ないので、他のメソッドは呼ばれない。
type pruneStubKmemoRep struct {
	reps.KmemoRepository
	name string
}

func (s *pruneStubKmemoRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubGitRep struct {
	reps.GitCommitLogRepository
	name string
}

func (s *pruneStubGitRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubMiRep struct {
	reps.MiRepository
	name string
}

func (s *pruneStubMiRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubTimeIsRep struct {
	reps.TimeIsRepository
	name string
}

func (s *pruneStubTimeIsRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubIDFRep struct {
	reps.IDFKyouRepository
	name string
}

func (s *pruneStubIDFRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubReKyouRep struct {
	reps.ReKyouRepository
	name string
}

func (s *pruneStubReKyouRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubMiReKyouRep struct {
	reps.MiReKyouRepository
	name string
}

func (s *pruneStubMiReKyouRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubPluginRep struct {
	reps.PluginRepository
	manifest gkill_plugin.PluginManifest
}

func (s *pruneStubPluginRep) GetRepName(context.Context) (string, error) {
	return s.manifest.RepName, nil
}
func (s *pruneStubPluginRep) GetManifest() gkill_plugin.PluginManifest { return s.manifest }

// どの一覧にも入っていない rep（新しい種類の rep を足して表を直し忘れた状態を模す）
type pruneStubUnclassifiedRep struct {
	reps.Repository
	name string
}

func (s *pruneStubUnclassifiedRep) GetRepName(context.Context) (string, error) { return s.name, nil }

type pruneStubFailingRep struct {
	reps.KmemoRepository
}

func (s *pruneStubFailingRep) GetRepName(context.Context) (string, error) {
	return "", errors.New("stub: rep name unavailable")
}

func emitsKyou(v bool) *bool { return &v }

// newPruneFixture は絞り込みの入力（全 rep を選んだ直後の MatchReps）を作る。
// rep 名はテスト用の合成値。
func newPruneFixture(requested []string) *FindKyouContext {
	kmemo := &pruneStubKmemoRep{name: "Kmemo"}
	// プラグイン本体と同じ名前を使う型別アダプタ（kmemo の一覧に入る）
	chatKmemoAdapter := &pruneStubKmemoRep{name: "ChatA"}
	git := &pruneStubGitRep{name: "GitRepo"}
	mi := &pruneStubMiRep{name: "Mi"}
	timeis := &pruneStubTimeIsRep{name: "TimeIs"}
	idf := &pruneStubIDFRep{name: "Files"}
	rekyou := &pruneStubReKyouRep{name: "ReKyou"}
	mirekyou := &pruneStubMiReKyouRep{name: "MiReKyou"}
	chat := &pruneStubPluginRep{manifest: gkill_plugin.PluginManifest{Name: "chat", RepName: "ChatA", DataType: "chat_log"}}
	visits := &pruneStubPluginRep{manifest: gkill_plugin.PluginManifest{
		Name: "visits", RepName: "Visits", DataType: "timeis_start",
		Provides: []gkill_plugin.PluginProvidedKind{
			gkill_plugin.PluginProvidesTimeIs, gkill_plugin.PluginProvidesURLog, gkill_plugin.PluginProvidesTag,
		},
	}}
	mystery := &pruneStubPluginRep{manifest: gkill_plugin.PluginManifest{Name: "mystery", RepName: "Mystery", DataType: ""}}
	gpsOnly := &pruneStubPluginRep{manifest: gkill_plugin.PluginManifest{
		Name: "gps", RepName: "GPSOnly", DataType: "gps_only", EmitsKyou: emitsKyou(false),
	}}
	unclassified := &pruneStubUnclassifiedRep{name: "Unclassified"}

	repositories := &reps.GkillRepositories{
		KmemoReps:        reps.KmemoRepositories{kmemo, chatKmemoAdapter},
		GitCommitLogReps: reps.GitCommitLogRepositories{git},
		MiReps:           reps.MiRepositories{mi},
		TimeIsReps:       reps.TimeIsRepositories{timeis},
		IDFKyouReps:      reps.IDFKyouRepositories{idf},
		ReKyouReps:       reps.ReKyouRepositories{ReKyouRepositories: []reps.ReKyouRepository{rekyou}},
		MiReKyouReps:     reps.MiReKyouRepositories{MiReKyouRepositories: []reps.MiReKyouRepository{mirekyou}},
		PluginReps:       []reps.PluginRepository{chat, visits, mystery, gpsOnly},
	}
	return &FindKyouContext{
		Repositories: repositories,
		MatchReps: map[string]reps.Repository{
			"Kmemo":        kmemo,
			"GitRepo":      git,
			"Mi":           mi,
			"TimeIs":       timeis,
			"Files":        idf,
			"ReKyou":       rekyou,
			"MiReKyou":     mirekyou,
			"ChatA":        chat,
			"Visits":       visits,
			"Mystery":      mystery,
			"Unclassified": unclassified,
		},
		ParsedFindQuery: &find.FindQuery{RepSelectionDataTypes: requested},
	}
}

func sortedMatchRepNames(findCtx *FindKyouContext) []string {
	names := make([]string, 0, len(findCtx.MatchReps))
	for name := range findCtx.MatchReps {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestPruneMatchRepsByDataTypes(t *testing.T) {
	all := []string{"ChatA", "Files", "GitRepo", "Kmemo", "Mi", "MiReKyou", "Mystery", "ReKyou", "TimeIs", "Unclassified", "Visits"}
	// 表に無い rep と、manifest の data_type が空のプラグインは常に残る
	alwaysKept := []string{"Mystery", "Unclassified"}
	keep := func(names ...string) []string {
		out := slices.Concat(names, alwaysKept)
		slices.Sort(out)
		return out
	}

	cases := []struct {
		name      string
		requested []string
		want      []string
	}{
		{"nil は絞り込まない", nil, all},
		{"git だけ", []string{"git_commit_log"}, keep("GitRepo")},
		{"kmemo は同名のプラグイン本体も残る（型別アダプタと和をとる）", []string{"kmemo"}, keep("Kmemo", "ChatA")},
		{"TimeIs の data_type は TimeIs rep と timeis を出すプラグイン", []string{"timeis_start", "timeis_end"}, keep("TimeIs", "Visits")},
		{"Mi の data_type 1つでも Mi rep は残る", []string{"mi_create"}, keep("Mi")},
		{"MiReKyou の data_type", []string{"mirekyou_check"}, keep("MiReKyou")},
		{"プラグインの型別の種類（urlog）", []string{"urlog"}, keep("Visits")},
		{"プラグイン固有の data_type", []string{"chat_log"}, keep("ChatA")},
		{"IDF", []string{"idf"}, keep("Files")},
		{"ReKyou", []string{"rekyou"}, keep("ReKyou")},
		{"複数の値は和", []string{"kmemo", "git_commit_log"}, keep("Kmemo", "ChatA", "GitRepo")},
		{"空は「出しうる rep 無し」（あとの絞り込みでも0件）", []string{}, keep()},
		{"予測できない値が混ざれば絞り込まない", []string{"git_commit_log", "no_such_type"}, all},
		{"Kyou を出さないプラグインの data_type は予測できない値", []string{"gps_only"}, all},
		{"付随データの種類は Kyou の data_type ではない", []string{"tag"}, all},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findCtx := newPruneFixture(tc.requested)
			before := len(findCtx.MatchReps)
			pruned := pruneMatchRepsByDataTypes(context.Background(), findCtx)
			got := sortedMatchRepNames(findCtx)
			if !slices.Equal(got, tc.want) {
				t.Errorf("残った rep = %v, want %v", got, tc.want)
			}
			if pruned != before-len(got) {
				t.Errorf("外した数 = %d, want %d", pruned, before-len(got))
			}
		})
	}
}

// 選択（rep_types・rep名）で既に絞られた MatchReps からは、外すだけで足さない。
func TestPruneMatchRepsByDataTypes_OnlyRemoves(t *testing.T) {
	findCtx := newPruneFixture([]string{"git_commit_log", "kmemo"})
	for name := range findCtx.MatchReps {
		if name != "Kmemo" && name != "Mi" {
			delete(findCtx.MatchReps, name)
		}
	}
	pruneMatchRepsByDataTypes(context.Background(), findCtx)
	if got, want := sortedMatchRepNames(findCtx), []string{"Kmemo"}; !slices.Equal(got, want) {
		t.Errorf("残った rep = %v, want %v", got, want)
	}
}

// rep 名が取れない rep があれば、絞り込み全体をやめる（検索は失敗させない）。
func TestPruneMatchRepsByDataTypes_SkipsWhenRepNameFails(t *testing.T) {
	findCtx := newPruneFixture([]string{"git_commit_log"})
	findCtx.Repositories.KmemoReps = append(findCtx.Repositories.KmemoReps, &pruneStubFailingRep{})
	before := sortedMatchRepNames(findCtx)
	if pruned := pruneMatchRepsByDataTypes(context.Background(), findCtx); pruned != 0 {
		t.Errorf("外した数 = %d, want 0", pruned)
	}
	if got := sortedMatchRepNames(findCtx); !slices.Equal(got, before) {
		t.Errorf("残った rep = %v, want %v（絞り込まない）", got, before)
	}
}

// rep 種別を足したら絞り込みの表にも足すこと。足し忘れても外しすぎにはならない
// （その種別の rep は「表に無い rep」として残る）が、絞り込みの効果が無くなる。
func TestRepTypeEmittableEntitiesCoversKyouRepTypes(t *testing.T) {
	for _, repType := range find.KyouRepTypes {
		if _, ok := repTypeEmittableEntities[repType]; !ok {
			t.Errorf("rep 種別 %q の出す data_type が repTypeEmittableEntities に無い", repType)
		}
	}
	for repType := range repTypeEmittableEntities {
		if !find.IsKyouRepType(repType) {
			t.Errorf("repTypeEmittableEntities の %q は find.KyouRepTypes に無い", repType)
		}
	}
}
