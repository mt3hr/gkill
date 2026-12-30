package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md
//
// gkill_server generate_semantic_cache <all|user_id...> [--rules_file <path>] [--max_minutes N] [--kinds ...]
//
// 意味検索用のデータ（記録の文・ファイルの中身・プラグインの本文・画像のベクトル）を作る。
//   - 起動中のサーバの HTTP クライアント。まだ作っていない文を受け取り、このプロセスで計算して返す。
//     キャッシュに書くのはサーバだけ（書き込むプロセスが2つになると、ファイルを破損させない仕組みが要る）
//   - 計算は重いので、サーバの中ではしない。途中で止めても、次は続きから作る
//   - 画像も文も、CPU と GPU を測って速いほうで計算する（generate_semantic_files.go / generate_semantic_text.go）
//   - 動いていることをサーバへ報告し、画面から止められたら終わる（generate_semantic_report.go）
//
// documents/adr/0118-semantic-search-runs-in-process.md

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
	"github.com/spf13/cobra"
)

// semanticCacheAllUsers は「使えるアカウントの全部」を表す語。
const semanticCacheAllUsers = "all"

var (
	semanticCacheRulesFileArgs []string
	semanticCacheMaxMinutes    int
	semanticCacheKinds         []string
	semanticCacheRetryFailed   bool
	semanticCacheImageDevice   string
	semanticCacheTextDevice    string
	semanticCacheRemeasure     bool
	// semanticCacheScreenRunID は、サーバが画面から起動したときの実行 ID（利用者は指定しない）
	semanticCacheScreenRunID string
)

// --image_device と --text_device の値。auto は、この PC で一番速い装置（ADR-0130・0136）。
const (
	semanticDeviceAuto = "auto"
	semanticDeviceCPU  = "cpu"
)

// semanticCacheScreenRunFlag は、サーバが画面から起動したことを表すフラグ。
const semanticCacheScreenRunFlag = "screen_run_id"

// semanticCacheKindText は、--kinds で記録の文を表す語。残りは semantic_search.FileKind の値。
const semanticCacheKindText = "text"

var semanticCacheKindNames = []string{semanticCacheKindText, string(semantic_search.FileKindDocument), string(semantic_search.FileKindPlugin), string(semantic_search.FileKindImage), string(semantic_search.FileKindAudio)}

// GenerateSemanticCacheCmd は `gkill_server generate_semantic_cache`。
var GenerateSemanticCacheCmd = &cobra.Command{
	Use:   "generate_semantic_cache",
	Short: `generate_semantic_cache <all|user_id...> [--rules_file <path>] [--max_minutes <n>] [--kinds <text,document,plugin,image,audio>] [--retry_failed] [--image_device <auto|cpu>] [--text_device <auto|cpu>] [--remeasure]`,
	Long: `generate_semantic_cache <all|user_id...> [--rules_file <path>] [--max_minutes <n>] [--kinds <text,document,plugin,image,audio>] [--retry_failed] [--image_device <auto|cpu>] [--text_device <auto|cpu>] [--remeasure]

意味検索用のデータ（記録の文・ファイルの中身・プラグインの本文・画像）を作る。起動中の gkill に接続し、まだ作っていないものだけを計算する。
途中で止めても、次に動かしたときに続きから作る。画面の「意味検索の状態」からも止められる。
同じ利用者の分をほかで作っている間は、その利用者を飛ばす（失敗にはしない）。--kinds・--rules_file・--retry_failed を付けたときは、飛ばさずに並べて作る。

作る順は、記録の文 → 最近30日の文書 → 最近30日のプラグインの本文 → 最近30日の画像 → それより前の文書 → それより前のプラグインの本文 → それより前の画像 → 録音（1つの種類が多ければ、15分ごとに次の種類へ移る）。
画像と録音は、画像用のモデル（gkill_server install_tools semantic_image）が入っているときだけ作る。
--kinds で作る種類を選べる（text = 記録の文、document = PDF・Office・ZIP などの中身、plugin = プラグインの本文（AI との会話など）、image = 画像と動画、audio = 録音）。
--retry_failed は、前に開けなかったファイルをもう一度調べる。
GPU があって CPU より速ければ GPU で計算する。GPU が動かなければ CPU で続ける。文は、CPU で30秒計算しても終わらないときだけ GPU を使う。
--image_device cpu なら画像と録音を、--text_device cpu なら文を、いつも CPU で計算する。

一番速い計算のしかた（GPU と CPU のどちらを使うか、CPU をいくつ使うか）は、初めてのときに数分かけて測って保存し、次からは保存したものを使う。
GPU・CPU の数・プログラムかモデルのバージョンが変わったときは、自動で測り直す。
--remeasure は、保存したものを消して測り直す（GPU のドライバーを新しくしたときなど）。

--rules_file には add_tag と同じ形のルール（{"query": {<FindKyouQuery JSON>}} かその配列。tag は書いても使わない）を渡すと、
その検索条件に一致する記録についてだけ作る。省略すると全部の記録が対象になる。

サーバが意味検索を使わない設定（サーバ設定か --disable_semantic）なら、何も作らずに終わる（失敗にはしない）。`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err := runGenerateSemanticCache(ctx, os.Stdout, args)
		if err != nil {
			fmt.Fprintf(os.Stderr, cli_lang.Text("generate_semantic_cache に失敗しました: %v\n", "generate_semantic_cache failed: %v\n"), err)
		}
		return err
	},
}

