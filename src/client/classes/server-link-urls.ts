'use strict'

/** リンクのアドレスを組み立てるのに要る、サーバの設定 */
export interface ServerLinkSetting {
    /** 待ち受けアドレス（"127.0.0.1:9999" や ":9999"）。ポートだけを使う。"" なら分からない */
    address: string
    enable_tls: boolean
    lan_hostname: string
    private_ip: string
    global_hostname: string
}

export interface ServerLinkURLs {
    local: string
    lan: string
    over_lan: string
}

/** いま画面を開いているアドレス（window.location の要る部分だけ） */
type CurrentLocation = Pick<Location, 'origin' | 'hostname'>

/** 待ち受けアドレスから ":ポート" を取り出す（Go の gkill_options.ServerAddressPortSuffix と同じ） */
export function port_suffix(address: string): string {
    const index = address.lastIndexOf(':')
    return index < 0 ? '' : address.slice(index)
}

/**
 * 共有リンクとパスワード設定リンクの「ローカル」「LAN内」「グローバル」のアドレスを作る。
 * 決まっていないものは "" を返す。path は "/" から始まる、クエリを含んだ部分。
 *
 * ホスト名からアドレスを決める順:
 *   1. "https://" などから書いてあれば、そのまま使う（トンネルなど、外からのポートがサーバと違うとき）
 *   2. いま画面を開いているホストと同じなら、いまのアドレスを使う（実際につながっていると分かっているため）
 *   3. ポートまで書いてあれば、足さない
 *   4. どれでもなければ、サーバのポートを足す
 */
export function build_server_link_urls(setting: ServerLinkSetting, path: string, current: CurrentLocation = window.location): ServerLinkURLs {
    const scheme = setting.enable_tls ? 'https://' : 'http://'
    const port = port_suffix(setting.address)

    const build = (host: string): string => {
        const trimmed = host.trim().replace(/\/+$/, '')
        if (trimmed === '') {
            return ''
        }
        if (/^https?:\/\//i.test(trimmed)) {
            return trimmed + path
        }
        if (trimmed === current.hostname) {
            return current.origin + path
        }
        if (/:\d+$/.test(trimmed)) {
            return scheme + trimmed + path
        }
        return scheme + trimmed + port + path
    }

    return {
        local: `${scheme}localhost${port}${path}`,
        lan: build(setting.lan_hostname || setting.private_ip),
        over_lan: build(setting.global_hostname),
    }
}
