import { describe, expect, test } from 'vitest'
import '@/classes/api/gkill-api'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { parse_kyou_id_input } from '@/classes/parse-kyou-id-input'
import { is_similar_search_usable } from '@/classes/semantic-text-fallback'
import { build_similar_kyous_column_query, build_similar_kyous_query } from '@/classes/similar-kyous-query'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'

describe('build_similar_kyous_query', () => {
    test('期間・保管場所・タグでは絞らず、非表示のタグだけは守る', () => {
        const application_config = new ApplicationConfig()
        const hidden = new TagStructElementData()
        hidden.tag_name = 'TagHidden'
        hidden.is_force_hide = true
        const shown = new TagStructElementData()
        shown.tag_name = 'TagA'
        application_config.tag_struct.children = [hidden, shown]

        const query = build_similar_kyous_query('kyou-a', application_config)
        expect(query.similar_kyou_id).toBe('kyou-a')
        expect(query).toMatchObject({
            tags: null, reps: null, rep_types: null, words: null, semantic_text: null,
            calendar_start_time: null, calendar_end_time: null, sort_type: KyouSortType.semantic_score,
            include_end_timeis: false,
        })
        expect(query.hide_tags).toEqual(['TagHidden'])
        expect(query, '件数で絞っている').toMatchObject({ semantic_top_k: null, semantic_max_per_text: null, semantic_min_score: null })
    })
})

describe('build_similar_kyous_column_query', () => {
    test('デフォルトの条件に期間・タグ・検索文が入っていても引き継がず、件数で絞らず近い順にする', () => {
        const default_query = new FindKyouQuery()
        default_query.keywords = '旅行'
        default_query.words = ['旅行']
        default_query.tags = ['TagA']
        default_query.calendar_start_time = new Date('2024-01-01T00:00:00Z')
        default_query.semantic_top_k = 10
        default_query.sort_type = KyouSortType.create_time_desc
        default_query.is_sort_type_selected = true
        const query = build_similar_kyous_column_query('kyou-a', default_query, new ApplicationConfig())
        expect(query).toMatchObject({
            similar_kyou_id: 'kyou-a', keywords: '', words: null, tags: null, calendar_start_time: null,
            semantic_top_k: null, semantic_max_per_text: null,
            sort_type: KyouSortType.semantic_score, is_sort_type_selected: false,
        })
        expect(default_query.similar_kyou_id, 'デフォルトの条件を書き換えている').toBeNull()
    })
})

describe('parse_kyou_id_input', () => {
    test.each([
        ['kyou-a', 'kyou-a'],
        ['  kyou-a\n', 'kyou-a'],
        ['https://localhost:9999/kyou?kyou_id=kyou-a&x=1', 'kyou-a'],
        ['/kyou?kyou_id=kyou-a', 'kyou-a'],
        ['https://localhost:9999/kyou', 'https://localhost:9999/kyou'],
        ['http://[', 'http://['],
        ['', ''],
    ])('%s', (input, expected) => {
        expect(parse_kyou_id_input(input)).toBe(expected)
    })
})

describe('is_similar_search_usable', () => {
    test('データがあるときだけ使える。HTML 出力では使えない', () => {
        const application_config = new ApplicationConfig()
        expect(is_similar_search_usable(application_config)).toBe(false)
        application_config.is_similar_search_available = true
        expect(is_similar_search_usable(application_config)).toBe(true)
        expect(is_similar_search_usable(application_config.clone())).toBe(true)
        application_config.for_export_kyou = true
        expect(is_similar_search_usable(application_config)).toBe(false)
    })
})
