/**
 * 端末の通知バー（ステータスバー）の色を、画面の上のバーの色に合わせる。Android アプリでは、画面の下の
 * ナビゲーションバーの部分もページの背景色に合わせる。
 *
 * 色を受け取る側は2つあり、どちらも `<meta name="theme-color">` を見る。
 *  - ブラウザとインストールした PWA: ブラウザが meta を読んで通知バーへ付ける。PWA の画面の一番下の色は
 *    ページから変えられず、manifest の theme_color になる。サーバがテーマに合った manifest を返し
 *    （vite.config.ts の darkWebManifest）、Chrome が次に manifest の更新を確認したときに変わる
 *  - Android アプリ（WebView）: WebView は meta を見ないので、アプリがページへ注入したスクリプト
 *    （WebThemeColor.kt）が meta の変化を検出して塗り替える。ナビゲーションバーの部分に使う背景色は、
 *    標準の項目が無いので data-background に入れる
 *
 * テーマを切り替える場所は各ページと設定画面に分かれているので、切り替える側ではなくテーマの値を見る。
 * こうすると設定画面のプレビューと、その取り消しでも色が変わる。
 */
import { watch, type WatchStopHandle } from 'vue'
import type { ThemeInstance } from 'vuetify'

export function set_theme_color_meta(app_bar_color: string, background_color: string): void {
    const meta = document.querySelector('meta[name="theme-color"]')
    meta?.setAttribute('data-background', background_color)
    meta?.setAttribute('content', app_bar_color)
}

export function sync_theme_color_with_app_bar(theme: Pick<ThemeInstance, 'current'>): WatchStopHandle {
    return watch(() => theme.current.value.colors, (colors) => {
        set_theme_color_meta(String(colors['app-bar']), String(colors.background))
    }, { immediate: true })
}
