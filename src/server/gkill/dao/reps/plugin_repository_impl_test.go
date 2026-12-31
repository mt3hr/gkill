package reps

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// プラグインリポジトリはプラグインバイナリをサブプロセスとして起動し、
// 改行区切りJSONで会話する。外部バイナリをビルドせずにこれを検証するため、
// 標準ライブラリ os/exec のテストで使われている「テストバイナリ自身を再execする」
// 方式をとる。TestMain が環境変数を見て、テスト用プラグインとして通信仕様に従って応答する。
//
// pluginRepositoryImpl は実行ファイルを filepath.Join(pluginDir, Executable[+".exe"])
// で解決するので、pluginDir にテストバイナリのあるディレクトリ、Executable に
// テストバイナリ名（Windowsでは .exe を除いたもの）を渡すと自分自身が起動する。

const (
	envPluginMode      = "GKILL_TEST_PLUGIN_MODE"
	envPluginBehavior  = "GKILL_TEST_PLUGIN_BEHAVIOR"
	envPluginStateFile = "GKILL_TEST_PLUGIN_STATE_FILE"
	envPluginStartLog  = "GKILL_TEST_PLUGIN_START_LOG"

	// fakeAttachmentKey は、テスト用プラグインのどの記録にもある添付のキー。
	fakeAttachmentKey = "photo-1"

	behaviorNormal    = "normal"
	behaviorCrashOnce = "crash_once"
	behaviorHang      = "hang"
	// behaviorGate はリクエストを受け取った事実を記録してから、
	// テストが解放ファイルを作るまで応答を止める。
	// 「一定時間sleepしてから応答する」だと、テスト側のキャンセルより先に
	// 応答が届いてしまう可能性があり、誤ったコードでもテストが通る
	// （誤ってテスト成功になる）。ファイルなら順序を確実に作れる。
	behaviorGate = "gate"
	// behaviorTyped は型別データ・付随データ・GPSログを返す。
	// リクエストのたびにコマンド名を state ファイルに追記するので、
	// 「アダプタが1件ずつプラグインへ問い合わせていないか」を回数で検査できる。
	behaviorTyped = "typed"
	// behaviorMultiRep は get_rep_name で複数の rep 名（rep_names）を申告する。
	// 呼ばれた回数を state ファイルに追記し、statePath+".rep_names_fail" があれば
	// errors を返す。find_kyous はリポジトリ名を rep_name に持つ Kyou を返す。
	behaviorMultiRep = "multi_rep"
	// behaviorTypedMixed は1本のプラグインが TimeIs / URLog / Kmemo を混ぜて返す。
	// 種類ごとの振り分けと、プラグインの TimeIs の playing_time 絞り込みを検査する。
	// 終了した TimeIs の終了の Kyou（timeis_end）は、頼まれていなくても**常に**返す
	// （取り決めを守らないプラグインを模す。gkill 側が IncludeEndTimeIs で除外することを検査する）。
	behaviorTypedMixed = "typed_mixed"
	// behaviorEchoFindQuery は find_kyous で受け取った find_query の中身を Kyou の ID に詰めて返す。
	// gkill が FindQuery 全体と WordsSkipIDMatch を運べているかを見えるようにする（ADR-0318）。
	behaviorEchoFindQuery = "echo_find_query"
)

// fakeMultiRepNames は behaviorMultiRep のテスト用プラグインが申告する rep 名（重複と空を含む加工前の値）。
var fakeMultiRepNames = []string{"repo-beta", "repo-alpha", "", "repo-alpha"}

// fakeTypedKyouCount は behaviorTyped のテスト用プラグインが返すKyouの件数。
const fakeTypedKyouCount = 3

// fakeGPSLogTotal は behaviorTyped のテスト用プラグインが返すGPSログの総点数。
// pluginGPSLogPageSize より小さいので1ページで返るが、
// テストは Limit を小さくして複数ページを作る。
const fakeGPSLogTotal = 250

func TestMain(m *testing.M) {
	if os.Getenv(envPluginMode) != "" {
		runFakePlugin()
		return
	}
	os.Exit(runTestsOutsideGkillHome(m))
}

