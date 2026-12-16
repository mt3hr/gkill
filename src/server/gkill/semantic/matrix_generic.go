//go:build !amd64 && !arm64

package semantic

// まとめて計算する命令を用意していない環境（32ビットの ARM など）。遅いが、結果は同じ。
const hasDots2x4SIMD = false

func dots2x4SIMD(sums *[8]float32, xa, xb, w *float32, stride, n int) {
	panic("dots2x4SIMD is not implemented on this architecture")
}
