/**
 * ApplicationConfig.clone() が構造をディープコピーすることを確かめる。
 *
 * 構造編集ダイアログは cloned_application_config の構造を in-place で書き換える
 * (children.push / splice / move_struct_*)。参照コピーのままだと実体まで到達してしまい、
 * キャンセルしても編集が取り消せない。
 * 実際に kftl_template_struct と mi_board_struct が参照コピーのままになっており、
 * KFTLテンプレート構造編集の「キャンセル」は機能していなかった。
 * 次に構造を1つ足したときも同じ抜けが起きないよう、6種すべてを自動で確かめる。
 */
import { describe, test, expect, vi, beforeEach } from 'vitest'

// i18n を先に初期化してから被テストモジュールを読む
import { i18n } from '../../helpers/setup-i18n'
vi.mock('@/i18n', () => ({ i18n }))

import { localize_reserved_struct_names, restore_reserved_struct_names } from '@/classes/datas/config/reserved-struct-names'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { GkillAPI } from '@/classes/api/gkill-api'

/** clone がディープコピーすべき構造フィールド */
const STRUCT_FIELDS = [
    'tag_struct',
    'rep_struct',
    'device_struct',
    'rep_type_struct',
    'kftl_template_struct',
    'mi_board_struct',
] as const

type StructField = typeof STRUCT_FIELDS[number]
type StructNode = { children?: Array<unknown> | null }

function struct_of(config: ApplicationConfig, field: StructField): StructNode {
    return (config as unknown as Record<StructField, StructNode>)[field]
}

describe('ApplicationConfig.clone', () => {
    beforeEach(() => {
        vi.restoreAllMocks()
    })

    test.each(STRUCT_FIELDS)('%s は別インスタンスになる', (field) => {
        const config = new ApplicationConfig()
        const cloned = config.clone()

        expect(struct_of(cloned, field)).not.toBe(struct_of(config, field))
    })

    test.each(STRUCT_FIELDS)('%s の子を足しても元に波及しない', (field) => {
        const config = new ApplicationConfig()
        const cloned = config.clone()

        const cloned_struct = struct_of(cloned, field)
        cloned_struct.children = cloned_struct.children ?? []
        cloned_struct.children.push({ id: 'added-by-dialog' })

        const original_children = struct_of(config, field).children ?? []
        expect(original_children).toHaveLength(0)
    })
})

