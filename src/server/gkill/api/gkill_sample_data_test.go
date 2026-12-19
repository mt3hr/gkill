package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// TestGkillSampleData は、配布サンプル resources/gkill_sample_data（コミット済みの
// 静的な gkill_home 一式）が現行コードでそのまま動くことを検証する。
// サンプルデータは手作業更新のスナップショットで、他のどのテストも参照していないため、
// スキーマ移行や rep 種別の追加から取り残されても目の前ではエラーにならない
// （過去に「古いDBが移行されず読めなくなる」事故が実際に起きている）。
//
// 検証は必ずテンポラリへのコピーに対して行う。DAO は開くだけで CREATE TABLE・
// スキーマ移行・IDFスキャンにより DB を変異させるので、コミット済みの resources/ 配下の
// パスを DAO へ渡してはいけない（リポジトリが汚れる）。
func TestGkillSampleData(t *testing.T) {
	ctx := context.Background()

	sampleDir := findGkillSampleDataDir(t)

	// t.TempDir() ではなく os.MkdirTemp を使う。SQLite がファイルハンドルを
	// 開いたままだと Windows で自動 cleanup が失敗するため（gkill_dao_manager_test.go と同じ理由）。
	tmpHome, err := os.MkdirTemp("", "gkill_sample_data_home_*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	// 削除は defer ではなく最初に登録する t.Cleanup で行う。t.Cleanup は LIFO なので、
	// 後で登録する DAO クローズより後に走り、SQLite のハンドル解放後に消せる
	// （defer だと DAO クローズ前に走り、Windows ではロック中で数十MBが丸ごと残る）。
	// それでも caches/ の git_commit_log キャッシュDBだけはプロセス終了まで
	// ハンドルが残るため best-effort（残っても数百KB）。
	t.Cleanup(func() { os.RemoveAll(tmpHome) })

	if err := os.CopyFS(tmpHome, os.DirFS(sampleDir)); err != nil {
		t.Fatalf("サンプルデータのコピーに失敗: %v", err)
	}

	// gkill_options のグローバルをテンポラリ home へ差し替える（gkill_server_api_test.go と同じ処理）
	origHome := gkill_options.GkillHomeDir
	origLib := gkill_options.LibDir
	origCache := gkill_options.CacheDir
	origLog := gkill_options.LogDir
	origConfig := gkill_options.ConfigDir
	origData := gkill_options.DataDirectoryDefault
	origSkills := gkill_options.SkillsDir
	origTools := gkill_options.ToolsDir
	gkill_options.GkillHomeDir = tmpHome
	gkill_options.SkillsDir = filepath.Join(tmpHome, "skills")
	gkill_options.ToolsDir = filepath.Join(tmpHome, "tools")
	gkill_options.LibDir = filepath.Join(tmpHome, "lib", "base_directory")
	gkill_options.CacheDir = filepath.Join(tmpHome, "caches")
	gkill_options.LogDir = filepath.Join(tmpHome, "logs")
	gkill_options.ConfigDir = filepath.Join(tmpHome, "configs")
	gkill_options.DataDirectoryDefault = filepath.Join(tmpHome, "datas")
	t.Cleanup(func() {
		gkill_options.GkillHomeDir = origHome
		gkill_options.LibDir = origLib
		gkill_options.CacheDir = origCache
		gkill_options.LogDir = origLog
		gkill_options.ConfigDir = origConfig
		gkill_options.DataDirectoryDefault = origData
		gkill_options.SkillsDir = origSkills
		gkill_options.ToolsDir = origTools
	})

	// rep 定義の $GKILL_HOME はこの環境変数で展開される（gkill_dao_manager.go の os.ExpandEnv）。
	// 本番では InitGkillOptions が設定するが、テストでは自前で立てる。
	t.Setenv("GKILL_HOME", tmpHome)

	// 配布サンプルは migrate 済みの形でコミットする（ADR-0224）。残りの手順があると、配布物の
	// LAUNCH_GKILL_SAMPLE_DATA.bat で起動したときにサーバが起動を拒否する。手順を足したら、
	// 作業ツリーから作った gkill_server でサンプルのコピーに migrate を実行し、configs を差し替えてコミットし直すこと。
	status, err := migration.Inspect(ctx, gkill_options.ConfigDir)
	if err != nil {
		t.Fatalf("サンプルデータの移行の要否を調べられない: %v", err)
	}
	if len(status.Pending) != 0 {
		for _, step := range status.Pending {
			t.Errorf("サンプルデータに残りの移行手順がある: %d → %d %s", step.From, step.To, step.Description)
		}
		t.FailNow()
	}

	// ここで各 DAO のスキーマのバージョン検査が行われる（古いバージョンなら移行せず ErrMigrationRequired で失敗する）。
	manager, err := dao.NewGkillDAOManager()
	if err != nil {
		t.Fatalf("サンプルデータの configs で NewGkillDAOManager が失敗: %v", err)
	}
	t.Cleanup(func() {
		// Close() は GkillNotificationTargetDAO を閉じ忘れる既知の不具合があるので、
		// 参照を保持しておき個別に閉じる（gkill_server_api_test.go と同じ対処）。
		notifDAO := manager.ConfigDAOs.GkillNotificationTargetDAO
		manager.Close()
		if notifDAO != nil {
			notifDAO.Close(ctx)
		}
	})

	// サンプルの server_config は ENABLE_THIS_DEVICE の行が device 名を持つ
	// （utils.go の GetDevice と同じ手順）。以降のサブテストが共有する。
	serverConfigs, err := manager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(ctx)
	if err != nil {
		t.Fatalf("GetAllServerConfigs: %v", err)
	}
	device := ""
	for _, serverConfig := range serverConfigs {
		if serverConfig.EnableThisDevice {
			device = serverConfig.Device
		}
	}
	if device == "" {
		t.Fatal("ENABLE_THIS_DEVICE な server_config の行がサンプルに無い")
	}

	t.Run("account_auth", func(t *testing.T) {
		acc, err := manager.ConfigDAOs.AccountDAO.GetAccount(ctx, "gkill_sample_data")
		if err != nil {
			t.Fatalf("GetAccount(gkill_sample_data): %v", err)
		}
		if acc == nil {
			t.Fatal("サンプルアカウント gkill_sample_data が account.db に居ない")
		}
		if !acc.IsEnable {
			t.Error("gkill_sample_data が無効化されている")
		}
		if acc.PasswordHash == nil || *acc.PasswordHash == "" {
			t.Fatal("gkill_sample_data の PasswordHash が空。account.db がスキーマ移行で" +
				"パスワード無効化された可能性が高い（サンプルDBが現行スキーマから取り残されている）")
		}

		// ログインと同じ資格情報形式: クライアントは hex(sha256(パスワード)) を送る
		sum := sha256.Sum256([]byte("sample"))
		credential := hex.EncodeToString(sum[:])
		ok, err := acc.VerifyPassword(credential)
		if err != nil {
			t.Fatalf("VerifyPassword: %v", err)
		}
		if !ok {
			t.Error("README 記載のパスワード sample で認証が通らない")
		}

		wrongSum := sha256.Sum256([]byte("wrong"))
		ok, err = acc.VerifyPassword(hex.EncodeToString(wrongSum[:]))
		if err != nil {
			t.Fatalf("VerifyPassword(誤パスワード): %v", err)
		}
		if ok {
			t.Error("誤ったパスワードで認証が通ってしまう")
		}

		// admin はパスワード未設定（リセット待ち）で配布されるので存在だけ見る
		admin, err := manager.ConfigDAOs.AccountDAO.GetAccount(ctx, "admin")
		if err != nil {
			t.Fatalf("GetAccount(admin): %v", err)
		}
		if admin == nil {
			t.Error("admin アカウントが account.db に居ない")
		}

		// サンプルは bat が開いたブラウザで入力なしにログインさせる（ADR-0715 の同じ PC からの自動ログイン）。
		// 自動ログインは「パスワードなしのフラグがある・有効な・管理者でない利用者がちょうど1人」のときだけ働くので、
		// フラグが外れる・admin にも付く・3人目に付く、のどれでもエラーを出さずにログイン画面に戻る
		if !acc.AllowPasswordlessLocalLogin {
			t.Error("gkill_sample_data にパスワードなしのフラグが無い。bat で開いたブラウザがログイン画面で止まる")
		}
		accounts, err := manager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
		if err != nil {
			t.Fatalf("GetAllAccounts: %v", err)
		}
		autoLoginTargets := []string{}
		for _, account := range accounts {
			if account.AllowPasswordlessLocalLogin && account.IsEnable && !account.IsAdmin && account.PasswordResetToken == nil {
				autoLoginTargets = append(autoLoginTargets, account.UserID)
			}
		}
		if len(autoLoginTargets) != 1 || autoLoginTargets[0] != "gkill_sample_data" {
			t.Errorf("自動ログインの対象 = %v, want [gkill_sample_data]", autoLoginTargets)
		}
		if admin != nil && admin.AllowPasswordlessLocalLogin {
			t.Error("サンプルの admin にパスワードなしのフラグが付いている（配布物の管理者を入力なしで開ける）")
		}
	})

	// サンプルは記録ビューから始まる（ADR-0423。紹介した相手が最初に見る画面を簡単なほうにする）
	t.Run("default_page", func(t *testing.T) {
		config, err := manager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(ctx, "gkill_sample_data", device)
		if err != nil {
			t.Fatalf("GetApplicationConfig(gkill_sample_data): %v", err)
		}
		if config == nil {
			t.Fatal("gkill_sample_data の ApplicationConfig が無い")
		}
		if config.DefaultPage != user_config.NewAccountDefaultPage {
			t.Errorf("サンプルの DefaultPage = %q, want %q", config.DefaultPage, user_config.NewAccountDefaultPage)
		}
	})

	// 設定ツリーの説明は、AI が MCP で読む「この人の記録の付け方」（ADR-0632）。サンプルは手作業で更新する
	// スナップショットなので、実環境の設定をコピーし直したときなどに説明だけが抜けても、他のテストは失敗しない
	t.Run("struct_descriptions", func(t *testing.T) {
		config, err := manager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(ctx, "gkill_sample_data", device)
		if err != nil {
			t.Fatalf("GetApplicationConfig(gkill_sample_data): %v", err)
		}
		type structNode struct {
			Name        string       `json:"name"`
			Description string       `json:"description"`
			Children    []structNode `json:"children"`
		}
		trees := []struct {
			key string
			raw *json.RawMessage
		}{
			{"tag_struct", config.TagStruct},
			{"rep_struct", config.RepStruct},
			{"rep_type_struct", config.RepTypeStruct},
			{"device_struct", config.DeviceStruct},
			{"mi_board_struct", config.MiBoardStruct},
			{"kftl_template_struct", config.KFTLTemplate},
		}
		for _, tree := range trees {
			if tree.raw == nil {
				t.Errorf("サンプルの %s が無い", tree.key)
				continue
			}
			var root structNode
			if err := json.Unmarshal(*tree.raw, &root); err != nil {
				t.Errorf("サンプルの %s が JSON として読めない: %v", tree.key, err)
				continue
			}
			if len(root.Children) == 0 {
				t.Errorf("サンプルの %s に項目が1つも無い", tree.key)
			}
			// ルートは Web の編集ダイアログで開けない（説明を書けない）ので、子から見る
			var walk func(nodes []structNode, path string)
			walk = func(nodes []structNode, path string) {
				for _, node := range nodes {
					nodePath := path + "/" + node.Name
					if strings.TrimSpace(node.Description) == "" {
						t.Errorf("サンプルの %s の %q に説明（description）が無い", tree.key, nodePath)
					}
					walk(node.Children, nodePath)
				}
			}
			walk(root.Children, "")
		}
	})

	// 集計ビューは、サンプルを開いた人が最初に gkill の集計を見る場所。並べ替えの欄（sort_target / sort_order）が
	// 無いリストはデフォルト（集計値の降順）で読まれるのでエラーにはならないが、日付・曜日のリストが時系列に並ばなくなる
	t.Run("dnote_definitions", func(t *testing.T) {
		config, err := manager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(ctx, "gkill_sample_data", device)
		if err != nil {
			t.Fatalf("GetApplicationConfig(gkill_sample_data): %v", err)
		}
		if config.DnoteJSONData == nil {
			t.Fatal("サンプルの dnote_json_data が無い")
		}
		type dnoteList struct {
			Title      string `json:"title"`
			SortTarget string `json:"sort_target"`
			SortOrder  string `json:"sort_order"`
		}
		type dnoteItem struct {
			Title string `json:"title"`
		}
		type dnoteDefinition struct {
			Name  string        `json:"name"`
			Items [][]dnoteItem `json:"dnote_item_table_view_data"`
			Lists []dnoteList   `json:"dnote_list_item_table_view_data"`
		}
		var definitions []dnoteDefinition
		if err := json.Unmarshal(*config.DnoteJSONData, &definitions); err != nil {
			t.Fatalf("サンプルの dnote_json_data が集計ビューの定義の配列として読めない: %v", err)
		}
		if len(definitions) == 0 {
			t.Fatal("サンプルの集計ビューにタブが1つも無い")
		}
		// リストは折り返さず横一列に並ぶ（dnote-list-table-view.vue。1本 208px）。4本で約830px になり、
		// 1500px の画面で記録の列と並べると集計ビューが右へはみ出すので、1つのタブに3本までにする
		const maxListsPerTab = 3
		// 集計項目も「タイトル: 値」を折り返さずに1行で出す（dnote-item-view.vue）ので、タイトルが長いと
		// 項目の列が広がって同じく右へはみ出す。値（「12時間30分」など）のぶんを残して、タイトルは4文字までにする
		const maxItemTitleRunes = 4
		for _, definition := range definitions {
			if len(definition.Lists) > maxListsPerTab {
				t.Errorf("集計ビュー %q のリストが %d 本ある, want %d 本まで（横に伸びて画面からはみ出す）", definition.Name, len(definition.Lists), maxListsPerTab)
			}
			for _, column := range definition.Items {
				for _, item := range column {
					if utf8.RuneCountInString(item.Title) > maxItemTitleRunes {
						t.Errorf("集計ビュー %q の集計項目 %q のタイトルが長い, want %d 文字まで（横に伸びて画面からはみ出す）", definition.Name, item.Title, maxItemTitleRunes)
					}
				}
			}
			for _, list := range definition.Lists {
				if list.SortTarget != "value" && list.SortTarget != "key" {
					t.Errorf("集計ビュー %q のリスト %q の sort_target = %q, want value か key", definition.Name, list.Title, list.SortTarget)
				}
				if list.SortOrder != "desc" && list.SortOrder != "asc" {
					t.Errorf("集計ビュー %q のリスト %q の sort_order = %q, want desc か asc", definition.Name, list.Title, list.SortOrder)
				}
			}
		}
		// 導入動画の台本（src/tools/intro_video/scripts/v1_hook.mjs・v2_tour.mjs）は、最初に開くタブで
		// 見出し「支出」のリストを探して送って見せる。名前を変えたら台本も直すこと
		hasExpense := false
		for _, list := range definitions[0].Lists {
			if list.Title == "支出" {
				hasExpense = true
			}
		}
		if !hasExpense {
			t.Errorf("サンプルの集計ビューの最初のタブ %q に、導入動画が探すリスト「支出」が無い", definitions[0].Name)
		}
	})

	t.Run("repository_definitions", func(t *testing.T) {
		if device != "gkill" {
			t.Errorf("有効デバイス名 = %q, want %q", device, "gkill")
		}

		// この Scan 自体が REPOSITORY 真偽値の storage class の回帰検出になる
		// （REAL で書かれた行があると Go 側の Scan が失敗する）
		repositories, err := manager.ConfigDAOs.RepositoryDAO.GetRepositories(ctx, "gkill_sample_data", device)
		if err != nil {
			t.Fatalf("GetRepositories: %v", err)
		}
		// rep 定義は設定でありデータの手動更新では揺れないので厳密一致で見る。
		// サンプルに rep を足したり消したりしたときはここも更新すること。
		if len(repositories) != 14 {
			t.Errorf("rep 定義が %d 件, want 14 件", len(repositories))
		}

		// GkillDAOManager.GetRepositories の rep 種別 switch は未知の種別を
		// エラーを出さずにスキップする（default 節が無い）ため、気づけるのはこの比較だけ。
		// 集合は gkill_dao_manager.go の switch の case と一致させること。
		knownTypes := map[string]struct{}{
			"kmemo": {}, "kc": {}, "urlog": {}, "timeis": {}, "mi": {},
			"nlog": {}, "lantana": {}, "tag": {}, "text": {}, "notification": {},
			"rekyou": {}, "mirekyou": {}, "directory": {}, "gpslog": {}, "git_commit_log": {},
		}
		for _, repository := range repositories {
			if _, ok := knownTypes[repository.Type]; !ok {
				t.Errorf("rep %q の種別 %q は現行コードに存在しない（エラーを出さずにスキップされ、そのrepのデータが消える）",
					repository.ID, repository.Type)
			}
			// 本番の展開経路（gkill_dao_manager.go の os.ExpandEnv）と同じ式でパスを解決する
			resolved := os.ExpandEnv(repository.File)
			if _, err := os.Stat(resolved); err != nil {
				t.Errorf("rep %q (type=%s) のパス %q が実在しない: %v",
					repository.ID, repository.Type, repository.File, err)
			}
		}
	})

	t.Run("find_kyous", func(t *testing.T) {
		findFilter := &FindFilter{}
		// ゼロ値の FindQuery = 全フィルタ未使用（null は「条件なし」の意味）= 非削除の全 Kyou
		kyous, gkillErrs, err := findFilter.FindKyous(ctx, "gkill_sample_data", device, manager, &find.FindQuery{})
		if err != nil {
			t.Fatalf("FindKyous: %v", err)
		}
		if len(gkillErrs) != 0 {
			t.Fatalf("FindKyous が GkillError を返した: %+v", gkillErrs)
		}
		if len(kyous) == 0 {
			t.Fatal("サンプルデータの全件検索が0件")
		}

		countsByDataType := map[string]int{}
		for _, kyou := range kyous {
			countsByDataType[kyou.DataType]++
		}
		// Mi / TimeIs の DataType は時刻の種類つき（mi_start / timeis_start 等）なので、
		// 「基底型そのもの」か「基底型 + _」の前方一致で数える。境界の _ を挟むのは
		// mirekyou_* を mi に誤マッチさせないため（プレフィックス判定の既知の罠）。
		countByBaseType := func(base string) int {
			total := 0
			for dataType, count := range countsByDataType {
				if dataType == base || strings.HasPrefix(dataType, base+"_") {
					total += count
				}
			}
			return total
		}
		// 完全一致件数はサンプルの手動更新のたびに合わなくなるので下限（≥1）だけ見る。
		// kc / rekyou / mirekyou / notification は0件で配布されているのでアサートしない。
		for _, baseType := range []string{"kmemo", "timeis", "mi", "nlog", "lantana", "urlog", "idf"} {
			if countByBaseType(baseType) == 0 {
				t.Errorf("data_type=%q 系の Kyou が0件。サンプルデータのこの rep が現行コードで読めていない。集計: %v",
					baseType, countsByDataType)
			}
		}
	})

	t.Run("listens_on_loopback_only", func(t *testing.T) {
		// サンプルデータは LAUNCH のバッチから、インストールした gkill と同じ PC で試すためのもの。
		// 待受のホストを空（":8888"）にすると全インターフェースで待ち、初回起動で Windows ファイアウォールの確認が出る。
		// 開く URL（LAUNCH_GKILL_SAMPLE_DATA.bat の http://127.0.0.1:8888/）と同じ 127.0.0.1 に固定しておく
		for _, serverConfig := range serverConfigs {
			if !serverConfig.EnableThisDevice {
				continue
			}
			host, _, err := net.SplitHostPort(serverConfig.Address)
			if err != nil || host != "127.0.0.1" {
				t.Errorf("サンプルの server_config.db の ADDRESS が 127.0.0.1 で待っていない: %q（全インターフェースで待つと、初回起動でファイアウォールの確認が出る）", serverConfig.Address)
			}
		}
	})

	t.Run("no_secret_material", func(t *testing.T) {
		// サンプルの server_config に Web Push の鍵を入れて配布しない。
		// 空であれば設定更新時にサーバが自動再生成する（handle_update_server_configs.go）。
		// ここが非空になったら、実環境の設定DBをサンプルへコピーした可能性を疑うこと。
		for _, serverConfig := range serverConfigs {
			if serverConfig.GkillNotificationPrivateKey != "" {
				t.Error("サンプルの server_config.db に GKILL_NOTIFICATION_PRIVATE_KEY の実値が入っている（秘密鍵は配布物に含めない）")
			}
			if serverConfig.GkillNotificationPublicKey != "" {
				t.Error("サンプルの server_config.db に GKILL_NOTIFICATION_PUBLIC_KEY が入っている（鍵ペアは空で配布し、利用者環境で自動生成させる）")
			}
		}
	})
}

// findGkillSampleDataDir はカレントディレクトリから親方向へ resources/gkill_sample_data を探す。
// go test の cwd はパッケージディレクトリなので、リポジトリルートまで遡って見つける。
// 見つからないときは Skip ではなく Fatal にする（Skip だと検証していないことに気づけないため）。
func findGkillSampleDataDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	for range 8 {
		candidate := filepath.Join(dir, "resources", "gkill_sample_data")
		if info, err := os.Stat(filepath.Join(candidate, "configs")); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatal("resources/gkill_sample_data が見つからない（リポジトリ外で実行している可能性）")
	return ""
}
