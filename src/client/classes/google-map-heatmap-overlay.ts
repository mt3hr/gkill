'use strict'

import { heatmap_intensity, GPS_HEATMAP_CELL_METERS, type GPSHeatmapCell } from '@/classes/gps-heatmap'

/**
 * Google Maps の上へヒートマップを描く。
 *
 * Google Maps のヒートマップ機能（visualization の HeatmapLayer）は提供が終わったので使わない。
 * `OverlayView` に canvas を1枚置いて自分で描く（ADR-0426）。
 */
export interface HeatmapOverlay {
    remove(): void
}

type RGB = [number, number, number]

// 回数が多いほど、背景の地図から目立つ色にする。暗い地図では明るいほうが目立つので向きが逆
const LIGHT_COLORS: Array<RGB> = [[255, 183, 77], [230, 74, 25], [127, 0, 0]]
const DARK_COLORS: Array<RGB> = [[142, 60, 160], [239, 95, 70], [255, 224, 102]]

// 1回だけの場所も見えるように、濃さはこの値から始める
const MIN_VALUE = 0.25
const MAX_ALPHA = 0.8
const SPRITE_LEVELS = 32
// 地図を少し動かしただけで端が欠けないように、見えている範囲より広く描く
const MARGIN_RATIO = 0.25

/** 濃さ（0=いちばん少ない〜1=いちばん多い）の色 */
export function heatmap_color(intensity: number, is_dark: boolean): RGB {
    const colors = is_dark ? DARK_COLORS : LIGHT_COLORS
    const position = Math.min(1, Math.max(0, intensity)) * (colors.length - 1)
    const index = Math.min(colors.length - 2, Math.floor(position))
    const rate = position - index
    return [0, 1, 2].map(i => Math.round(colors[index][i] + (colors[index + 1][i] - colors[index][i]) * rate)) as RGB
}

/** 凡例の帯（CSS の linear-gradient）。地図に描く色と同じ関数から作る */
export function heatmap_legend_gradient(is_dark: boolean): string {
    const stops = [0, 0.25, 0.5, 0.75, 1].map(intensity => `rgb(${heatmap_color(intensity, is_dark).join(',')})`)
    return `linear-gradient(to right, ${stops.join(',')})`
}

/** 灰色の濃さ（0〜255）→ 色と透明度の表 */
export function build_heatmap_palette(is_dark: boolean): Uint8ClampedArray {
    const palette = new Uint8ClampedArray(256 * 4)
    for (let i = 0; i < 256; i++) {
        const value = i / 255
        const [r, g, b] = heatmap_color((value - MIN_VALUE) / (1 - MIN_VALUE), is_dark)
        palette[i * 4] = r
        palette[i * 4 + 1] = g
        palette[i * 4 + 2] = b
        // 1か所ぶんの円の縁へ向かって透明にする
        palette[i * 4 + 3] = Math.round(255 * MAX_ALPHA * Math.min(1, value / MIN_VALUE))
    }
    return palette
}

/** いまの拡大率での円の半径（px）。引いた地図でも点が消えず、寄った地図でも画面を覆わない大きさにする */
export function heatmap_radius_px(zoom: number, lat: number): number {
    const meters_per_px = 156543.03392 * Math.max(0.01, Math.cos(lat * Math.PI / 180)) / Math.pow(2, zoom)
    return Math.min(70, Math.max(12, GPS_HEATMAP_CELL_METERS / meters_per_px))
}

/**
 * 地図が実際に見えている要素。
 *
 * 全画面ボタンが広げるのは `map.getDiv()` ではなく、その中の要素。`map.getDiv()` は元の大きさのままなので、
 * その大きさで描くと、全画面のときにヒートマップが途中で切れる。
 */
function visible_map_element(map_div: HTMLElement): Element {
    const fullscreen_element = document.fullscreenElement
    return fullscreen_element && map_div.contains(fullscreen_element) ? fullscreen_element : map_div
}

