/**
 * 地図のヒートマップの数え方。
 * 訪問=同じ場所に5分以上いたら1回、記録=1件ごとに前後15分以内でいちばん近い位置へ1件。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
    RecordHeatmapAggregator, VisitHeatmapAggregator, heatmap_intensity, split_period_by_month,
    type GPSHeatmapPoint,
} from '@/classes/gps-heatmap'
import { build_heatmap_palette, create_heatmap_overlay, heatmap_color, heatmap_radius_px } from '@/classes/google-map-heatmap-overlay'

const MINUTE = 60 * 1000
const BASE = new Date(2026, 0, 10, 12, 0, 0, 0).getTime()
// 架空の場所。互いに 1km 以上離す
const PLACE_A = { lat: 35, lng: 139 }
const PLACE_B = { lat: 35.02, lng: 139 }

function at(place: { lat: number, lng: number }, minutes: number): GPSHeatmapPoint {
    return { ...place, time: BASE + minutes * MINUTE }
}

function visits(...chunks: Array<Array<GPSHeatmapPoint>>) {
    const aggregator = new VisitHeatmapAggregator()
    chunks.forEach(chunk => aggregator.add_points(chunk))
    return aggregator.finish()
}

describe('訪問の集計', () => {
    it('5分いたら1回、4分59秒なら数えない', () => {
        expect(visits([at(PLACE_A, 0), at(PLACE_A, 5)]).map(cell => cell.count)).toEqual([1])
        expect(visits([at(PLACE_A, 0), at(PLACE_A, 4 + 59 / 60)])).toEqual([])
    })

    it('通り過ぎただけの道は数えない', () => {
        // 1分ごとに約220m進む
        const walk = Array.from({ length: 30 }, (_, i) => at({ lat: 35 + i * 0.002, lng: 139 }, i))
        expect(visits(walk)).toEqual([])
    })

    it('30分未満の離脱は同じ訪問、30分以上離れて戻ると2回目', () => {
        const leave_for = (minutes: number) => visits([
            at(PLACE_A, 0), at(PLACE_A, 10),
            at(PLACE_B, 11), at(PLACE_B, 12),
            at(PLACE_A, 10 + minutes), at(PLACE_A, 20 + minutes),
        ]).map(cell => cell.count)
        expect(leave_for(29)).toEqual([1])
        expect(leave_for(30)).toEqual([2])
    })

    it('短い離脱を何度あっても1回のまま', () => {
        const points = [0, 1, 2, 3].flatMap(i => [
            at(PLACE_A, i * 25), at(PLACE_A, i * 25 + 10), at(PLACE_B, i * 25 + 15),
        ])
        expect(visits(points).map(cell => cell.count)).toEqual([1])
    })

    it('位置情報が30分以上途切れたら、そこで滞在を区切る', () => {
        // 両側とも5分に満たないので、つながったことにすると誤って1回になる
        expect(visits([at(PLACE_A, 0), at(PLACE_A, 4), at(PLACE_A, 34), at(PLACE_A, 38)])).toEqual([])
        // 29分の途切れはつながっている
        expect(visits([at(PLACE_A, 0), at(PLACE_A, 29)]).map(cell => cell.count)).toEqual([1])
    })

    it('月ごとに分けて渡しても、またいだ滞在は1回', () => {
        expect(visits([at(PLACE_A, 0), at(PLACE_A, 3)], [at(PLACE_A, 6)]).map(cell => cell.count)).toEqual([1])
    })

    it('数十mぶれても、同じ場所の訪問は1か所にまとまる', () => {
        const points = Array.from({ length: 40 }, (_, day) => {
            const place = { lat: PLACE_A.lat + (day % 5 - 2) * 0.0002, lng: PLACE_A.lng + (day % 3 - 1) * 0.0002 }
            return [at(place, day * 1440), at(place, day * 1440 + 20)]
        }).flat()
        expect(visits(points).map(cell => cell.count)).toEqual([40])
    })
})

describe('記録の集計', () => {
    function records(record_minutes: Array<number>, ...chunks: Array<Array<GPSHeatmapPoint>>) {
        const aggregator = new RecordHeatmapAggregator(record_minutes.map(minutes => BASE + minutes * MINUTE))
        chunks.forEach(chunk => aggregator.add_points(chunk))
        return aggregator.finish()
    }

    it('15分ちょうどまで結び付け、超えたら数えずに件数だけ返す', () => {
        expect(records([15], [at(PLACE_A, 0)])).toMatchObject({ cells: [{ count: 1 }], missing_count: 0 })
        expect(records([15.01], [at(PLACE_A, 0)])).toEqual({ cells: [], missing_count: 1 })
        expect(records([-15], [at(PLACE_A, 0)])).toMatchObject({ cells: [{ count: 1 }], missing_count: 0 })
        expect(records([-15.01], [at(PLACE_A, 0)])).toEqual({ cells: [], missing_count: 1 })
    })

    it('前後のうち近いほうの位置へ足す', () => {
        const { cells } = records([3, 8, 9], [at(PLACE_A, 0), at(PLACE_B, 10)])
        expect(cells.map(cell => [cell.lat, cell.count])).toEqual([[PLACE_A.lat, 1], [PLACE_B.lat, 2]])
    })

    it('記録の並び順にも、月ごとの分け方にも左右されない', () => {
        expect(records([12, 1], [at(PLACE_A, 0)], [at(PLACE_A, 14)]))
            .toMatchObject({ cells: [{ count: 2 }], missing_count: 0 })
    })

    it('位置情報が1件も無ければ全部が「位置が分からない記録」', () => {
        expect(records([0, 1, 2])).toEqual({ cells: [], missing_count: 3 })
    })
})

describe('期間を月ごとに分ける', () => {
    it('重なりも隙間も無く、端は元の期間のまま', () => {
        const start = new Date(2025, 10, 20, 9, 0, 0, 0).getTime()
        const end = new Date(2026, 1, 3, 23, 59, 59, 999).getTime()
        const chunks = split_period_by_month(start, end)
        expect(chunks).toHaveLength(4)
        expect(chunks[0].start).toBe(start)
        expect(chunks[3].end).toBe(end)
        for (let i = 1; i < chunks.length; i++) {
            expect(chunks[i].start).toBe(chunks[i - 1].end + 1)
        }
    })

    it('開始が終了より後なら空', () => {
        expect(split_period_by_month(10, 5)).toEqual([])
    })
})

describe('色', () => {
    it('濃さは平方根。突出した1か所があっても、ほかの場所が見える', () => {
        expect(heatmap_intensity(100, 100)).toBe(1)
        expect(heatmap_intensity(4, 100)).toBeCloseTo(0.2)
        expect(heatmap_intensity(1, 0)).toBe(0)
    })

    // 地図の背景と反対の明るさにしないと、いちばん多い場所が背景に紛れる
    it('多いほど、明るい地図では暗く、暗い地図では明るい', () => {
        const brightness = (intensity: number, is_dark: boolean) => heatmap_color(intensity, is_dark).reduce((a, b) => a + b, 0)
        expect(brightness(1, false)).toBeLessThan(brightness(0, false))
        expect(brightness(1, true)).toBeGreaterThan(brightness(0, true))
    })

    it('何も無い所は透明', () => {
        expect(build_heatmap_palette(false)[3]).toBe(0)
        expect(build_heatmap_palette(false)[255 * 4 + 3]).toBeGreaterThan(150)
    })

    it('円の大きさは、引いた地図でも寄った地図でも決まった範囲に収まる', () => {
        expect(heatmap_radius_px(3, 35)).toBe(12)
        expect(heatmap_radius_px(21, 35)).toBe(70)
    })
})

// 全画面ボタンが広げるのは map.getDiv() の中の要素で、map.getDiv() は元の大きさのまま
describe('描く範囲', () => {
    const map_div = document.createElement('div')
    const inner = document.createElement('div')
    const outside = document.createElement('div')
    const panes = document.createElement('div')
    let fullscreen_element: Element | null = null
    let on_idle = () => { }

    function set_size(element: Element, width: number, height: number): void {
        Object.defineProperty(element, 'clientWidth', { configurable: true, value: width })
        Object.defineProperty(element, 'clientHeight', { configurable: true, value: height })
    }

    function canvas_size(): [number, number] {
        const canvas = panes.querySelector('canvas')!
        return [canvas.width, canvas.height]
    }

    /** 全画面の要素を変えて、地図が落ち着いたときの描き直しまで行う */
    function change_fullscreen(element: Element | null): void {
        fullscreen_element = element
        on_idle()
    }

    beforeEach(() => {
        map_div.append(inner)
        document.body.append(map_div, outside)
        set_size(map_div, 400, 600)
        set_size(inner, 1600, 900)
        set_size(outside, 1600, 900)
        fullscreen_element = null
        Object.defineProperty(document, 'fullscreenElement', { configurable: true, get: () => fullscreen_element })
        vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
            createRadialGradient: () => ({ addColorStop: () => { } }),
            fillRect: () => { },
            drawImage: () => { },
            getImageData: () => ({ data: new Uint8ClampedArray(4) }),
            putImageData: () => { },
        } as unknown as CanvasRenderingContext2D)

        class OverlayView {
            onAdd(): void { }
            draw(): void { }
            getPanes() { return { overlayLayer: panes } }
            getProjection() { return { fromLatLngToDivPixel: () => ({ x: 0, y: 0 }) } }
            setMap(): void {
                this.onAdd()
                this.draw()
            }
        }
        const map = {
            getDiv: () => map_div,
            getCenter: () => ({ lat: () => PLACE_A.lat, lng: () => PLACE_A.lng }),
            getZoom: () => 11,
            addListener: (_name: string, listener: () => void) => {
                on_idle = listener
                return { remove: () => { } }
            },
        }
        create_heatmap_overlay(
            { OverlayView, LatLng: class { } } as unknown as typeof google.maps,
            map as unknown as google.maps.Map,
            [{ ...PLACE_A, count: 1 }],
            false,
        )
    })

    afterEach(() => {
        vi.restoreAllMocks()
        Reflect.deleteProperty(document, 'fullscreenElement')
        panes.replaceChildren()
        map_div.remove()
        outside.remove()
    })

    it('見えている地図の1.5倍の大きさに描く', () => {
        expect(canvas_size()).toEqual([600, 900])
    })

    it('地図を全画面にすると画面全体に描き、終えると元の大きさに戻る', () => {
        change_fullscreen(inner)
        expect(canvas_size()).toEqual([2400, 1350])
        change_fullscreen(null)
        expect(canvas_size()).toEqual([600, 900])
    })

    it('地図と関係ない要素の全画面では変わらない', () => {
        change_fullscreen(outside)
        expect(canvas_size()).toEqual([600, 900])
    })
})
