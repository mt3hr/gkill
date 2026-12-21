package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill.wear.watch.presentation.screens

import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

/** 星の輪郭の頂点。単位は px で、左上が原点。 */
internal data class StarPoint(val x: Float, val y: Float)

/** 外側の頂点までの距離に対する、内側の頂点までの距離の割合（正五角形の対角線が作る星の形）。 */
private const val INNER_RADIUS_RATIO = 0.381966

/** 星の幅を、入れる正方形の1辺のどれだけにするか。残りは隣の星とのすき間になる。 */
private const val WIDTH_RATIO = 0.9

/**
 * 1辺 [size] の正方形の中央に収まる、上向きの星の頂点10個を返す。
 *
 * 文字の「★」で描くと、文字の行の高さが枠を超えて星の下側が切れる
 * （行の高さは端末のフォントで変わる）。頂点から描けばフォントに左右されない。
 */
internal fun starOutline(size: Float): List<StarPoint> {
    val outerRadius = size * WIDTH_RATIO / (2 * sin(2 * PI / 5))
    // 中心から上の頂点までと下の2頂点までの長さが違うので、上下の余白が同じになるように中心を下げる
    val height = outerRadius * (1 + cos(PI / 5))
    val centerX = size / 2.0
    val centerY = (size - height) / 2 + outerRadius
    return List(10) { i ->
        val radius = if (i % 2 == 0) outerRadius else outerRadius * INNER_RADIUS_RATIO
        val angle = PI * i / 5 - PI / 2
        StarPoint(
            x = (centerX + radius * cos(angle)).toFloat(),
            y = (centerY + radius * sin(angle)).toFloat()
        )
    }
}
