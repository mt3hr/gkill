package semantic

import "golang.org/x/sys/cpu"

// hasDots2x4SIMD は、8個ずつまとめて掛けて足す命令（AVX2 と FMA）がこの CPU にあるか。
// 無い CPU（古い PC や一部の仮想マシン）では dots2x4Generic を使う。
var hasDots2x4SIMD = cpu.X86.HasAVX2 && cpu.X86.HasFMA

// dots2x4SIMD は dots2x4Generic と同じ計算をする。n は8の倍数で、0 より大きいこと（matrix_amd64.s）。
//
//go:noescape
func dots2x4SIMD(sums *[8]float32, xa, xb, w *float32, stride, n int)