func init() {
	GenerateSemanticCacheCmd.Flags().StringArrayVar(&semanticCacheRulesFileArgs, "rules_file", nil, "path to a JSON file holding search conditions (same form as add_tag); only matching records are prepared (repeatable)")
	GenerateSemanticCacheCmd.Flags().StringSliceVar(&semanticCacheKinds, "kinds", nil, "what to prepare: text, document, plugin, image, audio (comma separated; default: all)")
	GenerateSemanticCacheCmd.Flags().BoolVar(&semanticCacheRetryFailed, "retry_failed", false, "look again into files that could not be read before")
	GenerateSemanticCacheCmd.Flags().StringVar(&semanticCacheImageDevice, "image_device", semanticDeviceAuto, "what computes images and recordings: auto (the fastest GPU or the CPU) or cpu")
	GenerateSemanticCacheCmd.Flags().StringVar(&semanticCacheTextDevice, "text_device", semanticDeviceAuto, "what computes texts: auto (the fastest GPU or the CPU) or cpu")
	GenerateSemanticCacheCmd.Flags().BoolVar(&semanticCacheRemeasure, "remeasure", false, "discard the saved fastest way to compute and measure this computer again")
	GenerateSemanticCacheCmd.Flags().IntVar(&semanticCacheMaxMinutes, "max_minutes", 0, "stop after this many minutes; the next run continues from there (0 = no limit)")
	GenerateSemanticCacheCmd.Flags().StringVar(&semanticCacheScreenRunID, semanticCacheScreenRunFlag, "", "set by gkill_server when it is started from the screen")
	if err := GenerateSemanticCacheCmd.Flags().MarkHidden(semanticCacheScreenRunFlag); err != nil {
		panic(err)
	}
}

