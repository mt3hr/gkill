// ファイル受け渡しサーバー。VM の中から NAT のゲートウェイ（VM_DEFAULTS.natGateway = ホストの 127.0.0.1）越しに HTTP で使う。
//   GET /<トークン>/get/<名前>  ホストが offer したファイルを渡す（入力エージェントの入れ替え・VM の中の ffmpeg）
//   PUT /<トークン>/put/<名前>  VM が録った動画を受け取り、ホストが accept した保存先に書く
// 受けるのは 127.0.0.1 だけ。通すのは登録した名前だけで、要求からパスを組み立てない。トークンは起動ごとの使い捨て。
import http from 'node:http'
import fs from 'node:fs'
import crypto from 'node:crypto'
import { pipeline } from 'node:stream/promises'

// 要求のパスを読む（純粋関数）。トークンが違う・形が違う・名前に使えない文字があるときは null
export function parseDeskPath(url, token) {
    const match = /^\/([^/]+)\/(get|put)\/([^/?#]+)$/.exec(String(url))
    if (!match || match[1] !== token) return null
    let name
    try {
        name = decodeURIComponent(match[3])
    } catch {
        return null
    }
    if (!/^[A-Za-z0-9_][A-Za-z0-9._-]*$/.test(name)) return null
    return { kind: match[2], name }
}

export async function startFileDesk({ port, log = console.log }) {
    const token = crypto.randomBytes(16).toString('hex')
    const offered = new Map()
    const accepted = new Map()
    const server = http.createServer(async (req, res) => {
        const route = parseDeskPath(req.url ?? '', token)
        try {
            if (route?.kind === 'get' && req.method === 'GET' && offered.has(route.name)) {
                const file = offered.get(route.name)
                res.writeHead(200, { 'content-type': 'application/octet-stream', 'content-length': fs.statSync(file).size })
                await pipeline(fs.createReadStream(file), res)
                return
            }
            if (route?.kind === 'put' && req.method === 'PUT' && accepted.has(route.name)) {
                const file = accepted.get(route.name)
                await pipeline(req, fs.createWriteStream(file))
                log(`  VM から受け取りました: ${file}（${fs.statSync(file).size} バイト）`)
                res.writeHead(204).end()
                return
            }
            res.writeHead(404).end()
        } catch (e) {
            log(`  ファイル受け渡しサーバーでエラー: ${e.message}`)
            if (!res.headersSent) res.writeHead(500)
            res.end()
        }
    })
    await new Promise((resolve, reject) => {
        server.once('error', reject)
        server.listen(port, '127.0.0.1', resolve)
    })
    return {
        offer(name, file) { offered.set(name, file) },
        accept(name, file) { accepted.set(name, file) },
        // VM の中から見た URL
        guestUrl(gateway, kind, name) { return `http://${gateway}:${port}/${token}/${kind}/${encodeURIComponent(name)}` },
        close() {
            // VM の WebClient が keep-alive で残した接続も切る（残すと close が戻らない）
            server.closeAllConnections()
            return new Promise((resolve) => server.close(() => resolve()))
        },
    }
}
