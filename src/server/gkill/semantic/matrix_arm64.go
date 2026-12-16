package semantic

// hasDots2x4SIMD は、4個ずつまとめて掛けて足す命令（NEON）があるか。Go が動く arm64 には必ずある。
const hasDots2x4SIMD = true

// dots2x4SIMD は dots2x4Generic と同じ計算をする。n は8の倍数で、0 より大きいこと（matrix_arm64.s）。
//
//go:noescape
func dots2x4SIMD(sums *[8]float32, xa, xb, w *float32, stride, n int)