func runGenerateSemanticCache(ctx context.Context, out io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New(cli_lang.Text("user_id を1つ以上（全員なら all）指定してください", "specify one or more user_id, or all"))
	}
	if semanticCacheMaxMinutes < 0 {
		return errors.New(cli_lang.Text("--max_minutes は 0 以上を指定してください", "--max_minutes must be 0 or more"))
	}
	for _, kind := range semanticCacheKinds {
		if !slices.Contains(semanticCacheKindNames, kind) {
			return fmt.Errorf(cli_lang.Text("--kinds に使えるのは %s です: %q", "--kinds accepts %s: %q"), strings.Join(semanticCacheKindNames, ", "), kind)
		}
	}
	for _, option := range []struct{ name, value string }{{"--image_device", semanticCacheImageDevice}, {"--text_device", semanticCacheTextDevice}} {
		if option.value != semanticDeviceAuto && option.value != semanticDeviceCPU {
			return fmt.Errorf(cli_lang.Text("%s に使えるのは %s か %s です: %q", "%s accepts %s or %s: %q"), option.name, semanticDeviceAuto, semanticDeviceCPU, option.value)
		}
	}
	deadline := time.Time{}
	if semanticCacheMaxMinutes > 0 {
		deadline = time.Now().Add(time.Duration(semanticCacheMaxMinutes) * time.Minute)
	}
	// ルールの書き間違いと、モデルが無いことは、サーバにつなぐ前に分かるようにする
	rules, err := loadQueryRules(nil, semanticCacheRulesFileArgs, buildQueryRule)
	if err != nil {
		return err
	}
	if len(semanticCacheRulesFileArgs) != 0 && len(rules) == 0 {
		return errors.New(cli_lang.Text("ルールが0件です", "no rules"))
	}
	endpoint, err := ResolveLocalServerEndpoint(ctx)
	if err != nil {
		return fmt.Errorf("error at resolve local server endpoint: %w", err)
	}
	if gkill_options.DisableSemantic || endpoint.IsSemanticDisabled {
		// 毎日のタスクから呼ばれるので、失敗にはしない。重いモデルも読み込まない
		printSemanticDisabled(out)
		return nil
	}
	installed, ok := external_tools.LookupSemanticModel()
	if !ok {
		return fmt.Errorf(cli_lang.Text("意味検索のモデルが入っていません（%s）。gkill_server install_tools semantic で入れられます", "the meaning search model is not installed (%s). To install it, run: gkill_server install_tools semantic"),
			filepath.Join(external_tools.ToolsDir(), external_tools.PackageSemantic))
	}
	model, err := semantic.Load(installed.Dir)
	if err != nil {
		return fmt.Errorf("error at load semantic model: %w", err)
	}
	defer func() {
		if err := model.Close(); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close semantic model", "error", fmt.Sprintf("%q", err))
		}
	}()

	imageModel, _ := external_tools.LookupSemanticImageModel()
	if semanticCacheRemeasure {
		if err := external_tools.ForgetFastestWay(installed, imageModel); err != nil {
			return fmt.Errorf("error at remove measured result: %w", err)
		}
	}
	images := newImageEmbedder(out, imageModel, semanticCacheImageDevice == semanticDeviceCPU)
	defer func() {
		if err := images.Close(); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close semantic image model", "error", fmt.Sprintf("%q", err))
		}
	}()
	gkillVersion := ""
	if version, err := api.GetVersion(); err == nil {
		gkillVersion = version.Version
	}
	engineProgram := ""
	if semanticCacheTextDevice == semanticDeviceAuto {
		engineProgram, _ = external_tools.LookupLlamaServer()
	}
	texts := newTextEmbedder(ctx, out, installed, model, engineProgram, gkillVersion)
	closeTexts := func() {
		if err := texts.Close(); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close semantic text engine", "error", fmt.Sprintf("%q", err))
		}
	}
	defer closeTexts()
	// 2つのモデルを同時に GPU に載せるのは、文も画像もある文書のときだけにする。測るときも、片方だけにする
	images.beforeChoose = closeTexts
	texts.releaseOther = func() {
		if err := images.Close(); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close semantic image model", "error", fmt.Sprintf("%q", err))
		}
	}

	configDBRootDir := os.ExpandEnv(gkill_options.ConfigDir)
	userIDs, err := semanticCacheUserIDs(ctx, configDBRootDir, args)
	if err != nil {
		return err
	}

	thisRun := newSemanticRun()
	var errs []error
	for _, userID := range userIDs {
		sessionID, refreshSession, cleanupSession, err := issueLocalSession(ctx, configDBRootDir, endpoint.Device, userID)
		if err != nil {
			errs = append(errs, fmt.Errorf("error at issue local session user id = %s: %w", userID, err))
			continue
		}
		generator := &semanticCacheGenerator{
			client:         &addTagAPIClient{Endpoint: endpoint, SessionID: sessionID},
			refreshSession: refreshSession,
			modelVersion:   installed.Version,
			texts:          texts,
			deadline:       deadline,
			out:            out,
			userID:         userID,
			kinds:          semanticCacheKinds,
			files: &semanticFileGenerator{
				imageModelVersion: imageModel.Version, embedImage: images.embed, newExtractor: newFileExtractor,
				retryFailed: semanticCacheRetryFailed, stageTime: semanticFileStageTime, done: map[string]struct{}{},
				prepareWorkers: images.prepareWorkers, releaseTexts: closeTexts,
			},
		}
		err = generator.runReported(ctx, rules, thisRun)
		cleanupSession()
		if err != nil {
			errs = append(errs, fmt.Errorf("user id = %s: %w", userID, err))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(errs...)
}

// semanticCacheUserIDs は、引数から、作る対象の user_id を決める。
// 画面から始めたときの引数は、いつも利用者 ID として読む（all という ID の利用者が始めても、全員の分は作らない）。
func semanticCacheUserIDs(ctx context.Context, configDBRootDir string, args []string) ([]string, error) {
	if semanticCacheScreenRunID != "" || !slices.Contains(args, semanticCacheAllUsers) {
		return args, nil
	}
	return enabledUserIDs(ctx, configDBRootDir)
}

// enabledUserIDs は使えるアカウントの user_id を返す。
func enabledUserIDs(ctx context.Context, configDBRootDir string) ([]string, error) {
	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(configDBRootDir, "account.db"))
	if err != nil {
		return nil, fmt.Errorf("error at create account dao: %w", err)
	}
	accounts, err := accountDAO.GetAllAccounts(ctx)
	if err := errors.Join(err, accountDAO.Close(ctx)); err != nil {
		return nil, fmt.Errorf("error at get all accounts: %w", err)
	}
	userIDs := []string{}
	for _, a := range accounts {
		if a.IsEnable {
			userIDs = append(userIDs, a.UserID)
		}
	}
	slices.Sort(userIDs)
	return userIDs, nil
}

