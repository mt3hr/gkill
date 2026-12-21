/**
 * mi-board-names.ts のテスト。
 *
 * ボード名プルダウンの並び順を ApplicationConfig のボードツリーへ揃える純関数を固定する。
 * サーバの get_mi_board_list は Go の map を回して集めているので順序を保証せず
 * (dao/reps/mi_repositories.go / mi_re_kyou_repositories.go。doc コメントにも明記)、
 * そのまま :items に渡すと読み込むたびにプルダウンの並びが入れ替わる。
 */
import { MI_ALL_BOARD_KEY, collect_mi_board_names_in_config_order, resolve_clicked_mi_board_names, sort_mi_board_names_by_config_order } from '@/classes/mi-board-names'
import type { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'

function make_node(board_name: string, children: Array<MiBoardStructElementData> | null = null): MiBoardStructElementData {
    return {
        name: board_name,
        id: 'id-'.concat(board_name),
        board_name: board_name,
        check_when_inited: true,
        children: children,
        key: board_name,
        is_checked: false,
        indeterminate: false,
        is_dir: children !== null,
    }
}

// 保存済みの MI_BOARD_STRUCT と同じ形。
// ルートは board_name が空で key が __root__、子はボードのリーフだけのフラット構造
function make_root(board_names: Array<string>): MiBoardStructElementData {
    const root = make_node('', board_names.map(board_name => make_node(board_name)))
    root.name = '__root__'
    root.key = '__root__'
    root.board_name = ''
    return root
}

// 「利用者が設定ダイアログで並べた順」を表すボードの列。Inbox は追加ビューのデフォルト値
const CONFIGURED_BOARDS = ['Inbox', 'ボードA', 'ボードB', 'ボードC', 'ボードD', 'ボードE', 'ボードF', 'ボードG', 'ボードH']

describe('collect_mi_board_names_in_config_order', () => {
    test('children の順で board_name を返す', () => {
        expect(collect_mi_board_names_in_config_order(make_root(['b', 'a', 'c'])))
            .toStrictEqual(['b', 'a', 'c'])
    })

    test('board_name が空のルートは含めない', () => {
        const names = collect_mi_board_names_in_config_order(make_root(['Inbox']))
        expect(names).toStrictEqual(['Inbox'])
        expect(names).not.toContain('')
    })

    test('入れ子のフォルダも DFS 順に辿る', () => {
        const root = make_root([])
        root.children = [
            make_node('Inbox'),
            make_node('folder', [make_node('ボードA'), make_node('ボードB')]),
            make_node('ボードC'),
        ]
        // フォルダ自身も board_name を持っていれば取り込む(判定はあくまで board_name の有無)
        expect(collect_mi_board_names_in_config_order(root))
            .toStrictEqual(['Inbox', 'folder', 'ボードA', 'ボードB', 'ボードC'])
    })

    test('children が null / struct が null でも例外にならない', () => {
        expect(collect_mi_board_names_in_config_order(make_node('x'))).toStrictEqual(['x'])
        expect(collect_mi_board_names_in_config_order(null)).toStrictEqual([])
    })
})

describe('sort_mi_board_names_by_config_order', () => {
    test('APIの順がばらばらでも設定順に並ぶ', () => {
        const struct = make_root(CONFIGURED_BOARDS)
        // マップ反復順を模したシャッフル
        const from_api = ['ボードE', 'ボードH', 'Inbox', 'ボードF', 'ボードC', 'ボードG', 'ボードB', 'ボードD', 'ボードA']
        expect(sort_mi_board_names_by_config_order(from_api, struct)).toStrictEqual(CONFIGURED_BOARDS)
    })

    test('呼ぶたびにAPIの順が変わっても結果は同じ', () => {
        const struct = make_root(CONFIGURED_BOARDS)
        const first = sort_mi_board_names_by_config_order(['ボードF', 'Inbox', 'ボードC'], struct)
        const second = sort_mi_board_names_by_config_order(['ボードC', 'ボードF', 'Inbox'], struct)
        expect(first).toStrictEqual(second)
    })

    test('設定に無いボードはAPIの順のまま末尾へ', () => {
        const struct = make_root(['Inbox', 'ボードA'])
        expect(sort_mi_board_names_by_config_order(['新ボードB', 'ボードA', '新ボードA', 'Inbox'], struct))
            .toStrictEqual(['Inbox', 'ボードA', '新ボードB', '新ボードA'])
    })

    test('ボード構造で足して、まだタスクの無いボードも、設定の位置に出る', () => {
        const struct = make_root(['Inbox', '新しく足したボード', 'ボードA'])
        expect(sort_mi_board_names_by_config_order(['ボードA', 'Inbox'], struct))
            .toStrictEqual(['Inbox', '新しく足したボード', 'ボードA'])
    })

    test('「すべて」は候補へ混ぜない', () => {
        // append_all_mi_board() が入れる仮想ノード「すべて」はツリー先頭にいる
        const struct = make_root([MI_ALL_BOARD_KEY].concat(['Inbox', 'ボードA']))
        const sorted = sort_mi_board_names_by_config_order(['ボードA', 'Inbox'], struct)
        expect(sorted).toStrictEqual(['Inbox', 'ボードA'])
        expect(sorted).not.toContain(MI_ALL_BOARD_KEY)
    })

    test('「すべて」という名前のボードが実在すればそれは残る', () => {
        const struct = make_root([MI_ALL_BOARD_KEY, 'Inbox'])
        expect(sort_mi_board_names_by_config_order(['Inbox', MI_ALL_BOARD_KEY], struct))
            .toStrictEqual([MI_ALL_BOARD_KEY, 'Inbox'])
    })

    test('重複は1つにまとめる', () => {
        const struct = make_root(['Inbox', 'ボードA'])
        expect(sort_mi_board_names_by_config_order(['ボードA', 'Inbox', 'ボードA', '新ボード', '新ボード'], struct))
            .toStrictEqual(['Inbox', 'ボードA', '新ボード'])
        expect(sort_mi_board_names_by_config_order([], make_root(['Inbox', 'Inbox']))).toStrictEqual(['Inbox'])
    })

    test('ルートの空文字は結果に出ない', () => {
        const struct = make_root(['Inbox'])
        expect(sort_mi_board_names_by_config_order(['Inbox'], struct)).toStrictEqual(['Inbox'])
    })

    test('設定の読み込み前(struct が null / children が null)はAPIの順のまま', () => {
        expect(sort_mi_board_names_by_config_order(['b', 'a'], null)).toStrictEqual(['b', 'a'])
        expect(sort_mi_board_names_by_config_order(['b', 'a'], make_root([]))).toStrictEqual(['b', 'a'])
    })

    test('ボードがまだ1つも使われていなければ、設定のボードを出す（設定も無ければ空）', () => {
        expect(sort_mi_board_names_by_config_order([], make_root(['Inbox']))).toStrictEqual(['Inbox'])
        expect(sort_mi_board_names_by_config_order([], null)).toStrictEqual([])
    })

    test('入力配列を書き換えない', () => {
        const from_api = ['ボードA', 'Inbox']
        sort_mi_board_names_by_config_order(from_api, make_root(['Inbox', 'ボードA']))
        expect(from_api).toStrictEqual(['ボードA', 'Inbox'])
    })
})

describe('resolve_clicked_mi_board_names', () => {
    const struct = make_root([MI_ALL_BOARD_KEY].concat(CONFIGURED_BOARDS))

    test('ルート行のクリックでは何も開かない', () => {
        // click_group_by_user が上げてくる形。ルート自身の key が先頭に載る
        const items = ['__root__', MI_ALL_BOARD_KEY].concat(CONFIGURED_BOARDS)
        expect(resolve_clicked_mi_board_names(items, struct)).toStrictEqual([])
    })

    test('__root__ 単体でも何も開かない', () => {
        expect(resolve_clicked_mi_board_names(['__root__'], struct)).toStrictEqual([])
    })

    test('リーフのクリックはそのボードを開く', () => {
        expect(resolve_clicked_mi_board_names(['Inbox'], struct)).toStrictEqual(['Inbox'])
    })

    test('「すべて」はツリーの実ノードなので開ける', () => {
        expect(resolve_clicked_mi_board_names([MI_ALL_BOARD_KEY], struct)).toStrictEqual([MI_ALL_BOARD_KEY])
    })

    test('フォルダ行のクリックでも何も開かない', () => {
        const nested = make_root(['Inbox'])
        nested.children?.push(make_node('フォルダ', [make_node('ボードA'), make_node('ボードB')]))
        expect(resolve_clicked_mi_board_names(['フォルダ', 'ボードA', 'ボードB'], nested)).toStrictEqual([])
    })

    test('ツリーにまだ無いボードでもリーフのクリックなら開く', () => {
        // append_not_found_mi_boards() が取り込む前のボードをエラーを出さずに無視しない
        expect(resolve_clicked_mi_board_names(['作ったばかりのボード'], struct))
            .toStrictEqual(['作ったばかりのボード'])
    })

    test('空文字は開かない', () => {
        expect(resolve_clicked_mi_board_names([''], struct)).toStrictEqual([])
    })

    test('struct が null でも __root__ は開かない', () => {
        // 設定の読み込み前。ルートキーはツリーを見なくてもボードではないと分かる
        expect(resolve_clicked_mi_board_names(['__root__'], null)).toStrictEqual([])
        expect(resolve_clicked_mi_board_names(['Inbox'], null)).toStrictEqual(['Inbox'])
    })

    test('空の入力は空のまま', () => {
        expect(resolve_clicked_mi_board_names([], struct)).toStrictEqual([])
    })
})

describe('MI_ALL_BOARD_KEY', () => {
    test('ロケール非依存のハードコード値であること', () => {
        // append_all_mi_board() が作るノードの key/board_name と同じでなければならない。
        // i18n の訳語にすると日本語以外のロケールで「すべて」が使えなくなる
        expect(MI_ALL_BOARD_KEY).toBe('すべて')
    })
})