function build_sprites(radius: number): Array<HTMLCanvasElement> {
    const sprites = new Array<HTMLCanvasElement>()
    for (let level = 0; level <= SPRITE_LEVELS; level++) {
        const value = MIN_VALUE + (1 - MIN_VALUE) * level / SPRITE_LEVELS
        const canvas = document.createElement('canvas')
        canvas.width = canvas.height = Math.ceil(radius) * 2
        const context = canvas.getContext('2d')
        if (context) {
            const center = canvas.width / 2
            const gradient = context.createRadialGradient(center, center, 0, center, center, center)
            const gray = (v: number) => `rgb(${[0, 1, 2].map(() => Math.round(255 * v)).join(',')})`
            gradient.addColorStop(0, gray(value))
            gradient.addColorStop(0.35, gray(value * 0.9))
            gradient.addColorStop(1, gray(0))
            context.fillStyle = gradient
            context.fillRect(0, 0, canvas.width, canvas.height)
        }
        sprites.push(canvas)
    }
    return sprites
}

/** 地図の上に描く。返した `remove()` を呼ぶまで残る */
export function create_heatmap_overlay(
    api: typeof google.maps,
    map: google.maps.Map,
    cells: ReadonlyArray<GPSHeatmapCell>,
    is_dark: boolean,
): HeatmapOverlay {
    const max_count = cells.reduce((max, cell) => Math.max(max, cell.count), 0)
    const palette = build_heatmap_palette(is_dark)

    // google.maps は実行時に読み込まれるので、継承はここで（読み込んだ後に）書く
    class HeatmapCanvasOverlay extends api.OverlayView {
        private readonly canvas = document.createElement('canvas')
        private idle_listener: google.maps.MapsEventListener | null = null

        onAdd(): void {
            this.canvas.className = 'gps_heatmap_canvas'
            this.canvas.style.position = 'absolute'
            this.canvas.style.pointerEvents = 'none'
            this.getPanes()?.overlayLayer.appendChild(this.canvas)
            // 拡大・縮小では draw が呼ばれるが、動かしただけでは呼ばれない
            this.idle_listener = map.addListener('idle', () => this.draw())
        }

        onRemove(): void {
            this.idle_listener?.remove()
            this.idle_listener = null
            this.canvas.remove()
        }

        draw(): void {
            const projection = this.getProjection() as google.maps.MapCanvasProjection | undefined
            const center = map.getCenter()
            const zoom = map.getZoom()
            const center_px = center && projection?.fromLatLngToDivPixel(center)
            const context = this.canvas.getContext('2d', { willReadFrequently: true })
            if (!projection || !center || !center_px || zoom === undefined || !context) {
                return
            }
            const visible_element = visible_map_element(map.getDiv())
            const width = Math.ceil(visible_element.clientWidth * (1 + MARGIN_RATIO * 2))
            const height = Math.ceil(visible_element.clientHeight * (1 + MARGIN_RATIO * 2))
            if (width === 0 || height === 0) {
                return
            }
            const left = Math.round(center_px.x - width / 2)
            const top = Math.round(center_px.y - height / 2)
            this.canvas.style.left = `${left}px`
            this.canvas.style.top = `${top}px`
            this.canvas.width = width
            this.canvas.height = height

            // 重なった円は足さずに、濃いほうを採る（lighten）。足すと、引いた地図では
            // 1回ずつの場所が集まっただけの所が、何度も行った場所と同じ色になる
            context.fillStyle = '#000'
            context.fillRect(0, 0, width, height)
            context.globalCompositeOperation = 'lighten'
            const radius = heatmap_radius_px(zoom, center.lat())
            const sprites = build_sprites(radius)
            for (let i = 0; i < cells.length; i++) {
                const position = projection.fromLatLngToDivPixel(new api.LatLng(cells[i].lat, cells[i].lng))
                if (!position) {
                    continue
                }
                const x = position.x - left
                const y = position.y - top
                if (x < -radius || y < -radius || x > width + radius || y > height + radius) {
                    continue
                }
                const sprite = sprites[Math.round(heatmap_intensity(cells[i].count, max_count) * SPRITE_LEVELS)]
                context.drawImage(sprite, Math.round(x - sprite.width / 2), Math.round(y - sprite.height / 2))
            }
            context.globalCompositeOperation = 'source-over'

            const image = context.getImageData(0, 0, width, height)
            const data = image.data
            for (let i = 0; i < data.length; i += 4) {
                const color = data[i] * 4
                data[i] = palette[color]
                data[i + 1] = palette[color + 1]
                data[i + 2] = palette[color + 2]
                data[i + 3] = palette[color + 3]
            }
            context.putImageData(image, 0, 0)
        }
    }

    const overlay = new HeatmapCanvasOverlay()
    overlay.setMap(map)
    return { remove: () => overlay.setMap(null) }
}
