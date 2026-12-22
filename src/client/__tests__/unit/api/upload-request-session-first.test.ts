import { describe, expect, test, vi } from 'vitest'
import { i18n } from '../../helpers/setup-i18n'

vi.mock('@/i18n', () => ({ i18n }))

// 要求クラスと gkill-api.ts は互いに import し合うので、先に GkillAPI を読み込む
import '@/classes/api/gkill-api'
import { UploadFilesRequest } from '@/classes/api/req_res/upload-files-request'
import { UploadGPSLogFilesRequest } from '@/classes/api/req_res/upload-gps-log-files-request'
import { UploadSkillRequest } from '@/classes/api/req_res/upload-skill-request'

// アップロードの本文が大きいと、サーバは本文の先頭（32MB まで）の session_id でログインを確かめてから
// 続きを読む（auth_middleware.go の readUploadBody）。session_id がファイルの中身より後ろに来ると、
// ログインしていても大きいアップロードが断られる。JSON.stringify はプロパティを作った順に並べるので、
// GkillAPIRequest のコンストラクタが session_id を先に作ることに頼っている。その順を固定する。
describe('アップロードの要求では session_id がファイルの中身より前に並ぶ', () => {
    test.each([
        ['upload_files', () => { const req = new UploadFilesRequest(); req.session_id = 'sid'; req.files = []; return req }, 'files'],
        ['upload_gpslog_files', () => { const req = new UploadGPSLogFilesRequest(); req.session_id = 'sid'; req.gps_log_files = []; return req }, 'gps_log_files'],
        ['upload_skill', () => { const req = new UploadSkillRequest(); req.session_id = 'sid'; req.zip_base64 = 'x'; return req }, 'zip_base64'],
    ])('%s', (_name, make, payload_key) => {
        const keys = Object.keys(JSON.parse(JSON.stringify(make())))
        expect(keys.indexOf('session_id')).toBeGreaterThanOrEqual(0)
        expect(keys.indexOf('session_id')).toBeLessThan(keys.indexOf(payload_key))
    })
})