// runTestsOutsideGkillHome は、install_tools とキャッシュの保存先を空の一時フォルダーへ向けてからテストを実行する。
// デフォルトは $HOME/gkill の下なので、そのままだと、テストを実行した PC の本番の gkill に入れた ffmpeg を使ってしまう。
// キャッシュは、gkill を使っていない PC にも $HOME/gkill/caches を作ってしまう（NewGkillRepositories）。
func runTestsOutsideGkillHome(m *testing.M) int {
	home, err := os.MkdirTemp("", "gkill-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(home) }()
	gkill_options.ToolsDir = filepath.Join(home, "tools")
	gkill_options.CacheDir = filepath.Join(home, "caches")
	return m.Run()
}

// runFakePlugin はテスト用プラグインとして stdin/stdout でプロトコルを処理する。
// テストバイナリが再execされたときだけ実行される。
func runFakePlugin() {
	// 起動された事実を記録する（遅延起動・再起動の確認に使う）
	if logPath := os.Getenv(envPluginStartLog); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintln(f, "started "+os.Getenv(PluginUserDataEnv))
			f.Close()
		}
	}

	behavior := os.Getenv(envPluginBehavior)
	if behavior == "" {
		behavior = behaviorNormal
	}

	// crash_once: 初回起動のプロセスだけ、最初のリクエストを受けた直後に異常終了する。
	// 2回目以降の起動では通常動作する（自動再起動の確認用）。
	crashThisRun := false
	if behavior == behaviorCrashOnce {
		statePath := os.Getenv(envPluginStateFile)
		if _, err := os.Stat(statePath); os.IsNotExist(err) {
			_ = os.WriteFile(statePath, []byte("crashed"), 0o600)
			crashThisRun = true
		}
	}

	encoder := json.NewEncoder(os.Stdout)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for scanner.Scan() {
		var req gkill_plugin.PluginRequest
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			_ = encoder.Encode(gkill_plugin.PluginResponse{Errors: []string{"invalid request"}})
			continue
		}

		if crashThisRun {
			// レスポンスを返さずにプロセスごと終了する＝クラッシュを模す
			os.Exit(1)
		}
		if behavior == behaviorHang {
			// contextキャンセルでリクエストが打ち切られることを確認するため応答しない。
			// select{} や <-chan だと Go のデッドロック検出でプロセスが異常終了してしまい
			// 「クラッシュ→自動再起動」の経路に入ってしまうので、Sleepで待つ。
			time.Sleep(time.Hour)
		}
		// close はテストの後片付け（t.Cleanup の Close）で使うので止めない。
		if behavior == behaviorGate && req.Command != "close" {
			statePath := os.Getenv(envPluginStateFile)
			if f, err := os.OpenFile(statePath+".received", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
				fmt.Fprintln(f, req.ID)
				_ = f.Close()
			}
			for {
				if _, err := os.Stat(statePath + ".release"); err == nil {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
		}

		// typed のときは、どのコマンドが何回来たかを記録する。
		// アダプタがプラグインへ問い合わせていないことを回数で検査するために使う。
		if behavior == behaviorTyped {
			if statePath := os.Getenv(envPluginStateFile); statePath != "" {
				if f, err := os.OpenFile(statePath+".commands", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
					fmt.Fprintln(f, req.Command)
					_ = f.Close()
				}
			}
		}

		resp := gkill_plugin.PluginResponse{ID: req.ID}
		if behavior == behaviorTyped {
			switch req.Command {
			case "find_kyous":
				resp.Kyous = fakeTypedPluginKyous()
				_ = encoder.Encode(resp)
				continue
			case "get_gps_logs":
				offset, limit := 0, fakeGPSLogTotal
				if req.GPSLogQuery != nil {
					offset = req.GPSLogQuery.Offset
					if req.GPSLogQuery.Limit > 0 {
						limit = req.GPSLogQuery.Limit
					}
				}
				base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				for i := offset; i < offset+limit && i < fakeGPSLogTotal; i++ {
					resp.GPSLogs = append(resp.GPSLogs, gkill_plugin.PluginGPSLog{
						RelatedTime: base.Add(time.Duration(i) * time.Minute),
						Latitude:    35.0 + float64(i)/10000.0,
						Longitude:   139.0 + float64(i)/10000.0,
					})
				}
				resp.HasMoreGPSLogs = offset+len(resp.GPSLogs) < fakeGPSLogTotal
				_ = encoder.Encode(resp)
				continue
			}
		}
		if behavior == behaviorTypedMixed && req.Command == "find_kyous" {
			resp.Kyous = fakeMixedPluginKyous()
			_ = encoder.Encode(resp)
			continue
		}
		if behavior == behaviorEchoFindQuery && req.Command == "find_kyous" {
			resp.Kyous = fakeEchoFindQueryKyous(req.Query)
			_ = encoder.Encode(resp)
			continue
		}
		if behavior == behaviorMultiRep {
			statePath := os.Getenv(envPluginStateFile)
			switch req.Command {
			case "get_rep_name":
				if f, err := os.OpenFile(statePath+".rep_names_calls", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
					fmt.Fprintln(f, req.ID)
					_ = f.Close()
				}
				if _, err := os.Stat(statePath + ".rep_names_fail"); err == nil {
					resp.Errors = []string{"rep names unavailable"}
				} else {
					resp.RepName = "fake_plugin_rep"
					resp.RepNames = append([]string{}, fakeMultiRepNames...)
				}
				_ = encoder.Encode(resp)
				continue
			case "find_kyous":
				k1 := fakePluginKyou("commit-1")
				k1.RepName = "repo-beta"
				k2 := fakePluginKyou("commit-2")
				k2.RepName = "repo-alpha"
				resp.Kyous = []gkill_plugin.PluginKyou{k1, k2}
				_ = encoder.Encode(resp)
				continue
			}
		}
		switch req.Command {
		case "find_kyous":
			// クエリのWordsをそのままKyouのIDに詰めて返し、
			// gkill側がPluginQueryへ正しく変換できているかを見えるようにする
			words := []string{}
			if req.Query != nil {
				words = req.Query.Words
			}
			for _, w := range words {
				resp.Kyous = append(resp.Kyous, fakePluginKyou("word:"+w))
			}
			resp.Kyous = append(resp.Kyous, fakePluginKyou("always"))
		case "get_kyou":
			// リクエストのKyouIDをそのまま返す。並行呼び出しでレスポンスが
			// 取り違わっていないことをこれで判定する。
			k := fakePluginKyou(req.KyouID)
			resp.Kyou = &k
		case "get_rep_name":
			resp.RepName = "fake_plugin_rep"
		case "get_content_html":
			resp.HTML = "<p>" + req.KyouID + "</p>"
			resp.Attachments = []gkill_plugin.PluginAttachment{{Key: fakeAttachmentKey, Name: "a.jpg", MimeType: "image/jpeg", SizeBytes: int64(len(req.KyouID))}}
		case "get_attachment":
			// 中身は Kyou の ID。範囲と、gkill が大きさの上限を付けて頼んでいることを確かめる
			if query := req.AttachmentQuery; query == nil || query.Limit != PluginAttachmentChunkBytes {
				resp.Errors = []string{"invalid attachment query"}
			} else if query.Key == fakeAttachmentKey {
				resp.Attachment = &gkill_plugin.PluginAttachmentChunk{Data: []byte(req.KyouID[query.Offset:]), SizeBytes: int64(len(req.KyouID))}
			}
		case "get_config_html":
			resp.HTML = "<form>fake config</form>"
		case "post_config":
			// 受け取ったフォームを設定ファイルに書き出す代わりに、
			// 呼び出し側から確認できるよう一時ファイルへ書き出す
			if statePath := os.Getenv(envPluginStateFile); statePath != "" {
				b, _ := json.Marshal(req.FormData)
				_ = os.WriteFile(statePath+".posted", b, 0o600)
			}
		case "ping":
			resp.Pong = true
		case "close":
			_ = encoder.Encode(resp)
			return
		default:
			resp.Errors = []string{"unknown command: " + req.Command}
		}
		_ = encoder.Encode(resp)
	}
}

// fakeTypedPluginKyous は型別データ・付随データ付きのKyouを返す。
// KC / Kmemo と、タグ・テキスト・通知を混ぜてある。
func fakeTypedPluginKyous() []gkill_plugin.PluginKyou {
	now := time.Date(2026, 8, 9, 12, 0, 0, 0, time.UTC)
	kyous := []gkill_plugin.PluginKyou{}
	for i := range fakeTypedKyouCount {
		kyou := fakePluginKyou(fmt.Sprintf("typed-%d", i))
		kyou.RelatedTime = now.AddDate(0, 0, -i)
		kyou.CreateTime = kyou.RelatedTime
		kyou.UpdateTime = kyou.RelatedTime
		kyou.DataType = "kc"
		kyou.Typed = &gkill_plugin.PluginTypedData{
			KC: &gkill_plugin.PluginKC{
				Title:    fmt.Sprintf("歩数%d", i),
				NumValue: json.Number(fmt.Sprintf("%d", 1000+i)),
			},
		}
		kyou.Tags = []string{"fitbit", fmt.Sprintf("歩数%d", i)}
		kyou.Texts = []string{fmt.Sprintf("メモ%d", i)}
		kyou.Notifications = []gkill_plugin.PluginNotification{
			{Content: fmt.Sprintf("通知%d", i), NotificationTime: kyou.RelatedTime},
		}
		kyous = append(kyous, kyou)
	}
	return kyous
}

// fakeMixedBaseTime は behaviorTypedMixed の記録の基準時刻（テストの固定値）。
var fakeMixedBaseTime = time.Date(2026, 8, 9, 10, 0, 0, 0, time.UTC)