const (
	// semanticVectorsPerPost と semanticPostInterval のどちらかに達したら、計算した分をサーバへ送る。
	// 途中で止めたときに失うのは、最後に送ってから計算した分だけになる
	semanticVectorsPerPost = 64
	semanticPostInterval   = 30 * time.Second
	// semanticProgressInterval は進み具合を出す間隔
	semanticProgressInterval = 30 * time.Second
)

// errSemanticTimeLimit は --max_minutes に達したことを表す（失敗ではない）。
var errSemanticTimeLimit = errors.New("time limit reached")

// errSemanticDisabled は、サーバが意味検索を使わない設定だったことを表す（失敗ではない）。
var errSemanticDisabled = errors.New("semantic search is disabled on the server")

func printSemanticDisabled(out io.Writer) {
	fmt.Fprintln(out, cli_lang.Text("意味検索を使わない設定なので、データは作りません", "meaning search is turned off, so no data is prepared"))
}

// semanticResponseError は応答のエラーを error にする。意味検索を使わない設定なら errSemanticDisabled。
func semanticResponseError(path string, responseErrors message.GkillErrors) error {
	if slices.ContainsFunc(responseErrors, func(e *message.GkillError) bool { return e.ErrorCode == message.SemanticSearchDisabledError }) {
		return errSemanticDisabled
	}
	return addTagResponseError(path, responseErrors)
}

// semanticCacheGenerator は1利用者ぶんのデータを作る。
type semanticCacheGenerator struct {
	client         *addTagAPIClient
	refreshSession func() error
	// refreshMu は、計算と報告の両方から期限を延ばすときに、refreshSession を同時に呼ばないため
	refreshMu    sync.Mutex
	modelVersion string
	texts        *textEmbedder
	deadline     time.Time // ゼロなら無制限
	out          io.Writer
	userID       string
	// kinds は作る種類（semanticCacheKindNames）。空なら全部
	kinds []string
	// files が nil なら、ファイルは作らない
	files *semanticFileGenerator

	startedAt     time.Time
	lastProgress  time.Time
	computedCount int
	// rejectedCount は、今の検索条件で、モデルが計算できなかった文の数
	rejectedCount int
	// switchWait は、種類を切り替えるたびに新しい記録と最近のファイルを調べる時間の、今回の分。lastSwitchWait は前回の分
	switchWait     time.Duration
	lastSwitchWait time.Duration
}

