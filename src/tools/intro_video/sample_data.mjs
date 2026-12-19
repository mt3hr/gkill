// サンプルデータを VM の中で起動し、撮影中の Edge で開く（台本の前処理から呼ぶ。スナップショット sample_ready が前提）
import { VM_DEFAULTS, sampleDataGuestHome } from './vm_commands.mjs'
import { waitFor } from './vbox.mjs'

export const SAMPLE_URL = 'http://127.0.0.1:8888/'

// サーバを起動して記録ビュー（最初に開く画面）まで開き、そのタブを返す。同じ PC からなので、パスワードを聞かれずに入る
export async function openSampleData(ctx) {
    const home = sampleDataGuestHome(VM_DEFAULTS)
    // 待受は --address で 127.0.0.1 に寄せる（v1.1.12 までのサンプルデータは全インターフェースで待ち、ファイアウォールの確認が出る）
    await ctx.agent.request('start_process', {
        file: `${home}\\gkill_server.exe`,
        args: ['--gkill_home_dir', '.', '--address', '127.0.0.1:8888'],
        cwd: home,
        // サーバのコンソールウィンドウは最小化で起動する（そのままだと Edge の前に出て、パスワード未設定の案内などが映り込むことがある）
        windowStyle: 'Minimized',
    })
    await ctx.agent.request('start_edge', { url: 'about:blank' })
    const { page } = await ctx.connectBrowser()
    // サーバが待ち受けるまでは開けないので、開けるまで読み直す
    await waitFor(async () => {
        try {
            await page.goto(SAMPLE_URL)
            return true
        } catch {
            return false
        }
    }, { timeoutMs: 120000, intervalMs: 2000, what: 'サンプルデータのサーバの起動' })
    await page.waitForURL(/simple_record_view/, { timeout: 60000 })
    return page
}