// fakeMixedPluginKyous は TimeIs（終了あり・終了なし）・URLog・Kmemo を1件ずつ混ぜて返す。
// data_type は種類ごとの正確な値（timeis_start / urlog / kmemo）にしてある。
// 終了ありの TimeIs は、同じ ID で終了の Kyou（timeis_end、related_time は終了時刻）も返す。
//
//	mixed-timeis-closed: 10:00〜11:00（timeis_start と timeis_end の2件）
//	mixed-timeis-open:   12:00〜（終了なし。timeis_start だけ）
func fakeMixedPluginKyous() []gkill_plugin.PluginKyou {
	base := fakeMixedBaseTime
	closedEnd := base.Add(time.Hour)
	mk := func(id, dataType string, related time.Time, typed *gkill_plugin.PluginTypedData) gkill_plugin.PluginKyou {
		kyou := fakePluginKyou(id)
		kyou.DataType = dataType
		kyou.RelatedTime = related
		kyou.CreateTime = related
		kyou.UpdateTime = related
		kyou.Typed = typed
		kyou.Tags = []string{"TagA"}
		return kyou
	}
	// 終了の Kyou は開始と同じバージョン（UpdateTime）を持つ。バージョンが違うと索引は新しいほうだけを残す。
	closedEndKyou := mk("mixed-timeis-closed", "timeis_end", closedEnd, &gkill_plugin.PluginTypedData{
		TimeIs: &gkill_plugin.PluginTimeIs{Title: "区間あり", StartTime: base, EndTime: &closedEnd},
	})
	closedEndKyou.CreateTime = base
	closedEndKyou.UpdateTime = base
	return []gkill_plugin.PluginKyou{
		mk("mixed-timeis-closed", "timeis_start", base, &gkill_plugin.PluginTypedData{
			TimeIs: &gkill_plugin.PluginTimeIs{Title: "区間あり", StartTime: base, EndTime: &closedEnd},
		}),
		closedEndKyou,
		mk("mixed-timeis-open", "timeis_start", base.Add(2*time.Hour), &gkill_plugin.PluginTypedData{
			TimeIs: &gkill_plugin.PluginTimeIs{Title: "終了なし", StartTime: base.Add(2 * time.Hour)},
		}),
		mk("mixed-urlog", "urlog", base, &gkill_plugin.PluginTypedData{
			URLog: &gkill_plugin.PluginURLog{URL: "https://example.com/", Title: "例"},
		}),
		mk("mixed-kmemo", "kmemo", base, &gkill_plugin.PluginTypedData{
			Kmemo: &gkill_plugin.PluginKmemo{Content: "メモ"},
		}),
	}
}

// fakeEchoFindQueryKyous は受け取った問い合わせを、ID が "項目=値" の Kyou の並びにして返す。
// find_query が無ければ "find_query=nil" を返す。IDs と Reps は nil と [] を区別して書く。
func fakeEchoFindQueryKyous(query *gkill_plugin.PluginQuery) []gkill_plugin.PluginKyou {
	listOf := func(values []string) string {
		if values == nil {
			return "nil"
		}
		return "[" + strings.Join(values, ",") + "]"
	}
	ids := []string{}
	if query == nil || query.FindQuery == nil {
		ids = append(ids, "find_query=nil")
	} else {
		findQuery := query.FindQuery
		ids = append(ids,
			fmt.Sprintf("include_end_timeis=%t", findQuery.IncludeEndTimeIs),
			"ids="+listOf(findQuery.IDs),
			"reps="+listOf(findQuery.Reps),
			fmt.Sprintf("update_cache=%t", findQuery.UpdateCache),
		)
	}
	if query != nil {
		ids = append(ids, fmt.Sprintf("words_skip_id_match=%t", query.WordsSkipIDMatch))
	}
	kyous := []gkill_plugin.PluginKyou{}
	for _, id := range ids {
		kyous = append(kyous, fakePluginKyou(id))
	}
	return kyous
}

func fakePluginKyou(id string) gkill_plugin.PluginKyou {
	now := time.Now().Truncate(time.Second)
	return gkill_plugin.PluginKyou{
		ID:          id,
		RepName:     "fake_plugin_rep",
		DataType:    "fake_plugin_kyou",
		RelatedTime: now,
		CreateTime:  now,
		UpdateTime:  now,
	}
}

// fakePlugin はテスト用プラグインを起動するリポジトリと、その観測用ファイルパス。
type fakePlugin struct {
	rep PluginRepository
	// startLog にはテスト用プラグインが起動するたびに1行追記される
	startLog string
	// statePath はテスト用プラグインの状態ファイル。post_config の内容は
	// statePath+".posted" に書き出される
	statePath string
}

// newFakePluginRepository は自分自身（テストバイナリ）をプラグインとして起動する
// リポジトリを組み立てる。
func newFakePluginRepository(t *testing.T, behavior string) fakePlugin {
	t.Helper()
	return newFakePluginRepositoryWithProvides(t, behavior, nil)
}

// newFakePluginRepositoryWithProvides は provides 付きのmanifestでテスト用プラグインを組み立てる。
// 型別データ・付随データ・GPSログのアダプタを検証するときに使う。
func newFakePluginRepositoryWithProvides(t *testing.T, behavior string, provides []gkill_plugin.PluginProvidedKind) fakePlugin {
	t.Helper()

	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable failed: %v", err)
	}
	pluginDir := filepath.Dir(exePath)
	execName := strings.TrimSuffix(filepath.Base(exePath), ".exe")

	tmpDir := t.TempDir()
	startLog := filepath.Join(tmpDir, "start.log")
	statePath := filepath.Join(tmpDir, "state")
	t.Setenv(envPluginMode, "1")
	t.Setenv(envPluginBehavior, behavior)
	t.Setenv(envPluginStateFile, statePath)
	t.Setenv(envPluginStartLog, startLog)

	manifest := gkill_plugin.PluginManifest{
		ProtocolVersion: "1",
		Name:            "fake_plugin",
		Version:         "1.0.0",
		DataType:        "fake_plugin_kyou",
		RepName:         "fake_plugin_rep",
		Executable:      execName,
		Provides:        provides,
	}

	rep := NewPluginRepository("testuser", pluginDir, manifest, nil)
	t.Cleanup(func() { _ = rep.Close(context.Background()) })
	return fakePlugin{rep: rep, startLog: startLog, statePath: statePath}
}