// run はルールごとに（ルールが無ければ全部の記録について）、未作成の文が無くなるまで作る。
func (g *semanticCacheGenerator) run(ctx context.Context, rules []addTagRule) error {
	g.startedAt = time.Now()
	g.lastProgress = g.startedAt
	queries := []*find.FindQuery{}
	if len(rules) == 0 {
		queries = append(queries, nil)
	}
	var allRepNames []string
	if slices.ContainsFunc(rules, func(rule addTagRule) bool { return rule.RepTypesInSidebar != nil }) {
		var err error
		if allRepNames, err = g.client.GetAllRepNames(ctx); err != nil {
			return fmt.Errorf("error at get all rep names: %w", err)
		}
	}
	for i := range rules {
		query := rules[i].effectiveQuery(allRepNames)
		if query.Reps != nil && len(query.Reps) == 0 {
			fmt.Fprintf(g.out, "%s: %s no rep matched: rep_types_in_sidebar = %s\n", g.userID, rules[i].Source, strings.Join(rules[i].RepTypesInSidebar, ", "))
			continue
		}
		queries = append(queries, query)
	}
	for _, query := range queries {
		remaining, err := g.runAll(ctx, query)
		if errors.Is(err, errSemanticTimeLimit) {
			fmt.Fprintf(g.out, cli_lang.Text("%s: 時間になったので止めました。作った文 %d 件（次は続きから作ります）\n", "%s: stopped at the time limit. prepared %d texts (the next run continues from here)\n"),
				g.userID, g.computedCount)
			// 種類ごとの残り。文のほかは printFileSummary が出す
			if remaining > 0 {
				fmt.Fprintf(g.out, cli_lang.Text("%s: 記録の文の残り %d 件\n", "%s: %d texts of records left\n"), g.userID, remaining)
			}
			g.printFileSummary()
			return nil
		}
		if errors.Is(err, errSemanticDisabled) {
			printSemanticDisabled(g.out)
			return nil
		}
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(g.out, cli_lang.Text("%s: 終わりました。作った文 %d 件、かかった時間 %s\n", "%s: done. prepared %d texts in %s\n"),
		g.userID, g.computedCount, time.Since(g.startedAt).Round(time.Second))
	g.printFileSummary()
	return nil
}

func (g *semanticCacheGenerator) printFileSummary() {
	if g.files != nil && g.files.fileCount+g.files.failedCount != 0 {
		fmt.Fprintf(g.out, cli_lang.Text("%s: 調べたファイルとプラグインの記録 %d 件、作った画像 %d 枚、開けなかったもの %d 件\n", "%s: looked into %d files and plugin records, prepared %d images, could not read %d\n"),
			g.userID, g.files.fileCount, g.files.imageCount, g.files.failedCount)
		for _, kind := range semanticFileKinds {
			if count := g.files.counts[kind]; count.Pending > 0 {
				g.printCount(semanticFileKindLabel(kind), count.All, count.Pending, 0)
			}
		}
	}
}

// runAll は1つの検索条件（nil は全部の記録）について、文とファイルの中身を作る。時間切れなら、残りの文の件数と errSemanticTimeLimit を返す。
func (g *semanticCacheGenerator) runAll(ctx context.Context, query *find.FindQuery) (int, error) {
	// 種類ごとの全部の数を先に出す。画面の「意味検索の状態」にも、全部の種類の数が出る
	if err := g.countFiles(ctx, query); err != nil {
		return 0, err
	}
	isTextWanted := len(g.kinds) == 0 || slices.Contains(g.kinds, semanticCacheKindText)
	for {
		g.lastSwitchWait, g.switchWait = g.switchWait, 0
		if isTextWanted {
			if remaining, err := g.runQuery(ctx, query); err != nil {
				return remaining, err
			}
		}
		isMore, err := g.runFiles(ctx, query)
		if err != nil || !isMore {
			return 0, err
		}
	}
}

func (g *semanticCacheGenerator) isTimeUp() bool {
	return !g.deadline.IsZero() && time.Now().After(g.deadline)
}

// runQuery は1つの検索条件（nil は全部の記録）について作る。時間切れなら残りの件数と errSemanticTimeLimit を返す。
func (g *semanticCacheGenerator) runQuery(ctx context.Context, query *find.FindQuery) (int, error) {
	sent := map[string]struct{}{}
	g.rejectedCount = 0
	for isFirst := true; ; isFirst = false {
		g.extendSession(ctx)
		if isFirst {
			g.printCounting()
		}
		askedAt := time.Now()
		response := &req_res.GetSemanticPendingTextsResponse{}
		if err := g.client.post(ctx, "/api/get_semantic_pending_texts", &req_res.GetSemanticPendingTextsRequest{
			SessionID:    g.client.SessionID,
			LocaleName:   addTagLocaleName,
			ModelVersion: g.modelVersion,
			Query:        query,
			RemoveUnused: isFirst && query == nil,
		}, response); err != nil {
			return 0, err
		}
		if err := semanticResponseError("/api/get_semantic_pending_texts", response.Errors); err != nil {
			return 0, err
		}
		texts := slices.DeleteFunc(response.Texts, func(text req_res.SemanticPendingText) bool {
			_, isSent := sent[text.Key]
			return isSent
		})
		label := cli_lang.Text("記録の文", "texts of records")
		if isFirst {
			g.switchWait += time.Since(askedAt)
			g.printCount(label, response.AllCount, response.TotalCount, 0)
		}
		if len(texts) == 0 {
			if response.TotalCount > g.rejectedCount {
				// 送ったのに未作成のまま（別のプロセスがキャッシュを消した等）。同じものを計算し続けない
				return response.TotalCount, fmt.Errorf("%d texts are still pending after sending their vectors", response.TotalCount)
			}
			return 0, nil
		}
		// 途中で GPU に替わると何十倍も速くなるので、残り時間は、前に出してからの速さで見積もる（文の長さは揃っていないので、だいたいの目安）
		from, setupBefore, doneBefore := time.Now(), g.texts.setupSpent, 0
		computed, err := g.computeAndSend(ctx, texts, sent, func(done int) {
			remaining := response.TotalCount - done
			spent := time.Since(from) - (g.texts.setupSpent - setupBefore)
			if g.printProgress(label, response.AllCount, remaining, spent/time.Duration(done-doneBefore)*time.Duration(remaining)) {
				from, setupBefore, doneBefore = time.Now(), g.texts.setupSpent, done
			}
		})
		if err != nil {
			return response.TotalCount - computed, err
		}
	}
}

// computeAndSend は texts を計算しながら小分けにサーバへ送り、送った数を返す。
// 途中で止まっても（Ctrl+C・時間切れ・計算の失敗）、そこまでに計算した分は送る。
// onSent は、送るたびに、それまでに送った数で呼ぶ。
func (g *semanticCacheGenerator) computeAndSend(ctx context.Context, texts []req_res.SemanticPendingText, sent map[string]struct{}, onSent func(done int)) (int, error) {
	if len(texts) == 0 {
		return 0, nil
	}
	computeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	contents := make([]string, len(texts))
	for i, text := range texts {
		contents[i] = text.Text
	}

	var firstErr error
	sentCount := 0
	batch := []req_res.SemanticVector{}
	lastPost := time.Now()
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := g.send(ctx, batch); err != nil {
			firstErr = firstOf(firstErr, err)
			cancel()
			return
		}
		sentCount += len(batch)
		g.computedCount += len(batch)
		for _, vector := range batch {
			sent[vector.Key] = struct{}{}
		}
		batch = batch[:0]
		lastPost = time.Now()
		onSent(sentCount)
	}
	g.texts.compute(computeCtx, contents, g.isTimeUp, func(i int, vector []float32, err error) {
		key := texts[i].Key
		if errors.Is(err, semantic_engine.ErrRejected) {
			// その文だけが計算できない。ほかの文まで止めない
			sent[key] = struct{}{}
			g.rejectedCount++
			slog.Log(ctx, gkill_log.Warn, "error at embed text", "error", fmt.Sprintf("%q", err))
			return
		}
		if err != nil {
			firstErr = firstOf(firstErr, err)
			cancel()
			return
		}
		batch = append(batch, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(vector)})
		if firstErr == nil && (len(batch) >= semanticVectorsPerPost || time.Since(lastPost) >= semanticPostInterval) {
			flush()
		}
	})
	flush()
	if firstErr != nil {
		return sentCount, firstErr
	}
	if err := ctx.Err(); err != nil {
		return sentCount, err
	}
	if g.isTimeUp() && sentCount < len(texts) {
		return sentCount, errSemanticTimeLimit
	}
	return sentCount, nil
}

