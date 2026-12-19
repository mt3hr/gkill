package sdk

import (
	"testing"
	"testing/fstest"
)

// SDK 自身の訳が7言語そろっていること（キーの集合・空値・差し込み）。
func TestSDKCatalogIsComplete(t *testing.T) {
	if err := CheckCatalog(sdkLocales, "locales"); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"ja":          "ja",
		"ja-JP":       "ja",
		"ja_JP.UTF-8": "ja",
		"EN":          "en",
		"en-US":       "en",
		"zh-Hans-CN":  "zh",
		"zh_TW":       "zh",
		"de-DE@euro":  "de",
		"pt-BR":       "",
		"":            "",
		"  fr  ":      "fr",
	}
	for in, want := range cases {
		if got := NormalizeLanguage(in); got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectOSLanguage(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	list := func(values ...string) func() []string {
		return func() []string { return values }
	}
	cases := []struct {
		name     string
		goos     string
		env      map[string]string
		platform func() []string
		android  func() []string
		want     string
	}{
		{"windows は表示言語の API を環境変数より先に見る", "windows", map[string]string{"LANG": "en_US.UTF-8"}, list("ja-JP"), nil, "ja"},
		{"windows で API が空なら環境変数", "windows", map[string]string{"LANG": "fr_FR.UTF-8"}, list(), nil, "fr"},
		{"android は getprop を見る", "android", nil, nil, list("ko-KR"), "ko"},
		{"linux は LC_ALL を LANG より先に見る", "linux", map[string]string{"LC_ALL": "de_DE.UTF-8", "LANG": "ja_JP.UTF-8"}, nil, nil, "de"},
		{"C と POSIX は指定なしとして飛ばす", "linux", map[string]string{"LC_ALL": "C", "LANG": "C.UTF-8", "LANGUAGE": "es:en"}, nil, nil, "es"},
		{"対応外の言語は英語にし、優先度の低い指定は見ない", "linux", map[string]string{"LC_ALL": "pt_BR.UTF-8", "LANG": "ja_JP.UTF-8"}, nil, nil, "en"},
		{"何も無ければ英語", "linux", nil, nil, nil, "en"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := detectOSLanguage(c.goos, env(c.env), c.platform, c.android); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestLanguageOfPrefersConfig(t *testing.T) {
	restore := SetOSLanguageForTesting("ko")
	defer restore()
	if got := LanguageOf(Config{ConfigKeyLanguage: "fr"}); got != "fr" {
		t.Errorf("config の言語 = %q, want fr", got)
	}
	if got := LanguageOf(Config{ConfigKeyLanguage: "xx"}); got != "ko" {
		t.Errorf("対応外の値は OS の言語 = %q, want ko", got)
	}
	if got := LanguageOf(Config{}); got != "ko" {
		t.Errorf("未設定は OS の言語 = %q, want ko", got)
	}
	if got := LanguageOf(nil); got != "ko" {
		t.Errorf("nil は OS の言語 = %q, want ko", got)
	}
}

func TestLanguageFromFormAndApply(t *testing.T) {
	if _, ok := LanguageFromForm(map[string]string{"source_dirs": "x"}); ok {
		t.Error("欄が無いときは言語を変えない")
	}
	if lang, ok := LanguageFromForm(map[string]string{ConfigKeyLanguage: ""}); !ok || lang != "" {
		t.Errorf("空は OS に合わせる: %q %v", lang, ok)
	}
	if _, ok := LanguageFromForm(map[string]string{ConfigKeyLanguage: "xx"}); ok {
		t.Error("対応外の値では言語を変えない")
	}
	if lang, ok := LanguageFromForm(map[string]string{ConfigKeyLanguage: "de"}); !ok || lang != "de" {
		t.Errorf("de: %q %v", lang, ok)
	}

	base := Config{"source_dirs": []string{"a"}, ConfigKeyLanguage: "ja"}
	applied := ApplyLanguage(base, "")
	if _, exists := applied[ConfigKeyLanguage]; exists {
		t.Error("空なら項目を消す")
	}
	if base[ConfigKeyLanguage] != "ja" {
		t.Error("元の設定を書き換えない")
	}
	if ApplyLanguage(base, "es")[ConfigKeyLanguage] != "es" {
		t.Error("言語を書く")
	}
}

func testCatalogFS(ja, en, zh string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for _, lang := range SupportedLanguages {
		content := en
		switch lang {
		case "ja":
			content = ja
		case "zh":
			content = zh
		}
		fsys["locales/"+lang+".json"] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestCatalogTranslateAndFallback(t *testing.T) {
	fsys := testCatalogFS(
		`{"HELLO": "こんにちは {name}", "ONLY_JA": "日本語だけ"}`,
		`{"HELLO": "Hello {name}", "ONLY_JA": ""}`,
		`{"HELLO": "", "ONLY_JA": ""}`,
	)
	c := MustLoadCatalog(fsys, "locales")
	if got := c.T("ja", "HELLO", "name", "gkill"); got != "こんにちは gkill" {
		t.Errorf("ja: %q", got)
	}
	if got := c.T("zh", "HELLO", "name", "gkill"); got != "Hello gkill" {
		t.Errorf("空の訳は英語へ: %q", got)
	}
	if got := c.T("en", "ONLY_JA"); got != "日本語だけ" {
		t.Errorf("英語も空なら日本語へ: %q", got)
	}
	if got := c.T("en", "MISSING"); got != "MISSING" {
		t.Errorf("無いキーはキーのまま: %q", got)
	}
	if got := c.T("ja", "HELLO"); got != "こんにちは {name}" {
		t.Errorf("差し込みが無ければそのまま: %q", got)
	}
}

func TestCheckCatalogFindsProblems(t *testing.T) {
	fsys := testCatalogFS(
		`{"A": "あ {count}", "B": "い"}`,
		`{"A": "a", "B": "b", "C": "c"}`,
		`{"A": "啊 {count}"}`,
	)
	err := CheckCatalog(fsys, "locales")
	if err == nil {
		t.Fatal("問題があるのに通った")
	}
	for _, want := range []string{"zh: missing key B", "en: extra key C", "en: placeholders of A differ"} {
		if !contains(err.Error(), want) {
			t.Errorf("%q が無い: %v", want, err)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