describe('「無ければ足す」系はツリー全体を探す', () => {
    beforeEach(() => {
        vi.restoreAllMocks()
        vi.spyOn(GkillAPI, 'get_gkill_api').mockReturnValue({
            generate_uuid: vi.fn(() => 'test-uuid'),
        } as unknown as GkillAPI)
    })

    // 直下しか見ていなかった頃は、フォルダへ移動するたびにルートへ再生成されて2個になった
    test('フォルダの中にある「すべて」を重複生成しない', async () => {
        const config = new ApplicationConfig()
        config.mi_board_struct.children = [
            {
                ...config.mi_board_struct,
                id: 'folder-1',
                is_dir: true,
                board_name: 'フォルダ',
                key: 'フォルダ',
                name: 'フォルダ',
                children: [{ ...config.mi_board_struct, id: 'all-1', board_name: 'すべて', key: 'すべて', name: 'すべて', children: null }],
            },
        ]

        await config.append_all_mi_board()

        expect(config.mi_board_struct.children).toHaveLength(1)
    })

    test('どこにも無ければルート直下に足す', async () => {
        const config = new ApplicationConfig()
        config.mi_board_struct.children = []

        await config.append_all_mi_board()

        expect(config.mi_board_struct.children).toHaveLength(1)
        expect(config.mi_board_struct.children?.[0].board_name).toBe('すべて')
    })

    test('フォルダの中にある「no tags」を重複生成しない', async () => {
        const config = new ApplicationConfig()
        config.tag_struct.children = [
            {
                ...config.tag_struct,
                id: 'folder-1',
                is_dir: true,
                tag_name: 'フォルダ',
                key: 'フォルダ',
                name: 'フォルダ',
                children: [{ ...config.tag_struct, id: 'no-tags-1', tag_name: 'no tags', key: 'no tags', name: 'no tags', children: null }],
            },
        ]

        await config.append_no_tags()

        expect(config.tag_struct.children).toHaveLength(1)
    })

    // key / tag_name は検索条件に使う判定用の特別な値なので英語のまま。表示名だけを訳す（「すべて」のボードと同じ形）
    test('新しく足す「no tags」は、判定用の特別な値はそのままで表示名だけ訳語になる', async () => {
        const config = new ApplicationConfig()
        config.tag_struct.children = []

        await config.append_no_tags()

        const node = config.tag_struct.children![0]
        expect(node.key).toBe('no tags')
        expect(node.tag_name).toBe('no tags')
        expect(node.name).toBe(i18n.global.t('NO_TAGS_NAME'))
        expect(node.name).not.toBe('no tags')
    })

    test('保存済みツリーの未リネームの「no tags」は訳語に、利用者がリネームした名前はそのままにする', async () => {
        const config = new ApplicationConfig()
        config.tag_struct.children = [
            { ...config.tag_struct, id: 'no-tags-1', tag_name: 'no tags', key: 'no tags', name: 'no tags', is_dir: false, children: null },
        ]
        await config.append_no_tags()
        expect(config.tag_struct.children![0].name).toBe(i18n.global.t('NO_TAGS_NAME'))

        const renamed = new ApplicationConfig()
        renamed.tag_struct.children = [
            { ...renamed.tag_struct, id: 'no-tags-1', tag_name: 'no tags', key: 'no tags', name: '未分類', is_dir: false, children: null },
        ]
        await renamed.append_no_tags()
        expect(renamed.tag_struct.children![0].name).toBe('未分類')
    })

    // 日本語で保存した名前は、英語で開くと英語になる。利用者が付けた名前はどの言語でも変えない
    test('前の言語の訳のまま保存された名前を、今の言語に直す', async () => {
        i18n.global.setLocaleMessage('en', { NO_TAGS_NAME: 'No tags', NO_DEVICE_NAME: 'None', ALL_MI_BOARD_NAME: 'All' } as never)
        i18n.global.locale = 'en' as never
        try {
            const config = new ApplicationConfig()
            const base = { is_dir: false, children: null }
            config.tag_struct.children = [
                { ...config.tag_struct, ...base, id: 't1', tag_name: 'no tags', key: 'no tags', name: 'タグなし' },
                { ...config.tag_struct, ...base, id: 't2', tag_name: 'TagA', key: 'TagA', name: 'タグなし' },
            ]
            config.device_struct.children = [{ ...config.device_struct, ...base, id: 'd1', device_name: 'なし', key: 'なし', name: 'なし' }]
            config.mi_board_struct.children = [{ ...config.mi_board_struct, ...base, id: 'b1', board_name: 'すべて', key: 'すべて', name: 'すべて' }]
            await config.append_no_tags()
            await config.append_no_devices()
            await config.append_all_mi_board()
            expect(config.tag_struct.children!.map((node) => node.name)).toEqual(['No tags', 'タグなし'])
            expect(config.device_struct.children![0].name).toBe('None')
            expect(config.mi_board_struct.children![0].name).toBe('All')

            // 保存するときは言語によらない値へ戻す
            restore_reserved_struct_names(config)
            expect(config.tag_struct.children!.map((node) => node.name)).toEqual(['no tags', 'タグなし'])
            expect(config.mi_board_struct.children![0].name).toBe('すべて')
        } finally {
            i18n.global.locale = 'ja' as never
        }
    })

    // 「数値」を「数値記録」に変えたように訳そのものを変えると、保存済みの古い訳だけが残る
    test('以前の訳のまま保存された記録分類の名前も、今の名前に直す', async () => {
        const config = new ApplicationConfig()
        const base = { is_dir: false, children: null }
        config.rep_type_struct.children = [
            { ...config.rep_type_struct, ...base, id: 'r1', rep_type_name: 'KC', key: 'KC', name: '数値' },
            { ...config.rep_type_struct, ...base, id: 'r2', rep_type_name: 'Nlog', key: 'Nlog', name: '数値' },
        ]
        localize_reserved_struct_names("rep_type_struct", config.rep_type_struct)
        expect(config.rep_type_struct.children!.map((node) => node.name)).toEqual(['数値記録', '数値'])
    })

    test('フォルダの中にある「なし」デバイスを重複生成しない', async () => {
        const config = new ApplicationConfig()
        config.device_struct.children = [
            {
                ...config.device_struct,
                id: 'folder-1',
                is_dir: true,
                device_name: 'フォルダ',
                key: 'フォルダ',
                name: 'フォルダ',
                children: [{ ...config.device_struct, id: 'none-1', device_name: 'なし', key: 'なし', name: 'なし', children: null }],
            },
        ]

        await config.append_no_devices()

        expect(config.device_struct.children).toHaveLength(1)
    })
})
