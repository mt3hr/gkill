package sdk

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// プラグインの多言語対応。
//
// 言語はプラグインごとの config.json の "language" で決まる。空・未知の値なら OS の言語に合わせ、
// OS の言語が7言語のどれでもなければ英語にする。gkill のインストーラーは選ばれた言語を
// `gkill_server setup` 経由で config.json に書く（項目が無いときだけ。設定画面で選んだ言語は上書きしない）。
//
// 訳はプラグインのソースディレクトリの locales/<言語>.json（gkill 本体の src/locales と同じ、
// 階層のない、キーと値の JSON。差し込む値は {name}）に置き、go:embed でバイナリへ埋め込む。
// SDK 自身の文言（設定画面・会話表示・スキャンの警告）は SDK の locales/ にある。
//
// 記録そのものの値（タイトルなど）も訳す。そのためキャッシュに訳した値を埋め込むプラグインは、
// cache_meta に言語を持ち、設定の言語と違えばキャッシュを作り直すこと。
// Kyou の ID の材料には訳した文字列を混ぜないこと（言語を変えると ID が変わり、付けたタグやテキストが外れる）。

// ConfigKeyLanguage は config.json の言語のキー。
const ConfigKeyLanguage = "language"

// SupportedLanguages は対応する言語（gkill 本体と同じ7言語）。並びは設定画面の選択肢の順。
var SupportedLanguages = []string{"ja", "en", "zh", "ko", "es", "fr", "de"}

// FallbackLanguage は OS の言語が対応外のとき・訳が欠けているときに使う言語。
const FallbackLanguage = "en"

// languageNames は設定画面の選択肢に出す、その言語自身での名前。
var languageNames = map[string]string{
	"ja": "日本語",
	"en": "English",
	"zh": "中文",
	"ko": "한국어",
	"es": "Español",
	"fr": "Français",
	"de": "Deutsch",
}

// LanguageName は言語コードをその言語自身での名前にする（"ja" → "日本語"）。対応外ならコードのまま。
func LanguageName(lang string) string {
	if name, ok := languageNames[lang]; ok {
		return name
	}
	return lang
}

// NormalizeLanguage は "ja-JP"・"ja_JP.UTF-8"・"zh-Hans-CN"・"EN" のような値を対応言語のコードにする。
// 対応外・空なら "" を返す。
func NormalizeLanguage(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	// "ja_JP.UTF-8@euro" → "ja"
	base := strings.ToLower(value)
	if i := strings.IndexAny(base, "-_.@"); i >= 0 {
		base = base[:i]
	}
	if slices.Contains(SupportedLanguages, base) {
		return base
	}
	return ""
}

// ConfiguredLanguage は config.json に書かれた言語を返す。書かれていない・対応外なら ""（OS に合わせる）。
func ConfiguredLanguage(cfg Config) string {
	if cfg == nil {
		return ""
	}
	value, _ := cfg[ConfigKeyLanguage].(string)
	return NormalizeLanguage(value)
}

// LanguageOf は設定から表示に使う言語を決める。config.json の言語、無ければ OS の言語。
func LanguageOf(cfg Config) string {
	if lang := ConfiguredLanguage(cfg); lang != "" {
		return lang
	}
	return OSLanguage()
}

// LanguageFromForm は設定画面のフォームの言語の欄を読む。
// 欄が無ければ ok=false（その保存では言語を変えない）。空は「OS に合わせる」で "" を返す。
// 対応外の値は ok=false にして、書かれていた値を変えない。
func LanguageFromForm(form map[string]string) (lang string, ok bool) {
	value, exists := form[ConfigKeyLanguage]
	if !exists {
		return "", false
	}
	if strings.TrimSpace(value) == "" {
		return "", true
	}
	lang = NormalizeLanguage(value)
	if lang == "" {
		return "", false
	}
	return lang, true
}

// ApplyLanguage は設定のコピーに言語を書く。"" なら項目を消す（OS に合わせる）。
func ApplyLanguage(cfg Config, lang string) Config {
	next := Config{}
	for k, v := range cfg {
		next[k] = v
	}
	if lang == "" {
		delete(next, ConfigKeyLanguage)
	} else {
		next[ConfigKeyLanguage] = lang
	}
	return next
}

var (
	osLanguageOnce  sync.Once
	osLanguageValue string
	// templateLanguage は config.json の雛形を書く言語。--gkill-init-config と一緒に --gkill-language で渡されたときだけ入る
	templateLanguage string
)