// TestPluginRepository_PassesUserDataDir は、利用者のデータのフォルダが、起動するプラグインにだけ渡ることを確認する。
// gkill 自身の環境変数に入れると、ほかの利用者のプラグインが別の人のフォルダを読む（ADR-0327）。
func TestPluginRepository_PassesUserDataDir(t *testing.T) {
	if PluginUserDataEnv != sdk.UserDataEnv {
		t.Fatalf("環境変数の名前が SDK と違う: %q, %q", PluginUserDataEnv, sdk.UserDataEnv)
	}
	fake := newFakePluginRepository(t, behaviorNormal)
	want := filepath.Join(t.TempDir(), "testuser")
	fake.rep.(*pluginRepositoryImpl).userDataDir = func() string { return want }
	if _, err := fake.rep.GetRepName(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := fake.rep.GetConfigHTML(context.Background()); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(fake.startLog)
	if err != nil || strings.TrimSpace(string(log)) != "started "+want {
		t.Errorf("プラグインに渡った値 = %q (%v), want %q", log, err, want)
	}
	if got, ok := os.LookupEnv(PluginUserDataEnv); ok {
		t.Errorf("gkill 自身の環境変数に入っている: %q", got)
	}
}

// waitPluginReceived は behaviorGate のテスト用プラグインが want 件のリクエストを
// 受け取るまで待つ。「リクエストは届いたがまだ応答していない」状態を確実に作るために使う。
func waitPluginReceived(t *testing.T, statePath string, want int) {
	t.Helper()
	receivedLog := statePath + ".received"
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := os.ReadFile(receivedLog)
		if err == nil && strings.Count(string(b), "\n") >= want {
			return
		}
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("read received log: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("プラグインが %d 件目のリクエストを受け取らなかった", want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// releasePlugin は behaviorGate で止めている応答を解放する。
func releasePlugin(t *testing.T, statePath string) {
	t.Helper()
	if err := os.WriteFile(statePath+".release", []byte("go"), 0o600); err != nil {
		t.Fatalf("解放ファイルの作成に失敗した: %v", err)
	}
}

// countPluginStarts はテスト用プラグインが何回起動したかを返す。
func countPluginStarts(t *testing.T, startLog string) int {
	t.Helper()
	b, err := os.ReadFile(startLog)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatalf("read start log: %v", err)
	}
	return strings.Count(string(b), "started")
}

// TestPluginRepository_StartsLazily は、リポジトリを作っただけでは
// プロセスが起動せず、最初のクエリで初めて起動することを確認する。
// ユーザが1つもプラグインを使っていない画面で無駄にプロセスが増えないための性質。
func TestPluginRepository_StartsLazily(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)

	if n := countPluginStarts(t, fp.startLog); n != 0 {
		t.Fatalf("リポジトリ生成だけでプラグインが %d 回起動している", n)
	}

	if _, err := fp.rep.FindKyous(context.Background(), &find.FindQuery{}); err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
	if n := countPluginStarts(t, fp.startLog); n != 1 {
		t.Errorf("初回クエリ後の起動回数 = %d, want 1", n)
	}

	// 2回目のクエリでプロセスは再利用される
	if _, err := fp.rep.GetKyou(context.Background(), "id-1", nil); err != nil {
		t.Fatalf("GetKyou failed: %v", err)
	}
	if n := countPluginStarts(t, fp.startLog); n != 1 {
		t.Errorf("2回目のクエリ後の起動回数 = %d, want 1（プロセスが使い回されていない）", n)
	}
}

// TestPluginRepository_RoundTrip はstdio越しのリクエスト/レスポンスが
// 送って返ってくることと、FindQuery→PluginQueryの変換が働いていることを確認する。
func TestPluginRepository_RoundTrip(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)
	ctx := context.Background()

	t.Run("FindKyous", func(t *testing.T) {
		query := &find.FindQuery{Words: []string{"alpha", "beta"}}
		got, err := fp.rep.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("FindKyous failed: %v", err)
		}
		kyous, ok := got["fake_plugin_rep"]
		if !ok {
			t.Fatalf("rep_name をキーにした結果が返っていない: %v", got)
		}
		ids := map[string]bool{}
		for _, k := range kyous {
			ids[k.ID] = true
		}
		// テスト用プラグインはPluginQuery.Wordsをそのまま返すので、
		// FindQuery.Words が変換されて届いていることがここで分かる
		for _, want := range []string{"word:alpha", "word:beta"} {
			if !ids[want] {
				t.Errorf("%q が結果にない（Wordsがプラグインに渡っていない）: %v", want, ids)
			}
		}
	})

	t.Run("GetKyou", func(t *testing.T) {
		kyou, err := fp.rep.GetKyou(ctx, "kyou-123", nil)
		if err != nil {
			t.Fatalf("GetKyou failed: %v", err)
		}
		if kyou == nil {
			t.Fatal("GetKyou returned nil")
		}
		if kyou.ID != "kyou-123" {
			t.Errorf("ID = %q, want %q", kyou.ID, "kyou-123")
		}
		if kyou.DataType != "fake_plugin_kyou" {
			t.Errorf("DataType = %q, want %q", kyou.DataType, "fake_plugin_kyou")
		}
	})

	t.Run("GetKyouHistories", func(t *testing.T) {
		histories, err := fp.rep.GetKyouHistories(ctx, "kyou-456")
		if err != nil {
			t.Fatalf("GetKyouHistories failed: %v", err)
		}
		if len(histories) != 1 || histories[0].ID != "kyou-456" {
			t.Errorf("histories = %+v, want 1件で ID=kyou-456", histories)
		}
	})

	t.Run("GetRepName", func(t *testing.T) {
		// マニフェスト由来の値を返す（プラグインには問い合わせない）
		name, err := fp.rep.GetRepName(ctx)
		if err != nil {
			t.Fatalf("GetRepName failed: %v", err)
		}
		if name != "fake_plugin_rep" {
			t.Errorf("RepName = %q, want %q", name, "fake_plugin_rep")
		}
	})
}

// TestPluginRepository_ContentAndConfigCommands は、プラグイン詳細ビューと
// 設定ダイアログが使うコマンド群がstdio越しに送って正しく返ってくることを確認する。
func TestPluginRepository_ContentAndConfigCommands(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)
	ctx := context.Background()

	t.Run("GetContent", func(t *testing.T) {
		content, err := fp.rep.GetContent(ctx, "kyou-777")
		if err != nil {
			t.Fatalf("GetContent failed: %v", err)
		}
		if !strings.Contains(content.HTML, "kyou-777") {
			t.Errorf("HTML = %q, want kyou-777 を含む", content.HTML)
		}
		if len(content.Attachments) != 1 || content.Attachments[0].Key != fakeAttachmentKey {
			t.Errorf("Attachments = %+v, want %s の1件", content.Attachments, fakeAttachmentKey)
		}
	})

	t.Run("GetAttachmentChunk", func(t *testing.T) {
		chunk, err := fp.rep.GetAttachmentChunk(ctx, "kyou-777", fakeAttachmentKey, 4)
		if err != nil {
			t.Fatalf("GetAttachmentChunk failed: %v", err)
		}
		if got := string(chunk.Data); got != "-777" || chunk.SizeBytes != 8 {
			t.Errorf("chunk = %q (%d), want 4バイト目からの -777 (8)", got, chunk.SizeBytes)
		}
		if _, err := fp.rep.GetAttachmentChunk(ctx, "kyou-777", "unknown", 0); !errors.Is(err, ErrPluginAttachmentNotFound) {
			t.Errorf("一覧に無いキーの err = %v, want ErrPluginAttachmentNotFound", err)
		}
	})

	t.Run("GetConfigHTML", func(t *testing.T) {
		html, err := fp.rep.GetConfigHTML(ctx)
		if err != nil {
			t.Fatalf("GetConfigHTML failed: %v", err)
		}
		if !strings.Contains(html, "fake config") {
			t.Errorf("HTML = %q, want fake config を含む", html)
		}
	})

	t.Run("PostConfig", func(t *testing.T) {
		form := map[string]string{"source_dirs": "/tmp/logs"}
		if err := fp.rep.PostConfig(ctx, form); err != nil {
			t.Fatalf("PostConfig failed: %v", err)
		}
		b, err := os.ReadFile(fp.statePath + ".posted")
		if err != nil {
			t.Fatalf("フォームデータがプラグインに届いていない: %v", err)
		}
		var posted map[string]string
		if err := json.Unmarshal(b, &posted); err != nil {
			t.Fatalf("届いたフォームデータが不正: %v", err)
		}
		if posted["source_dirs"] != "/tmp/logs" {
			t.Errorf("届いたフォーム = %v, want source_dirs=/tmp/logs", posted)
		}
	})

	t.Run("IsAlive", func(t *testing.T) {
		if !fp.rep.IsAlive(ctx) {
			t.Error("IsAlive = false, want true（応答しているプラグインを停止していると判定している）")
		}
	})
}

