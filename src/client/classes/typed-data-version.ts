'use strict'

// 循環 import を避けるため、このファイルからは何も import しない（データクラスと出力 HTML の両方から使う）

function to_second(time: Date): number {
    return Math.floor(time.getTime() / 1000)
}

/**
 * 記録の中身の全バージョンから、その記録の行に合う1つを選ぶ。
 *
 * 更新日時が秒単位で同じもの（保存は秒単位）を選び、無ければ最新のものにする。1つも無ければ null。
 */
export function pick_typed_data_version<T extends { update_time: Date }>(
    versions: ReadonlyArray<T>, update_time: Date,
): T | null {
    let matched: T | null = null
    let latest: T | null = null
    for (const version of versions) {
        if (to_second(version.update_time) === to_second(update_time)) {
            matched = version
        }
        if (latest === null || version.update_time > latest.update_time) {
            latest = version
        }
    }
    return matched ?? latest
}
