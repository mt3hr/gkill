package semantic

import "math"

// multiplyBlockFloats は、multiply が x を一度に何個ぶん相手にするかの目安。
// CPU がすぐ取り出せる場所（2次キャッシュ。小さい PC で 256KB）に収まる大きさにする。
const multiplyBlockFloats = 32 << 10

// multiply は x（rows 行 × in 列）に w（out 行 × in 列）を掛け、y（rows 行 × out 列）へ書く。
// out は4の倍数（loadConfig が確かめる）。計算のほとんどはここ。
//
// w は数 MB あって CPU のキャッシュに入らない。x の行ごとに w の全部を読み直すと、同時に何本も計算したとき
// メモリの取り合いになって伸びないので、x を何十行かずつまとめて、w の4行ずつを順に掛ける。
func multiply(y, x, w []float32, rows, in, out int) {
	blockRows := max(2, multiplyBlockFloats/in&^1)
	sums := [8]float32{}
	for from := 0; from < rows; from += blockRows {
		to := min(from+blockRows, rows)
		for o := 0; o+4 <= out; o += 4 {
			w4 := w[o*in : (o+4)*in]
			for t := from; t < to; t += 2 {
				u := min(t+1, to-1) // 行が奇数なら、最後の行は同じ行を2つ渡す
				dots2x4(&sums, x[t*in:(t+1)*in], x[u*in:(u+1)*in], w4)
				copy(y[t*out+o:t*out+o+4], sums[:4])
				copy(y[u*out+o:u*out+o+4], sums[4:])
			}
		}
	}
}

// dots2x4 は xa・xb と、w4（4行ぶん）の各行との内積を sums へ書く（前の4つが xa、後の4つが xb）。
func dots2x4(sums *[8]float32, xa, xb, w4 []float32) {
	in := len(xa)
	n := in &^ 7
	if !hasDots2x4SIMD || n == 0 {
		dots2x4Generic(sums, xa, xb, w4)
		return
	}
	_, _ = xb[in-1], w4[4*in-1] // ここから先は範囲を確かめない命令なので、足りなければここで止める
	dots2x4SIMD(sums, &xa[0], &xb[0], &w4[0], in, n)
	for i := n; i < in; i++ {
		for k := range 4 {
			sums[k] += xa[i] * w4[k*in+i]
			sums[4+k] += xb[i] * w4[k*in+i]
		}
	}
}

func dots2x4Generic(sums *[8]float32, xa, xb, w4 []float32) {
	in := len(xa)
	// 長さを xa に揃えておくと、内側のループの範囲検査が消える
	xb = xb[:len(xa)]
	w0, w1 := w4[:in][:len(xa)], w4[in : 2*in][:len(xa)]
	w2, w3 := w4[2*in : 3*in][:len(xa)], w4[3*in : 4*in][:len(xa)]
	var a0, a1, a2, a3, b0, b1, b2, b3 float32
	for i, va := range xa {
		vb := xb[i]
		k0, k1, k2, k3 := w0[i], w1[i], w2[i], w3[i]
		a0 += va * k0
		b0 += vb * k0
		a1 += va * k1
		b1 += vb * k1
		a2 += va * k2
		b2 += vb * k2
		a3 += va * k3
		b3 += vb * k3
	}
	*sums = [8]float32{a0, a1, a2, a3, b0, b1, b2, b3}
}

// Dot は内積。長さ1に揃えたベクトルどうしなら、近さ（コサイン類似度）になる。
func Dot(a, b []float32) float32 {
	b = b[:len(a)]
	var s0, s1, s2, s3 float32
	i := 0
	for ; i+4 <= len(a); i += 4 {
		x, y := a[i:i+4:i+4], b[i:i+4:i+4]
		s0 += x[0] * y[0]
		s1 += x[1] * y[1]
		s2 += x[2] * y[2]
		s3 += x[3] * y[3]
	}
	for ; i < len(a); i++ {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

// layerNorm は src を行ごとに平均0・分散1へ揃え、weight を掛けて dst へ書く（dst と src は同じでよい）。
func layerNorm(dst, src, weight []float32, epsilon float64) {
	dim := len(weight)
	for t := 0; t < len(src); t += dim {
		x, y := src[t:t+dim], dst[t:t+dim]
		mean, variance := 0.0, 0.0
		for _, v := range x {
			mean += float64(v)
		}
		mean /= float64(dim)
		for _, v := range x {
			d := float64(v) - mean
			variance += d * d
		}
		scale := 1 / math.Sqrt(variance/float64(dim)+epsilon)
		for i, v := range x {
			y[i] = float32((float64(v)-mean)*scale) * weight[i]
		}
	}
}

const (
	geluTableRange = 8
	geluTableSteps = 1024
)

// geluTable は GELU の値の表。式（erf）のまま計算すると、ここが全体の何割かを占める。
var geluTable = func() []float32 {
	table := make([]float32, 2*geluTableRange*geluTableSteps+2)
	for i := range table {
		x := float64(i)/geluTableSteps - geluTableRange
		table[i] = float32(0.5 * x * (1 + math.Erf(x/math.Sqrt2)))
	}
	return table
}()

func gelu(x float32) float32 {
	if x >= geluTableRange {
		return x
	}
	if !(x > -geluTableRange) { // NaN もここへ落とす（表の外を読まない）
		return 0
	}
	p := (x + geluTableRange) * geluTableSteps
	i := int(p)
	return geluTable[i] + (geluTable[i+1]-geluTable[i])*(p-float32(i))
}

// MultiplyVectors は x（rows 本）と w（out 本）の全部の組の内積を y（rows 行 × out 列）へ書く。どちらも長さ dim。
// モデルの計算と同じ命令を使うので、Dot を並べるより何倍も速い（概念の分類で使う）。
func MultiplyVectors(y, x, w []float32, rows, dim, out int) {
	whole := out &^ 3
	if whole == out {
		multiply(y, x, w, rows, dim, out)
		return
	}
	if whole != 0 {
		part := make([]float32, rows*whole)
		multiply(part, x, w[:whole*dim], rows, dim, whole)
		for row := range rows {
			copy(y[row*out:], part[row*whole:(row+1)*whole])
		}
	}
	for row := range rows {
		for o := whole; o < out; o++ {
			y[row*out+o] = Dot(x[row*dim:(row+1)*dim], w[o*dim:(o+1)*dim])
		}
	}
}
