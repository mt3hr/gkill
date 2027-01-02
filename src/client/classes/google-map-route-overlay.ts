'use strict'

export const ROUTE_COLOR = '#ff4d4d'
export const ROUTE_WEIGHT = 4

type Position = { lat: number, lng: number }

/**
 * Google Maps の上へ、何本にも分かれた経路を描く。返した `remove()` を呼ぶまで残る。
 *
 * 時間帯で絞ると線は日ごとに分かれて数千本になりうるので、線の部品（Polyline）を1本ずつ並べず、
 * 1つの図形にまとめて渡す。1点だけの所は線にならず何も見えないので、小さな丸にする。
 */
export function create_route_overlay(
    api: typeof google.maps,
    map: google.maps.Map,
    lines: ReadonlyArray<ReadonlyArray<Position>>,
): { remove(): void } {
    const layer = new api.Data({ map })
    layer.setStyle({
        clickable: false,
        strokeColor: ROUTE_COLOR,
        strokeOpacity: 1.0,
        strokeWeight: ROUTE_WEIGHT,
        icon: {
            path: api.SymbolPath.CIRCLE, scale: ROUTE_WEIGHT,
            fillColor: ROUTE_COLOR, fillOpacity: 1.0, strokeWeight: 0,
        },
    })
    const long_lines = lines.filter(line => line.length > 1)
    if (long_lines.length !== 0) {
        layer.add({ geometry: new api.Data.MultiLineString(long_lines.map(line => [...line])) })
    }
    const single_points = lines.filter(line => line.length === 1).map(line => line[0])
    if (single_points.length !== 0) {
        layer.add({ geometry: new api.Data.MultiPoint(single_points) })
    }
    return { remove: () => layer.setMap(null) }
}