// TestPluginRepository_FindKyousAppliesIDFilter は、プラグインが返した全件から
// gkill側がIDs指定で絞り込むことを確認する。
// IDs は FindQuery ごとプラグインへ渡す（ADR-0318）が、従わないプラグインもある
// （このテスト用プラグインも IDs を見ない）。ここが抜けると ID指定検索にプラグインの全件が混入する。
func TestPluginRepository_FindKyousAppliesIDFilter(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)

	query := &find.FindQuery{
		Words: []string{"alpha"},
		IDs:   []string{"word:alpha"},
	}
	got, err := fp.rep.FindKyous(context.Background(), query)
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
	kyous := got["fake_plugin_rep"]
	for _, k := range kyous {
		if k.ID != "word:alpha" {
			t.Errorf("IDsで指定していないKyou %q が混入している", k.ID)
		}
	}
	if len(kyous) != 1 {
		t.Errorf("件数 = %d, want 1", len(kyous))
	}
}

// TestPluginRepository_RestartsAfterCrash は、プラグインプロセスが異常終了しても
// 同じリクエストが自動再起動でリトライされ、呼び出し側にはエラーが見えないことを確認する。
func TestPluginRepository_RestartsAfterCrash(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorCrashOnce)

	kyou, err := fp.rep.GetKyou(context.Background(), "after-crash", nil)
	if err != nil {
		t.Fatalf("クラッシュ後の自動再起動に失敗した: %v", err)
	}
	if kyou == nil || kyou.ID != "after-crash" {
		t.Fatalf("再起動後のレスポンスが不正: %+v", kyou)
	}
	if n := countPluginStarts(t, fp.startLog); n != 2 {
		t.Errorf("起動回数 = %d, want 2（クラッシュ1回 + 再起動1回）", n)
	}
}

// TestPluginRepository_DeadlineAbortsRequest は、応答しないプラグインに対して
// Deadlineでリクエストが打ち切られることを確認する。
// ここが働かないと固まったプラグイン1つで画面全体の読み込みが終わらなくなる。
// あわせて、打ち切りはリトライ対象外（起動は1回きり）であることも見る。
//
// 「呼び出し元のキャンセル」ではなく「Deadline」であることが重要。
// 前者ではプラグインプロセスに手を出さない (TestPluginRepository_ClientCancelDoesNotKillPlugin)。
func TestPluginRepository_DeadlineAbortsRequest(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorHang)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := fp.rep.GetKyou(ctx, "never-answered", nil)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("応答しないプラグインなのにエラーにならなかった")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Deadlineでリクエストが打ち切られなかった")
	}

	if n := countPluginStarts(t, fp.startLog); n != 1 {
		t.Errorf("起動回数 = %d, want 1", n)
	}
}

// TestPluginRepository_ClientCancelDoesNotKillPlugin は、HTTPクライアントの切断
// （＝リクエストcontextのキャンセル）でプラグインプロセスまで終了させられないことを確認する。
//
// フロントは全リクエストにAbortControllerを付けていて、ダッシュボードは再取得のたびに
// 前のget_kyousをabortする（use-dashboard-page.ts）。その切断がプラグインまで伝わって
// プロセスをKillしていると、画面の絞り込みを変えるだけでユーザのプラグインが終了してしまう。
//
// 起動回数だけを見てもKillは検出できない（Killしても即座に再起動はしないため）。
// キャンセル後にもう一度呼び出し、同じプロセスで応答が返ることで生存を確認する。
func TestPluginRepository_ClientCancelDoesNotKillPlugin(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorGate)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := fp.rep.GetKyou(ctx, "canceled-call", nil)
		done <- err
	}()

	// リクエストがプラグインに届き、まだ応答していない状態を確実に作ってから切断する
	waitPluginReceived(t, fp.statePath, 1)
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("キャンセルしたのにエラーにならなかった")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("キャンセルしても呼び出しが返ってこなかった")
	}

	// 止めていた応答を解放する。誤ったコードではこの時点で既にプロセスが終了させられている。
	releasePlugin(t, fp.statePath)

	kyou, err := fp.rep.GetKyou(context.Background(), "after-cancel", nil)
	if err != nil {
		t.Fatalf("キャンセル後のGetKyouに失敗した: %v", err)
	}
	if kyou == nil || kyou.ID != "after-cancel" {
		t.Fatalf("キャンセル後のレスポンスが不正: %+v", kyou)
	}
	if n := countPluginStarts(t, fp.startLog); n != 1 {
		t.Errorf("起動回数 = %d, want 1（呼び出し元のキャンセルでプラグインプロセスが終了させられている）", n)
	}
}

// TestPluginRepository_StaleResponseIsDiscarded は、打ち切った呼び出しの応答が
// 後続の呼び出しに混入しないことを確認する。
//
// 呼び出し元のキャンセルでプロセスを終了させなくなったぶん、打ち切った要求の応答が
// 遅れて届くようになった。レスポンスIDの確認で読み捨てられなければ、
// 「別の記録の中身が返ってくる」という最悪の不具合になる。
func TestPluginRepository_StaleResponseIsDiscarded(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorGate)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := fp.rep.GetKyou(ctx, "stale-response", nil)
		done <- err
	}()

	waitPluginReceived(t, fp.statePath, 1)
	cancel()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("キャンセルしても呼び出しが返ってこなかった")
	}

	// ここで打ち切った要求の応答がプラグインから流れてくる
	releasePlugin(t, fp.statePath)

	kyou, err := fp.rep.GetKyou(context.Background(), "fresh-response", nil)
	if err != nil {
		t.Fatalf("後続のGetKyouに失敗した: %v", err)
	}
	if kyou == nil {
		t.Fatal("後続のGetKyouがnilを返した")
	}
	if kyou.ID != "fresh-response" {
		t.Errorf("KyouID = %q, want %q（打ち切った呼び出しの応答が混入している）", kyou.ID, "fresh-response")
	}
}

// TestPluginRepository_DeadlineReapsPlugin は、応答しないプラグインがDeadlineで
// 回収され、次の呼び出しで起動し直されることを確認する。
// 回収しないと詰まったプラグインが復帰できず、以降の呼び出しが全部Deadline待ちになる。
func TestPluginRepository_DeadlineReapsPlugin(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorGate)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	if _, err := fp.rep.GetKyou(ctx, "wedged", nil); err == nil {
		t.Fatal("応答しないプラグインなのにエラーにならなかった")
	}
	if n := countPluginStarts(t, fp.startLog); n != 1 {
		t.Fatalf("Deadline直後の起動回数 = %d, want 1", n)
	}

	// 回収済みなので、次の呼び出しは新しいプロセスで動く
	releasePlugin(t, fp.statePath)
	if _, err := fp.rep.GetKyou(context.Background(), "after-reap", nil); err != nil {
		t.Fatalf("回収後のGetKyouに失敗した: %v", err)
	}
	if n := countPluginStarts(t, fp.startLog); n != 2 {
		t.Errorf("起動回数 = %d, want 2（Deadlineで回収されていない）", n)
	}
}