// firstOf は最初に起きたエラーを残す。
func firstOf(first error, second error) error {
	if first != nil {
		return first
	}
	return second
}

func (g *semanticCacheGenerator) send(ctx context.Context, vectors []req_res.SemanticVector) error {
	return g.sendVectors(ctx, g.modelVersion, vectors)
}

func (g *semanticCacheGenerator) sendVectors(ctx context.Context, modelVersion string, vectors []req_res.SemanticVector) error {
	// Ctrl+C で止めたときも、計算し終えた分は送り切る
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	g.extendSession(ctx)
	response := &req_res.AddSemanticVectorsResponse{}
	if err := g.client.post(ctx, "/api/add_semantic_vectors", &req_res.AddSemanticVectorsRequest{
		SessionID:    g.client.SessionID,
		LocaleName:   addTagLocaleName,
		ModelVersion: modelVersion,
		Vectors:      vectors,
	}, response); err != nil {
		return err
	}
	return semanticResponseError("/api/add_semantic_vectors", response.Errors)
}

// extendSession はセッションの期限を延ばす。失敗しても続ける（次の機会に延ばせる）。
func (g *semanticCacheGenerator) extendSession(ctx context.Context) {
	if g.refreshSession == nil {
		return
	}
	g.refreshMu.Lock()
	defer g.refreshMu.Unlock()
	if err := g.refreshSession(); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at refresh generate_semantic_cache session ttl", "user_id", fmt.Sprintf("%q", g.userID), "error", fmt.Sprintf("%q", err))
	}
}

