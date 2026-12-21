package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill.wear.watch.presentation.screens

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** 気分記録の星の輪郭。枠からはみ出すと、確認画面で星が切れて見える（以前は下側が切れていた）。 */
class StarOutlineTest {
    private val size = 48f
    private val points = starOutline(size)

    @Test
    fun allPointsAreInsideTheBox() {
        assertEquals(10, points.size)
        points.forEach { point ->
            assertTrue("x=${point.x}", point.x > 0f && point.x < size)
            assertTrue("y=${point.y}", point.y > 0f && point.y < size)
        }
    }

    @Test
    fun outlineIsCenteredInBothDirections() {
        assertEquals(size, points.minOf { it.x } + points.maxOf { it.x }, 0.01f)
        assertEquals(size, points.minOf { it.y } + points.maxOf { it.y }, 0.01f)
    }

    @Test
    fun firstPointIsTheTopOnTheCenterLine() {
        // 半分の星は枠の中央で切るので、上の頂点が中央線からずれると左右の半分の大きさが変わる
        assertEquals(size / 2, points.first().x, 0.01f)
        assertEquals(points.minOf { it.y }, points.first().y, 0f)
    }
}