// TestPluginRepository_SerializesConcurrentCalls は、stdioが1本しかないプラグインに
// 並行リクエストが来てもmutexで1件ずつ順に処理され、レスポンスが取り違わらないことを確認する。
// テスト用プラグインはリクエストのKyouIDをそのまま返すので、取り違えるとIDが一致しなくなる。
func TestPluginRepository_SerializesConcurrentCalls(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)

	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)

	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := fmt.Sprintf("concurrent-%02d", i)
			kyou, err := fp.rep.GetKyou(context.Background(), id, nil)
			if err != nil {
				errs <- fmt.Errorf("GetKyou(%s): %w", id, err)
				return
			}
			if kyou == nil {
				errs <- fmt.Errorf("GetKyou(%s) returned nil", id)
				return
			}
			if kyou.ID != id {
				errs <- fmt.Errorf("レスポンスが取り違わっている: got %q, want %q", kyou.ID, id)
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}
	if got := countPluginStarts(t, fp.startLog); got != 1 {
		t.Errorf("起動回数 = %d, want 1（並行呼び出しでプロセスが増えている）", got)
	}
}

// TestPluginRepository_QueueTimeoutDoesNotReapProcess は、実行スロットの
// 順番待ちで待ちきれなかった呼び出しがプラグインプロセスを終了させないことを確認する。
//
// かつては期限をスロット取得より前に設定していたため、順番を待っているだけで
// 期限を使い切り、正常に応答しているプラグインを期限切れとして回収していた。
// 一覧の行数ぶんの本文取得が同時に来ると、この回収と再起動が延々と繰り返され、
// 待ち行列がまったく消化されなくなる。
func TestPluginRepository_QueueTimeoutDoesNotReapProcess(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorGate)

	// 1本目にスロットを使わせたまま応答を止める
	firstDone := make(chan error, 1)
	go func() {
		_, err := fp.rep.GetKyou(context.Background(), "first", nil)
		firstDone <- err
	}()
	waitPluginReceived(t, fp.statePath, 1)

	// 2本目は行列で待ちきれずビジーになる。
	// 期限を短くすると順番待ちの上限もそこまでに縮まる。
	busyCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := fp.rep.GetKyou(busyCtx, "second", nil)
	if err == nil {
		t.Fatal("行列で待たされた呼び出しが成功してしまった")
	}
	if !errors.Is(err, ErrPluginBusy) {
		t.Fatalf("err = %v, want ErrPluginBusy", err)
	}

	// 混んでいただけなのでプロセスは回収されていない
	if got := countPluginStarts(t, fp.startLog); got != 1 {
		t.Fatalf("起動回数 = %d, want 1（順番待ちの打ち切りでプロセスを終了させている）", got)
	}

	// 1本目を解放すれば普通に完了する
	releasePlugin(t, fp.statePath)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("1本目の呼び出しが失敗した: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("1本目の呼び出しが返ってこない")
	}
	if got := countPluginStarts(t, fp.startLog); got != 1 {
		t.Fatalf("起動回数 = %d, want 1", got)
	}
}

// TestAcquireCallSlot_DeadlineWhileQueuedIsBusy は、スロット待ちが呼び出し元の期限で
// 終わったときも ErrPluginBusy になり、キャンセルで終わったときは context.Canceled のままであることを確認する。
//
// callCommand は待ちの上限を呼び出し元の残り時間にそろえるので、上限タイマーと ctx の期限は
// ほぼ同時に切れる。両方が届いた select はどちらを選ぶか決まらず、負荷が高いときだけ
// ErrPluginBusy ではない通常の期限切れが返っていた（TestPluginRepository_QueueTimeoutDoesNotReapProcess が
// フルスイートの中でだけ失敗した）。ここでは期限を先に切らせて、期限の側の結果を毎回確かめる。
func TestAcquireCallSlot_DeadlineWhileQueuedIsBusy(t *testing.T) {
	p := &pluginRepositoryImpl{}
	p.manifest.Name = "fake_plugin"
	holdRelease, err := p.acquireCallSlot(context.Background(), time.Second)
	if err != nil {
		t.Fatalf("1本目のスロット取得に失敗した: %v", err)
	}
	defer holdRelease()

	t.Run("期限切れはビジー", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
		defer cancel()
		<-ctx.Done()
		_, err := p.acquireCallSlot(ctx, time.Hour)
		if !errors.Is(err, ErrPluginBusy) {
			t.Fatalf("err = %v, want ErrPluginBusy", err)
		}
	})

	t.Run("キャンセルはそのまま", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := p.acquireCallSlot(ctx, time.Hour)
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrPluginBusy) {
			t.Fatalf("err = %v, want context.Canceled（ビジーにしない）", err)
		}
	})
}

// TestPluginRepository_FindKyousFailureIsWarningNotError は、プラグイン検索が
// 失敗しても検索全体をエラーにせず、警告コレクタへプラグイン名だけを残すことを確認する。
//
// プラグインが1本失敗しているだけで検索がエラーになると、
// クライアントは他repの結果まですべて捨ててしまう。かといって何も知らせず0件にすると
// 「知らせないまま欠ける」ことになるので、errはnil・結果は空・警告に名前を残す、の3つを満たす作りにしている。
func TestPluginRepository_FindKyousFailureIsWarningNotError(t *testing.T) {
	// 実行できない実行ファイルを指すマニフェスト。起動に失敗して検索が失敗する
	manifest := gkill_plugin.PluginManifest{
		ProtocolVersion: "1",
		Name:            "broken_plugin",
		Version:         "1.0.0",
		DataType:        "broken_plugin_kyou",
		RepName:         "broken_plugin_rep",
		Executable:      "no_such_plugin_executable",
	}
	rep := NewPluginRepository("testuser", t.TempDir(), manifest, nil)
	t.Cleanup(func() { _ = rep.Close(context.Background()) })

	ctx := WithFindWarnings(context.Background())
	got, err := rep.FindKyous(ctx, &find.FindQuery{})
	if err != nil {
		t.Fatalf("プラグイン障害はエラーにせず警告にするはず: err = %v", err)
	}

	kyouCount := 0
	for _, kyous := range got {
		kyouCount += len(kyous)
	}
	if kyouCount != 0 {
		t.Errorf("失敗時の結果は空のはず: got %d件", kyouCount)
	}

	warnings := PluginFindWarnings(ctx)
	if len(warnings) != 1 || warnings[0] != "broken_plugin" {
		t.Errorf("警告にプラグイン名が残るはず: got %v", warnings)
	}
}

// TestPluginRepository_FindKyousSuccessLeavesNoWarning は対照。
// 正常に応答したプラグインで警告が立つと、毎回「取得できませんでした」が出てしまう。
func TestPluginRepository_FindKyousSuccessLeavesNoWarning(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)

	ctx := WithFindWarnings(context.Background())
	if _, err := fp.rep.FindKyous(ctx, &find.FindQuery{}); err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}

	if warnings := PluginFindWarnings(ctx); len(warnings) != 0 {
		t.Errorf("正常時に警告が立ってはいけない: got %v", warnings)
	}
}

// countRepNamesCalls は behaviorMultiRep のテスト用プラグインが get_rep_name を何回受けたかを返す。
func countRepNamesCalls(t *testing.T, statePath string) int {
	t.Helper()
	b, err := os.ReadFile(statePath + ".rep_names_calls")
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatalf("read rep_names calls: %v", err)
	}
	return strings.Count(string(b), "\n")
}

