// コンポーネント/ディレクティブは vite-plugin-vuetify (autoImport) が
// テンプレートでの使用箇所を見て個別にimportする。ここで一括登録すると
// 未使用のものまで全部バンドルされるので登録しないこと。
import "vuetify/styles"
import { watch } from "vue"
import { createVuetify, type ThemeDefinition } from "vuetify"
import { aliases, mdi } from "vuetify/iconsets/mdi"
import { de, en, es, fr, ja, ko, zhHans } from "vuetify/locale"
import { i18n } from "@/i18n"

const gkill_theme: ThemeDefinition = {
	dark: false,
	colors: {
		background: '#ffffff',
		'background-focused': '#C0C0C0',
		surface: '#ffffff',
		primary: '#2672ed',
		'primary-darken-1': '#2672ed',
		"on-primary": '#ffffff',
		secondary: '#999999',
		'secondary-darken-1': '#999999',
		"on-secondary": '#ffffff',
		error: '#B00020',
		info: '#2672ed',
		success: '#4CAF50',
		warning: '#FB8C00',
		highlight: '#8cffbe',
		'app-bar': '#2672ed',
		'on-app-bar': '#ffffff',
		'tag-background': '#d3d3d3',
		'tag-text': '#0000ff',
	},
}

const gkill_dark_theme: ThemeDefinition = {
	dark: true,
	colors: {
		background: '#212121',
		'background-focused': '#4D4D4D',
		surface: '#212121',
		primary: '#2672ed',
		'primary-darken-1': '#2672ed',
		"on-primary": '#ffffff',
		secondary: '#999999',
		'secondary-darken-1': '#999999',
		"on-secondary": '#ffffff',
		'attached-text-background': '#eee',
		// 入力欄の下の理由などを文字の色として出すので、暗い地で読める明るさにする
		error: '#ff8a9b',
		info: '#2672ed',
		success: '#218025',
		warning: '#9e5800',
		highlight: '#60ab80',
		// 暗い画面で、上のバーとタグだけが明るく浮かないようにする
		'app-bar': '#1d3b66',
		'on-app-bar': '#ffffff',
		'tag-background': '#424a57',
		'tag-text': '#a8c7ff',
	},
}

const vuetify = createVuetify({
	icons: {
		defaultSet: "mdi",
		aliases,
		sets: {
			mdi,
		},
	},
	theme: {
		defaultTheme: 'gkill_theme',
		themes: {
			gkill_theme,
			gkill_dark_theme,
		},
	},
	// Vuetify 自身の文言（時刻ピッカーの「SELECT TIME」・日付ピッカーの月名や曜日など）。
	// 指定しないと英語のままで、日付ピッカーは各画面に locale="ja-JP" を直書きして日本語にしていた
	// （アプリの言語を変えても日本語のまま）。キーは gkill のロケール名（SUPPORTED_LOCALES）にそろえる
	locale: {
		locale: 'ja',
		fallback: 'en',
		messages: { ja, en, zh: zhHans, ko, es, fr, de },
	},
})

// アプリの言語（vue-i18n）を Vuetify にも反映する。言語を切り替える入口は i18n.ts / export-i18n.ts の
// set_locale と、出力 HTML の apply_baked_locale の3つあるので、入口ではなく値を見る
watch(() => i18n.global.locale, (locale) => {
	vuetify.locale.current.value = locale
}, { immediate: true })

export default vuetify