// TemplateLanguage は config.json の雛形（`_comment` などの説明）を書く言語。Handler.NewDefaultConfig の中で使う（Handler.DefaultConfig はフラグより前に作られるので反映されない）。
// インストーラー（gkill_server setup --plugin_language）が --gkill-init-config に --gkill-language を添えたときはその言語、
// ほかは OSLanguage。雛形を OS の言語で書いてから language だけを書き足すと、設定画面に出る config.json の説明だけが
// OS の言語のまま残る（日本語の Windows に英語で入れると、英語の画面に日本語の説明が混ざる）。
func TemplateLanguage() string {
	if templateLanguage != "" {
		return templateLanguage
	}
	return OSLanguage()
}

// setTemplateLanguage は --gkill-language を雛形の言語にする。--gkill-init-config のときだけ使う
// （ふだんの起動で雛形を作るときは OS の言語。表示の言語は config.json の language で決まる）。対応外の値は無視する。
func setTemplateLanguage(initConfig bool, lang string) {
	if !initConfig {
		return
	}
	templateLanguage = NormalizeLanguage(lang)
}

// OSLanguage は OS の表示言語を対応言語のコードで返す。読めない・対応外なら FallbackLanguage。
// プロセスの間は変わらないものとして1回だけ読む。
func OSLanguage() string {
	osLanguageOnce.Do(func() {
		osLanguageValue = detectOSLanguage(runtime.GOOS, os.Getenv, platformLanguages, androidLanguages)
	})
	return osLanguageValue
}

// SetOSLanguageForTesting は OSLanguage の結果を lang に固定し、元に戻す関数を返す。テスト専用。
// OS の言語は CI（Linux の LANG=C.UTF-8 → 英語）と手元（日本語）で違うので、
// デフォルトの言語の出力を見るテストは TestMain でこれを呼んで固定すること。
func SetOSLanguageForTesting(lang string) (restore func()) {
	OSLanguage() // 先に1回読ませて、あとで Once が上書きしないようにする
	previous := osLanguageValue
	osLanguageValue = lang
	return func() { osLanguageValue = previous }
}

// detectOSLanguage は OSLanguage の本体。読み手を差し替えられるようにしてある（テスト用）。
//
// Windows は表示言語の API を先に見る（Git Bash などは LANG を英語で立てるので、環境変数を先に見ると外れる）。
// Android は getprop を先に見る（アプリから起動したプロセスに LANG は無い）。
// ほかは POSIX の順（LC_ALL → LC_MESSAGES → LANG → LANGUAGE）。"C" / "POSIX" は「指定なし」として飛ばす。
func detectOSLanguage(goos string, getenv func(string) string, platform func() []string, android func() []string) string {
	var candidates []string
	switch goos {
	case "windows":
		if platform != nil {
			candidates = append(candidates, platform()...)
		}
	case "android":
		if android != nil {
			candidates = append(candidates, android()...)
		}
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		value := getenv(key)
		if key == "LANGUAGE" {
			// "ja:en" のような優先順の並び
			value, _, _ = strings.Cut(value, ":")
		}
		candidates = append(candidates, value)
	}
	for _, candidate := range candidates {
		trimmed := strings.TrimSpace(candidate)
		upper := strings.ToUpper(trimmed)
		if trimmed == "" || upper == "C" || upper == "POSIX" || strings.HasPrefix(upper, "C.") {
			continue
		}
		if lang := NormalizeLanguage(trimmed); lang != "" {
			return lang
		}
		// 対応外の言語が指定されていれば、それ以降（より弱い指定）は見ずにデフォルトの言語にする
		return FallbackLanguage
	}
	return FallbackLanguage
}

// androidLanguages は端末の言語（例 ja-JP）を getprop で読む。
func androidLanguages() []string {
	var languages []string
	for _, prop := range []string{"persist.sys.locale", "ro.product.locale"} {
		out, err := exec.Command("/system/bin/getprop", prop).Output()
		if err != nil {
			continue
		}
		if value := strings.TrimSpace(string(out)); value != "" {
			languages = append(languages, value)
		}
	}
	return languages
}

// Catalog は1つのプラグイン（または SDK）の訳の一式。
type Catalog struct {
	messages map[string]map[string]string
}

// placeholderPattern は差し込みの {name}。
var placeholderPattern = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)