// TestPluginRepository_GetRepNames_FallsBackToManifestWhenNotDeclared は、
// rep_names を返さない（null）従来のプラグインでは manifest の rep_name 1つになることを確認する。
// ここが崩れると既存プラグインが rep 一覧から消える。
func TestPluginRepository_GetRepNames_FallsBackToManifestWhenNotDeclared(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorNormal)
	names, err := fp.rep.GetRepNames(context.Background())
	if err != nil {
		t.Fatalf("GetRepNames failed: %v", err)
	}
	if !slices.Equal(names, []string{"fake_plugin_rep"}) {
		t.Errorf("GetRepNames = %v, want [fake_plugin_rep]（rep_names が null なら manifest の1つ）", names)
	}
}

// TestPluginRepository_GetRepNames_DeclaredNamesAreCached は、申告された名前が
// 空と重複を除いて返り、TTL 内の2回目は stdio へ行かないことを確認する。
// 名前の列挙は検索のたびに来るので、毎回プラグインへ問い合わせると、その待ち時間が全検索に加わる。
func TestPluginRepository_GetRepNames_DeclaredNamesAreCached(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorMultiRep)
	ctx := context.Background()

	names, err := fp.rep.GetRepNames(ctx)
	if err != nil {
		t.Fatalf("GetRepNames failed: %v", err)
	}
	if !slices.Equal(names, []string{"repo-beta", "repo-alpha"}) {
		t.Errorf("GetRepNames = %v, want [repo-beta repo-alpha]（空と重複は除く）", names)
	}

	names2, err := fp.rep.GetRepNames(ctx)
	if err != nil {
		t.Fatalf("GetRepNames(2回目) failed: %v", err)
	}
	if !slices.Equal(names2, names) {
		t.Errorf("2回目の GetRepNames = %v, want %v", names2, names)
	}
	if calls := countRepNamesCalls(t, fp.statePath); calls != 1 {
		t.Errorf("get_rep_name の呼び出し回数 = %d, want 1（TTL 内はキャッシュから答える）", calls)
	}

	// 返したスライスを呼び出し側が書き換えてもキャッシュは変わらない
	names2[0] = "broken"
	names3, _ := fp.rep.GetRepNames(ctx)
	if names3[0] != "repo-beta" {
		t.Errorf("キャッシュが呼び出し側の書き換えで変わった: %v", names3)
	}

	// UpdateCache で捨てると取り直す
	if err := fp.rep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	if _, err := fp.rep.GetRepNames(ctx); err != nil {
		t.Fatalf("GetRepNames(UpdateCache 後) failed: %v", err)
	}
	if calls := countRepNamesCalls(t, fp.statePath); calls != 2 {
		t.Errorf("UpdateCache 後の get_rep_name 呼び出し回数 = %d, want 2", calls)
	}
}

// TestPluginRepository_GetRepNames_FailureFallsBackWithoutError は、get_rep_name が失敗しても
// エラーにせず、前回の値（無ければ manifest 名）を返すことを確認する。
// 名前の列挙で失敗を返すと、そのプラグイン1本のために検索全体が失敗する。
func TestPluginRepository_GetRepNames_FailureFallsBackWithoutError(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorMultiRep)
	ctx := context.Background()

	// 初回から失敗: manifest 名にフォールバック
	if err := os.WriteFile(fp.statePath+".rep_names_fail", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	names, err := fp.rep.GetRepNames(ctx)
	if err != nil {
		t.Fatalf("失敗時にエラーを返してはいけない: %v", err)
	}
	if !slices.Equal(names, []string{"fake_plugin_rep"}) {
		t.Errorf("初回失敗時 = %v, want [fake_plugin_rep]", names)
	}
	// 失敗もキャッシュされ、TTL 内は取りに行かない（応答しないプラグインで全検索が止まらないため）
	_, _ = fp.rep.GetRepNames(ctx)
	if calls := countRepNamesCalls(t, fp.statePath); calls != 1 {
		t.Errorf("失敗直後の再呼び出しで stdio へ行った: calls = %d, want 1", calls)
	}

	// 成功 → 失敗: 前回の申告値を返す
	_ = os.Remove(fp.statePath + ".rep_names_fail")
	_ = fp.rep.UpdateCache(ctx)
	names, _ = fp.rep.GetRepNames(ctx)
	if !slices.Equal(names, []string{"repo-beta", "repo-alpha"}) {
		t.Fatalf("成功時 = %v, want [repo-beta repo-alpha]", names)
	}
	if err := os.WriteFile(fp.statePath+".rep_names_fail", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = fp.rep.UpdateCache(ctx)
	names, err = fp.rep.GetRepNames(ctx)
	if err != nil {
		t.Fatalf("失敗時にエラーを返してはいけない: %v", err)
	}
	if !slices.Equal(names, []string{"repo-beta", "repo-alpha"}) {
		t.Errorf("2回目の失敗時 = %v, want 前回の申告値 [repo-beta repo-alpha]", names)
	}
}

// TestPluginRepository_FindKyousKeepsDeclaredRepNames は、申告済みの rep 名を持つ Kyou が
// manifest 名で上書きされずに返ることを確認する（rep 絞り込みは Kyou.RepName で行われる）。
func TestPluginRepository_FindKyousKeepsDeclaredRepNames(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorMultiRep)
	ctx := context.Background()
	if _, err := fp.rep.GetRepNames(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := fp.rep.FindKyous(ctx, &find.FindQuery{})
	if err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
	kyous := got["fake_plugin_rep"]
	repNames := map[string]string{}
	for _, k := range kyous {
		repNames[k.ID] = k.RepName
	}
	if repNames["commit-1"] != "repo-beta" || repNames["commit-2"] != "repo-alpha" {
		t.Errorf("Kyou.RepName が申告名のまま残っていない: %v", repNames)
	}
}

// TestPluginExecutablePath_AppendsExeOnWindows は実行ファイルの解決規則を確かめる。
// 常駐起動（ensureStarted）と単独起動（generate_plugin_cache）がここを共有するので、
// 片方だけ .exe の付け忘れで Windows だけ起動できない、が起きない。
// OS 名は引数で渡し、Windows の規則も Linux の規則も、どの開発機・CI でも両方検査する
// （実装と同じ runtime.GOOS 分岐をテストにコピーすると、走っている OS の規則しか見ない、実装をなぞるだけのテストになる）。
func TestPluginExecutablePath_AppendsExeOnWindows(t *testing.T) {
	dir := filepath.Join("plugins", "testuser", "gkill_plugin_x")
	if got, want := pluginExecutablePathFor("windows", dir, "gkill_plugin_x"), filepath.Join(dir, "gkill_plugin_x.exe"); got != want {
		t.Errorf("windows: pluginExecutablePathFor = %q, want %q", got, want)
	}
	for _, goos := range []string{"linux", "android", "darwin"} {
		if got, want := pluginExecutablePathFor(goos, dir, "gkill_plugin_x"), filepath.Join(dir, "gkill_plugin_x"); got != want {
			t.Errorf("%s: pluginExecutablePathFor = %q, want %q", goos, got, want)
		}
	}
	// 公開関数は走っている OS の規則を使う
	if got, want := PluginExecutablePath(dir, "gkill_plugin_x"), pluginExecutablePathFor(runtime.GOOS, dir, "gkill_plugin_x"); got != want {
		t.Errorf("PluginExecutablePath = %q, want %q", got, want)
	}
}

// TestNewPluginRepository_GetPluginDir は発見時に渡したプラグインのフォルダがそのまま返ることを確かめる。
// generate_plugin_cache はこれを --gkill-plugin-dir に渡す。
func TestNewPluginRepository_GetPluginDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gkill_plugin_x")
	rep := NewPluginRepository("testuser", dir, gkill_plugin.PluginManifest{Name: "gkill_plugin_x", Executable: "gkill_plugin_x"}, nil)
	if got := rep.GetPluginDir(); got != dir {
		t.Errorf("GetPluginDir = %q, want %q", got, dir)
	}
}

