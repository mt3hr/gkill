// Package cli_lang は、CLI が端末やインストーラーへ出す文言を、利用者の表示言語に合わせて日本語か英語から選ぶ。
//
// 選ぶのは日本語と英語の2つだけ。表示言語が日本語なら日本語、それ以外（画面が対応する残りの5言語を含む）は英語にする。
// 画面（Web）の文言は src/locales の7言語だが、CLI の文言は %w やパスを書式に含み、画面と共有しないので locales へは載せない
// （載せるとクライアントのバンドルにも入り、7言語の翻訳を揃える必要が出る）。
// 文言を選ぶのは出すときで、判定は最初に1回だけ行う（Windows は OS の表示言語、それ以外は LC_ALL / LC_MESSAGES / LANG）。
package cli_lang

import (
	"strings"
	"sync"
)

var (
	mu       sync.Mutex
	japanese *bool

	// uiLanguagesFunc は利用者の表示言語を、好む順に返す。テストで差し替える
	uiLanguagesFunc = uiLanguages
)

// Text は、利用者の表示言語が日本語なら ja を、それ以外なら en を返す。
func Text(ja string, en string) string {
	if IsJapanese() {
		return ja
	}
	return en
}

// IsJapanese は、利用者の表示言語が日本語かを返す。最初に呼ばれたときに1回だけ調べる。
func IsJapanese() bool {
	mu.Lock()
	defer mu.Unlock()
	if japanese == nil {
		value := isJapaneseLanguages(uiLanguagesFunc())
		japanese = &value
	}
	return *japanese
}

// isJapaneseLanguages は、いちばん好む表示言語（空でない最初のもの）が日本語かを返す。
func isJapaneseLanguages(languages []string) bool {
	for _, language := range languages {
		language = strings.TrimSpace(language)
		if language == "" {
			continue
		}
		language = strings.ToLower(language)
		return language == "ja" || strings.HasPrefix(language, "ja-") || strings.HasPrefix(language, "ja_") || strings.HasPrefix(language, "ja.")
	}
	return false
}

// Error は、文言を Error() のときに選ぶエラーを作る。パッケージ変数の判定用のエラー（errors.Is で比べるもの）に使う。
// errors.New(Text(...)) をパッケージ変数に置くと、表示言語を調べるのがパッケージの初期化の時点になるため。
func Error(ja string, en string) error {
	return &textError{ja: ja, en: en}
}

type textError struct {
	ja string
	en string
}

func (e *textError) Error() string {
	return Text(e.ja, e.en)
}

// SetJapaneseForTest は、テストの間だけ表示言語を固定する。戻り値の関数で元に戻す。
// 文言を比べるテストは、テストを回す PC の表示言語で結果が変わらないように、TestMain などでこれを呼ぶ。
func SetJapaneseForTest(value bool) (restore func()) {
	mu.Lock()
	previous := japanese
	japanese = &value
	mu.Unlock()
	return func() {
		mu.Lock()
		japanese = previous
		mu.Unlock()
	}
}