// LoadCatalog は fsys の dir/<言語>.json を7言語ぶん読む。
// どれか1つでも欠けていたり内容が不正だったりすればエラーにする（埋め込みなのでビルドの誤り）。
func LoadCatalog(fsys fs.FS, dir string) (*Catalog, error) {
	c := &Catalog{messages: map[string]map[string]string{}}
	for _, lang := range SupportedLanguages {
		data, err := fs.ReadFile(fsys, path.Join(dir, lang+".json"))
		if err != nil {
			return nil, fmt.Errorf("error at read locale %s: %w", lang, err)
		}
		messages := map[string]string{}
		if err := json.Unmarshal(data, &messages); err != nil {
			return nil, fmt.Errorf("error at parse locale %s: %w", lang, err)
		}
		c.messages[lang] = messages
	}
	return c, nil
}

// MustLoadCatalog は LoadCatalog の失敗で panic する。パッケージ変数の初期化に使う
// （訳は埋め込みなので、読めないのはビルドの誤り。各プラグインの CheckCatalog のテストが先に失敗して見つかる）。
func MustLoadCatalog(fsys fs.FS, dir string) *Catalog {
	c, err := LoadCatalog(fsys, dir)
	if err != nil {
		panic(err)
	}
	return c
}

// T は key の訳を lang で返す。params は名前と値の組（"count", 3, "name", "x"）で、{count} {name} に差し込む。
// lang に訳が無ければ英語、それも無ければ日本語、それも無ければキーそのものを返す（画面を空にしない）。
func (c *Catalog) T(lang, key string, params ...any) string {
	text, ok := c.lookup(lang, key)
	if !ok {
		text = key
	}
	if len(params) == 0 {
		return text
	}
	values := map[string]string{}
	for i := 0; i+1 < len(params); i += 2 {
		name, _ := params[i].(string)
		values[name] = fmt.Sprint(params[i+1])
	}
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		name := match[1 : len(match)-1]
		if value, ok := values[name]; ok {
			return value
		}
		return match
	})
}

func (c *Catalog) lookup(lang, key string) (string, bool) {
	if c == nil {
		return "", false
	}
	for _, l := range []string{lang, FallbackLanguage, "ja"} {
		if text, ok := c.messages[l][key]; ok && text != "" {
			return text, true
		}
	}
	return "", false
}

// Has は key が日本語の訳にあるかを返す（テスト用）。
func (c *Catalog) Has(key string) bool {
	_, ok := c.messages["ja"][key]
	return ok
}

// CheckCatalog は訳の一式を検査する。各プラグインのテストから呼ぶ。
//   - 7言語の全部がある
//   - どの言語も同じキーの集合を持つ（訳し漏れ・消し漏れを出さない）
//   - 値が空でない
//   - 差し込み（{name}）の集合が言語をまたいで同じ（訳で差し込みを消すと値が出なくなる）
func CheckCatalog(fsys fs.FS, dir string) error {
	c, err := LoadCatalog(fsys, dir)
	if err != nil {
		return err
	}
	var problems []error
	base := c.messages["ja"]
	for _, lang := range SupportedLanguages {
		messages := c.messages[lang]
		for key := range base {
			if _, ok := messages[key]; !ok {
				problems = append(problems, fmt.Errorf("%s: missing key %s", lang, key))
			}
		}
		for key, text := range messages {
			baseText, ok := base[key]
			if !ok {
				problems = append(problems, fmt.Errorf("%s: extra key %s (not in ja)", lang, key))
				continue
			}
			if strings.TrimSpace(text) == "" {
				problems = append(problems, fmt.Errorf("%s: empty value for %s", lang, key))
			}
			if !samePlaceholders(baseText, text) {
				problems = append(problems, fmt.Errorf("%s: placeholders of %s differ from ja", lang, key))
			}
		}
	}
	return errors.Join(problems...)
}

func samePlaceholders(a, b string) bool {
	collect := func(s string) []string {
		var names []string
		for _, m := range placeholderPattern.FindAllStringSubmatch(s, -1) {
			names = append(names, m[1])
		}
		slices.Sort(names)
		return slices.Compact(names)
	}
	return slices.Equal(collect(a), collect(b))
}

//go:embed locales/*.json
var sdkLocales embed.FS

// sdkCatalog は SDK 自身の文言（設定画面・会話表示・スキャンの警告）。
var sdkCatalog = MustLoadCatalog(sdkLocales, "locales")

// T は SDK 自身の文言を lang で返す。configview / chatview から使う。プラグインは自分の Catalog を使うこと。
func T(lang, key string, params ...any) string {
	return sdkCatalog.T(lang, key, params...)
}