// printCounting は、記録を全部調べて数える間（多いと数十秒かかる）に、止まって見えないように出す。
func (g *semanticCacheGenerator) printCounting() {
	fmt.Fprintf(g.out, cli_lang.Text("%s: 件数を数えています\n", "%s: counting\n"), g.userID)
}

// printCount は、label の全部の数と残りの数を出す。残りだけだと、何のうちの残りかが分からない。duration が 0 なら、残り時間は出さない。
func (g *semanticCacheGenerator) printCount(label string, all int, remaining int, duration time.Duration) {
	if duration == 0 {
		fmt.Fprintf(g.out, cli_lang.Text("%s: %s 全 %d 件のうち、残り %d 件\n", "%s: %s: %[4]d of %[3]d left\n"), g.userID, label, all, remaining)
		return
	}
	fmt.Fprintf(g.out, cli_lang.Text("%s: %s 全 %d 件のうち、残り %d 件（およそ %s）\n", "%s: %s: %[4]d of %[3]d left (about %[5]s)\n"),
		g.userID, label, all, remaining, duration.Round(time.Minute))
}

// printProgress は printCount を、semanticProgressInterval に1回だけ出し、出したかを返す。
func (g *semanticCacheGenerator) printProgress(label string, all int, remaining int, duration time.Duration) bool {
	if time.Since(g.lastProgress) < semanticProgressInterval {
		return false
	}
	g.lastProgress = time.Now()
	g.printCount(label, all, remaining, duration)
	return true
}