// pluginRepositoryImplOf はテストのテスト用プラグインから内部の実装を取り出す。
func pluginRepositoryImplOf(t *testing.T, rep PluginRepository) *pluginRepositoryImpl {
	t.Helper()
	impl, ok := rep.(*pluginRepositoryImpl)
	if !ok {
		t.Fatalf("PluginRepository の実装が想定と違う: %T", rep)
	}
	return impl
}

// echoedIDs は behaviorEchoFindQuery のテスト用プラグインが返した Kyou の ID の集合を返す。
func echoedIDs(kyous []gkill_plugin.PluginKyou) map[string]bool {
	ids := map[string]bool{}
	for _, kyou := range kyous {
		ids[kyou.ID] = true
	}
	return ids
}

// FindQuery の全体（IDs・Reps・IncludeEndTimeIs）と WordsSkipIDMatch がプラグインに届く。
// UpdateCache はプラグインに意味が無いので除き、呼び出し元の FindQuery は書き換えない（ADR-0318）。
func TestPluginRepository_FindQueryReachesPlugin(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorEchoFindQuery)
	impl := pluginRepositoryImplOf(t, fp.rep)

	query := &find.FindQuery{
		IDs:              []string{"id-1", "id-2"},
		Reps:             []string{},
		IncludeEndTimeIs: true,
		UpdateCache:      true,
		WordsSkipIDMatch: true,
	}
	kyous, err := impl.findPluginKyous(context.Background(), findQueryToPluginQuery(query))
	if err != nil {
		t.Fatalf("findPluginKyous: %v", err)
	}
	got := echoedIDs(kyous)
	for _, want := range []string{"include_end_timeis=true", "ids=[id-1,id-2]", "reps=[]", "update_cache=false", "words_skip_id_match=true"} {
		if !got[want] {
			t.Errorf("プラグインに届いた問い合わせ = %v, want %q を含む", got, want)
		}
	}
	if !query.UpdateCache {
		t.Errorf("呼び出し元の FindQuery.UpdateCache が書き換えられた")
	}

	// 意味検索は検索の最後に gkill が掛けるので、プラグインには渡さない。
	semanticText := "検索文"
	query.SemanticText = &semanticText
	query.SemanticMinScore, query.SemanticTopK, query.SemanticMaxPerText = new(0.5), new(1), new(1)
	query.SortType = find.KyouSortSemanticScore
	if got := findQueryToPluginQuery(query).FindQuery; got.SemanticText != nil || got.SemanticMinScore != nil ||
		got.SemanticTopK != nil || got.SemanticMaxPerText != nil || got.SortType != "" {
		t.Errorf("プラグインに意味検索か並び順の条件が渡る: %+v", got)
	}
	if query.SemanticText == nil {
		t.Errorf("呼び出し元の FindQuery.SemanticText が書き換えられた")
	}

	// 条件の組み合わせも gkill が行うので、プラグインには渡さない。
	query.And, query.Or = []find.FindQuery{{}}, []find.FindQuery{{}}
	if got := findQueryToPluginQuery(query).FindQuery; got.HasCombination() || !query.HasCombination() {
		t.Errorf("プラグインに組み合わせた条件が渡るか、呼び出し元が書き換えられた")
	}

	// IDs・Reps が nil（指定なし）なら nil のまま届く（[] と取り違えない）。
	kyous, err = impl.findPluginKyous(context.Background(), findQueryToPluginQuery(&find.FindQuery{}))
	if err != nil {
		t.Fatalf("findPluginKyous: %v", err)
	}
	got = echoedIDs(kyous)
	for _, want := range []string{"include_end_timeis=false", "ids=nil", "reps=nil", "words_skip_id_match=false"} {
		if !got[want] {
			t.Errorf("プラグインに届いた問い合わせ = %v, want %q を含む", got, want)
		}
	}
}

// 型別索引を作る問い合わせは、IncludeEndTimeIs だけを立てた絞り込みなしの FindQuery を送る。
// IDs や Reps を入れると、それに従うプラグインが部分集合しか返さず索引が欠ける。
func TestPluginRepository_IndexFetchAllSendsUnfilteredFindQuery(t *testing.T) {
	fp := newFakePluginRepository(t, behaviorEchoFindQuery)
	impl := pluginRepositoryImplOf(t, fp.rep)

	kyous, err := impl.indexFetchAll(context.Background())
	if err != nil {
		t.Fatalf("indexFetchAll: %v", err)
	}
	got := echoedIDs(kyous)
	for _, want := range []string{"include_end_timeis=true", "ids=nil", "reps=nil"} {
		if !got[want] {
			t.Errorf("索引の問い合わせ = %v, want %q を含む", got, want)
		}
	}
}

// プラグインが頼まれていない終了の Kyou（timeis_end）を返しても、
// IncludeEndTimeIs が false なら gkill 側で除外する。true なら返し、期間は終了時刻で判定する
// （native の TimeIs と同じ。プラグイン本体の経路）。
func TestPluginRepository_FindKyousFiltersTimeIsEndByIncludeEndTimeIs(t *testing.T) {
	fp := newFakePluginRepositoryWithProvides(t, behaviorTypedMixed, mixedProvides)
	ctx := context.Background()
	closedEnd := fakeMixedBaseTime.Add(time.Hour)

	countDataTypes := func(query *find.FindQuery) map[string]int {
		t.Helper()
		got, err := fp.rep.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("FindKyous: %v", err)
		}
		counts := map[string]int{}
		for _, kyou := range got["fake_plugin_rep"] {
			if kyou.ID == "mixed-timeis-closed" {
				counts[kyou.DataType]++
			}
		}
		return counts
	}

	if counts := countDataTypes(&find.FindQuery{}); counts["timeis_start"] != 1 || counts["timeis_end"] != 0 {
		t.Errorf("IncludeEndTimeIs=false: %v, want timeis_start だけ", counts)
	}
	if counts := countDataTypes(&find.FindQuery{IncludeEndTimeIs: true}); counts["timeis_start"] != 1 || counts["timeis_end"] != 1 {
		t.Errorf("IncludeEndTimeIs=true: %v, want timeis_start と timeis_end", counts)
	}
	// 期間が終了時刻だけに掛かるなら、終了の Kyou だけが返る。
	start, end := closedEnd.Add(-time.Minute), closedEnd.Add(time.Minute)
	if counts := countDataTypes(&find.FindQuery{IncludeEndTimeIs: true, CalendarStartTime: &start, CalendarEndTime: &end}); counts["timeis_start"] != 0 || counts["timeis_end"] != 1 {
		t.Errorf("期間が終了時刻だけ: %v, want timeis_end だけ", counts)
	}
}
