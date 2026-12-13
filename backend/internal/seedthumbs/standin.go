package seedthumbs

import (
	"crypto/sha256"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// 替身封面：按真实封面的统计造的抽象图。评界面风格时要看一面封面墙，但 AI 和自动化都不该去看
// 真实封面，就拿它顶替。只有色块、细线和示意的「假字」，没有任何人物。
// 下面的数字是 2026-12-13 对爬虫落在 crawler/data/ 下的 140 张封面量的聚合统计（只出数字，没有看图）。
// 样本只来自一家商店，接第二家时值得复量：
//   - 尺寸 560×420，140 张里 124 张是这个比例
//   - 单张的平均亮度：一成在 0.52 以下，中位 0.66，一成在 0.81 以上
//   - 彩色像素（饱和度 0.15 以上）占一张的一半多，中位 0.59；彩色像素的饱和度中位 0.31，是淡彩不是浓彩
//   - 彩色的色系：红粉 61%、蓝 17%、品红 9%、橙 6%、紫 4%。按单张的主色系算，红粉占 71%
//   - 暗像素（亮度 0.35 以下）在上下两条横带里最多（上 15%、下 16%），中间约 9% 到 11%：标题和标记在两头
//   - 亮度按五行看，中间一行最亮，第二行和末行最暗；饱和的重心在正中，单张的离散是 0.10
//   - 四边和内部一样带色（边框亮度 0.65、饱和度 0.24）：满版，没有白边。纯白只占 12.6%
//   - 疏密（相邻 5 像素见方的亮度差的平均）中位 0.07：插画里的线条和细节很多。
//     这一项替身只做到一半左右：真实的疏密几乎每个角落都有结构，抽象的色块堆不出来，
//     靠加噪声硬凑会让画面发脏。所以替身看着比真实封面干净一些，最后还得拿真实封面过一眼
//
// 生成出来的统计由 standin_test.go 对照上面这些数字卡着。

const (
	standInWidth  = 560
	standInHeight = 420
)

// StandIn 按 key 生成一张确定性的替身封面：同一个 key 每次生成的字节都一样，重跑不换图。
// 版式和配色都由 key 决定，不同的 key 看得出区别，页面上才发现得了图对错了位置。
func StandIn(key string) ([]byte, error) {
	return encode(key, paintStandIn(key))
}

// 色相的单位都是「圈」，0 到 1，直接交给 hslf
type hueSpan struct{ from, to float64 }

var (
	// 五个色系各自的色相区间：红粉、蓝、品红、橙、紫
	hueSpans = []hueSpan{
		{330.0 / 360, 390.0 / 360},
		{200.0 / 360, 250.0 / 360},
		{300.0 / 360, 330.0 / 360},
		{25.0 / 360, 50.0 / 360},
		{270.0 / 360, 300.0 / 360},
	}
	// 单张封面的主色系：红粉 71%、蓝 13%、品红 9%、橙 5%、紫 2%
	mainHueWeights = []float64{71, 13, 9, 5, 2}
	// 一张封面里所有彩色的色系：红粉 61%、蓝 17%、品红 9%、橙 6%、紫 4%
	mixHueWeights = []float64{61, 17, 9, 6, 4}
)

// 亮度按五行看的相对值，从上到下：中间一行最亮，第二行和末行最暗
var rowLuma = [5]float64{1.05, 0.945, 1.11, 0.975, 0.915}

// layer 是盖在画面上的一层形状。sd 给出带符号的距离（像素，形状里面是负数），离边缘 feather 像素之内渐变。
// bounds 是它影响到的范围，落在外面的采样点不用算距离
type layer struct {
	sd      func(x, y float64) float64
	feather float64
	rgb     [3]float64
	opacity float64
	x0, y0  float64
	x1, y1  float64
}

func paintStandIn(key string) *image.RGBA {
	const w, h = standInWidth, standInHeight
	r := newRNG(key)

	// 这一张的平均亮度，照单张的分位取，再压低一些：发白的、高光和颗粒会把平均值抬回去
	base := [...]float64{0.46, 0.53, 0.60, 0.67, 0.82, 0.90}[r.pick([]float64{10, 15, 25, 25, 15, 10})]
	mainHue := r.hue(mainHueWeights)
	// 底色是满版的淡彩：四边和内部一样带色
	bgSat := r.between(0.26, 0.36)
	grainSeed := uint64(r.next() * (1 << 53))
	// 饱和的重心在正中，单张的离散是 0.10（均匀分布的离散是区间的 0.29，所以取正负 0.2）
	cx := (0.5 + r.between(-0.2, 0.2)) * w
	cy := (0.51 + r.between(-0.2, 0.2)) * h

	layers := make([]layer, 0, 48)

	// 中间一块发白的垫底
	for range 1 + r.pick([]float64{50, 50}) {
		layers = append(layers, blob(r,
			hslf(mainHue, r.between(0.04, 0.09), math.Min(0.93, base+0.24)),
			cx+w*r.between(-0.06, 0.06), cy+h*r.between(-0.06, 0.06),
			w*r.between(0.26, 0.38), h*r.between(0.30, 0.46),
			r.between(0.84, 0.94), r.between(45, 75)))
	}

	// 主体：四到六枚色块，围着重心摆，大多跟着这一张的主色系走。最后画的两枚压暗、饱和度给足
	// （暗了又不饱和就是脏棕色），压在最上面不被盖住，给画面中间补深色
	count := 4 + r.pick([]float64{30, 30, 20, 20})
	for i := range count {
		light := math.Max(0.2, math.Min(0.92, base+r.between(-0.16, 0.10)))
		// 饱和度偏低的一头多：彩色像素的饱和度中位 0.31
		sat := 0.32 + 0.18*r.next()*r.next()
		rx := w * r.between(0.08, 0.21)
		if i >= count-2 {
			light = r.between(0.20, 0.30)
			sat = r.between(0.45, 0.65)
			rx = w * r.between(0.08, 0.14)
		}
		ry := rx * r.between(0.6, 1.05) * float64(h) / float64(w)
		bx, by := cx+w*r.between(-0.16, 0.16), cy+h*r.between(-0.16, 0.16)
		hue := r.shapeHue(mainHue)
		layers = append(layers, blob(r, hslf(hue, sat, light), bx, by, rx, ry, r.between(0.7, 0.95), r.between(15, 40)))
		// 先画的几枚多半铺一层排线：插画里的阴影和纹理，比加噪声像样
		if i < count-2 && r.next() < 0.7 {
			layers = append(layers, hatch(r, bx, by, rx*0.85, ry*0.85, hslf(hue, sat, math.Max(0.08, light-0.16))))
		}
	}

	// 一两枚近白的高光
	for range 1 + r.pick([]float64{60, 40}) {
		layers = append(layers, blob(r,
			hslf(mainHue, 0.06, 0.94),
			cx+w*r.between(-0.12, 0.12), cy+h*r.between(-0.12, 0.12),
			w*r.between(0.04, 0.09), w*r.between(0.04, 0.09)*float64(h)/float64(w),
			r.between(0.55, 0.8), r.between(18, 32)))
	}

	// 七成半的封面在主体旁边有一大片发白的（浅色的衣物、背景）：彩色像素只占一半多，靠它压下来
	if r.next() < 0.75 {
		dir := r.between(0, 2*math.Pi)
		dist := w * r.between(0.12, 0.28)
		layers = append(layers, blob(r,
			hslf(mainHue, 0.05, math.Min(0.94, base+0.26)),
			cx+math.Cos(dir)*dist, cy+math.Sin(dir)*dist*float64(h)/float64(w),
			w*r.between(0.16, 0.28), h*r.between(0.20, 0.34),
			r.between(0.5, 0.7), r.between(35, 60)))
	}

	// 一成多的封面底下压着一条深色的前景，末行因此最暗
	if r.next() < 0.06 {
		layers = append(layers, band(h*r.between(0.86, 0.92), h+60, w, r.between(30, 50),
			hslf(mainHue, r.between(0.3, 0.45), r.between(0.18, 0.26)), 0.88))
	}

	// 线稿味：二十来条弯的细线，多半是深色的，绕着主体弯。真实封面中间那几条横带的暗像素主要是线条。
	// 画的是弧：以主体附近的某点为心，隔着一段半径绕一段，像发丝和衣褶的走向。
	// 随机折线试过，看着是一团枯枝；横跨整张的直线也试过，像划痕
	for range 20 + r.pick([]float64{40, 35, 25}) {
		ink := hslf(mainHue, 0.3, r.between(0.12, 0.22))
		if r.next() < 0.3 {
			ink = hslf(mainHue, 0.05, 0.96)
		}
		// 弧心往重心附近收：两个均匀分布取平均，中间密两头疏
		ax := cx + w*(r.next()+r.next()-1)*0.14
		ay := cy + h*(r.next()+r.next()-1)*0.14
		rx := r.between(18, 90)
		ry := rx * float64(h) / float64(w)
		angle := r.between(0, 2*math.Pi)
		sweep := r.between(0.7, 2.2)
		if r.next() < 0.5 {
			sweep = -sweep
		}
		width := r.between(1.4, 3)
		// 五段弦拼成这条弧
		x, y := ax+math.Cos(angle)*rx, ay+math.Sin(angle)*ry
		for range 5 {
			angle += sweep / 5
			nx, ny := ax+math.Cos(angle)*rx, ay+math.Sin(angle)*ry
			layers = append(layers, stroke(x, y, nx, ny, width, ink))
			x, y = nx, ny
		}
	}

	// 主体里散着的碎点，有深有浅：插画里的细节和光斑
	for range 10 + r.pick([]float64{40, 35, 25}) {
		hue := r.shapeHue(mainHue)
		light := r.next() < 0.5
		tone := hslf(hue, 0.35, r.between(0.2, 0.3))
		if light {
			tone = hslf(hue, 0.25, math.Min(0.95, base+0.3))
		}
		x, y := cx+w*r.between(-0.2, 0.2), cy+h*r.between(-0.2, 0.2)
		layers = append(layers, stroke(x, y, x, y+0.01, r.between(3, 9), tone))
	}

	// 几粒高饱和的小点，散在整张上。长度不超过粗细的三倍，再长就成了棍子
	for range 2 + r.pick([]float64{45, 35, 20}) {
		x, y := w*r.between(0.05, 0.95), h*r.between(0.05, 0.95)
		radius := r.between(3, 9)
		length, dir := radius*r.between(0, 3), r.between(0, 2*math.Pi)
		layers = append(layers, stroke(x, y, x+math.Cos(dir)*length, y+math.Sin(dir)*length, radius,
			hslf(r.shapeHue(mainHue), r.between(0.4, 0.6), r.between(0.6, 0.8))))
	}

	// 标题和标记：标题在上头的多一些（约三分之二），标记和一行小字摆在另一头。
	// 四分之一是白字描深边，其余是深色字。两头暗像素多，主要靠它们
	titleHeight := h * r.between(0.10, 0.14)
	inset := h * r.between(0.04, 0.06)
	titleTop, markTop := inset, h-titleHeight*0.6-inset
	if r.next() < 0.35 {
		titleTop, markTop = h-titleHeight-inset, inset
	}
	darkInk := hslf(mainHue, 0.35, r.between(0.10, 0.16))
	fill, edge := darkInk, darkInk
	if r.next() < 0.25 {
		fill = hslf(mainHue, 0.05, 0.96)
	}
	layers = append(layers, greek(r, w*r.between(0.05, 0.12), titleTop, titleHeight, 6+r.pick([]float64{40, 30, 20, 10}), fill, edge)...)
	layers = append(layers, greek(r, w*r.between(0.05, 0.12), markTop, titleHeight*0.6, 2+r.pick([]float64{60, 40}), darkInk, darkInk)...)
	small := titleHeight * 0.4
	layers = append(layers, greek(r, w*r.between(0.45, 0.6), markTop+titleHeight*0.6-small, small, 3+r.pick([]float64{40, 35, 25}), darkInk, darkInk)...)

	// 分两拨算。边缘软的色块变化慢，一个像素算一次就够；细线、排线和假字边缘硬，每个采样点都要算。
	// 细节一律压在色块上面，所以先色块后细节，不按添加的先后
	var soft, detail []int
	for i := range layers {
		if layers[i].feather >= 8 {
			soft = append(soft, i)
		} else {
			detail = append(detail, i)
		}
	}
	// 细节的空间索引：画面切成 40 像素的格子，每格记下压到它上面的层，省得每个采样点把全部层过一遍
	const tile = 40
	tw, th := (w+tile-1)/tile, (h+tile-1)/tile
	grid := make([][]int, tw*th)
	for _, i := range detail {
		l := &layers[i]
		for ty := max(int(l.y0/tile), 0); ty <= min(int(l.y1/tile), th-1); ty++ {
			for tx := max(int(l.x0/tile), 0); tx <= min(int(l.x1/tile), tw-1); tx++ {
				grid[ty*tw+tx] = append(grid[ty*tw+tx], i)
			}
		}
	}
	// over 把一摞层按先后压到颜色 c 上
	over := func(c [3]float64, list []int, x, y float64) [3]float64 {
		for _, i := range list {
			l := &layers[i]
			if x < l.x0 || x > l.x1 || y < l.y0 || y > l.y1 {
				continue
			}
			cover := (0.5 - l.sd(x, y)/l.feather) * l.opacity
			if cover <= 0 {
				continue
			}
			if cover > l.opacity {
				cover = l.opacity
			}
			c[0] += (l.rgb[0] - c[0]) * cover
			c[1] += (l.rgb[1] - c[1]) * cover
			c[2] += (l.rgb[2] - c[2]) * cover
		}
		return c
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for py := range h {
		for px := range w {
			light := base * rowProfile((float64(py)+0.5)/h) * colProfile((float64(px)+0.5)/w)
			bg := hslf(mainHue, bgSat, math.Max(0.02, math.Min(0.98, light)))
			painted := over(bg, soft, float64(px)+0.5, float64(py)+0.5)
			here := grid[(py/tile)*tw+px/tile]
			var sum [3]float64
			// 2×2 超采样：细线和假字的边是硬的，靠这个抗锯齿
			for _, o := range [4][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
				c := over(painted, here, float64(px)+o[0], float64(py)+o[1])
				sum[0] += c[0]
				sum[1] += c[1]
				sum[2] += c[2]
			}
			// 细碎的明暗颗粒，整张都有
			g := grainAmp * grain(float64(px), float64(py), grainSeed)
			img.SetRGBA(px, py, color.RGBA{
				R: toByte(sum[0]/4 + g), G: toByte(sum[1]/4 + g), B: toByte(sum[2]/4 + g), A: 255,
			})
		}
	}
	return img
}

// rowProfile 是亮度按高低的起伏：五行各自的中心在 0.1、0.3、0.5、0.7、0.9，行与行之间用余弦过渡
func rowProfile(t float64) float64 {
	pos := (t - 0.1) / 0.2
	if pos <= 0 {
		return rowLuma[0]
	}
	if pos >= 4 {
		return rowLuma[4]
	}
	i := int(pos)
	f := pos - float64(i)
	f = (1 - math.Cos(f*math.Pi)) / 2
	return rowLuma[i] + (rowLuma[i+1]-rowLuma[i])*f
}

// colProfile 是亮度按左右的起伏：右边略暗
func colProfile(t float64) float64 { return 1.02 - 0.06*t }

// blob 是一枚软边的有机色块：椭圆，加上沿角度的两道起伏
func blob(r *rng, rgb [3]float64, cx, cy, rx, ry, opacity, feather float64) layer {
	rot := r.between(0, math.Pi)
	a1, p1 := r.between(0, 0.16), r.between(0, 2*math.Pi)
	a2, p2 := r.between(0, 0.10), r.between(0, 2*math.Pi)
	// cos(kθ)、sin(kθ) 都能只用坐标 u、v 和到圆心的距离 q 写出来，见 sd 里。
	// 先在这里把相位的正弦余弦算好，省得每个采样点都算
	cos, sin := math.Cos(rot), math.Sin(rot)
	c1, s1 := math.Cos(p1), math.Sin(p1)
	c2, s2 := math.Cos(p2), math.Sin(p2)
	reach := math.Max(rx, ry)*(1+a1+a2) + feather
	return layer{
		sd: func(x, y float64) float64 {
			dx, dy := x-cx, y-cy
			u, v := (dx*cos+dy*sin)/rx, (-dx*sin+dy*cos)/ry
			q2 := u*u + v*v
			if q2 < 1e-12 {
				return -math.Min(rx, ry)
			}
			q := math.Sqrt(q2)
			// 起伏是 a1·sin(2θ+p1) + a2·sin(3θ+p2)。不用 atan2 和 sin：
			// sin(2θ) = 2uv/q²，cos(2θ) = (u²−v²)/q²，
			// sin(3θ) = v(3q²−4v²)/q³，cos(3θ) = u(4u²−3q²)/q³
			wobble := a1*((2*u*v)*c1+(u*u-v*v)*s1)/q2 + a2*(v*(3*q2-4*v*v)*c2+u*(4*u*u-3*q2)*s2)/(q2*q)
			return (q - 1 - wobble) * math.Min(rx, ry)
		},
		feather: feather, rgb: rgb, opacity: opacity,
		x0: cx - reach, y0: cy - reach, x1: cx + reach, y1: cy + reach,
	}
}

// hatch 是给一枚色块铺的排线：斜着的一组平行细线，只在椭圆里面出。线和椭圆取交集，就是两个距离取大的
func hatch(r *rng, cx, cy, rx, ry float64, rgb [3]float64) layer {
	angle := r.between(0, math.Pi)
	period := r.between(6, 9)
	half := r.between(0.6, 1)
	cos, sin := math.Cos(angle), math.Sin(angle)
	reach := math.Max(rx, ry) + 2
	return layer{
		sd: func(x, y float64) float64 {
			t := math.Mod((x-cx)*cos+(y-cy)*sin, period)
			line := math.Min(t, period-t) - half
			ellipse := (math.Hypot((x-cx)/rx, (y-cy)/ry) - 1) * math.Min(rx, ry)
			return math.Max(line, ellipse)
		},
		feather: 0.8, rgb: rgb, opacity: 0.55,
		x0: cx - reach, y0: cy - reach, x1: cx + reach, y1: cy + reach,
	}
}

// band 是一条横贯整张的软边横带，从 y0 到 y1（可以超出画面）
func band(y0, y1, w, feather float64, rgb [3]float64, opacity float64) layer {
	return layer{
		sd:      func(_, y float64) float64 { return math.Max(y0-y, y-y1) },
		feather: feather, rgb: rgb, opacity: opacity,
		x0: -1, y0: y0 - feather, x1: w + 1, y1: y1 + feather,
	}
}

// stroke 是一段定粗的线，两头是圆的
func stroke(x0, y0, x1, y1, radius float64, rgb [3]float64) layer {
	if x0 == x1 && y0 == y1 {
		y1 += 0.01
	}
	reach := radius + 2
	return layer{
		sd: func(x, y float64) float64 {
			dx, dy := x1-x0, y1-y0
			t := ((x-x0)*dx + (y-y0)*dy) / (dx*dx + dy*dy)
			t = math.Max(0, math.Min(1, t))
			return math.Hypot(x-(x0+dx*t), y-(y0+dy*t)) - radius
		},
		feather: 1.2, rgb: rgb, opacity: 0.85,
		x0: math.Min(x0, x1) - reach, y0: math.Min(y0, y1) - reach,
		x1: math.Max(x0, x1) + reach, y1: math.Max(y0, y1) + reach,
	}
}

// greek 是示意的假字：封面上有标题和标记，但内容不该出现在这里，就用几根短条顶替。
// 从 (x, y) 起往右排 count 个字，字高 height，每个字由两三根横条或竖条拼成。
// fill 和 edge 不同色就是白字描边：先铺一层放大一圈的 edge 色，再压 fill 色的字；同色就只有一层
func greek(r *rng, x, y, height float64, count int, fill, edge [3]float64) []layer {
	var boxes [][4]float64
	for range count {
		gw := height * r.between(0.78, 1.12)
		for range 2 + r.pick([]float64{40, 60}) {
			thick := height * r.between(0.20, 0.30)
			if r.next() < 0.5 {
				bw := gw * r.between(0.5, 0.85)
				bx, by := x+(gw-bw)*r.next(), y+(height-thick)*r.next()
				boxes = append(boxes, [4]float64{bx, by, bx + bw, by + thick})
			} else {
				bh := height * r.between(0.5, 0.9)
				bx, by := x+(gw-thick)*r.next(), y+(height-bh)*r.next()
				boxes = append(boxes, [4]float64{bx, by, bx + thick, by + bh})
			}
		}
		x += gw + height*r.between(0.14, 0.2)
	}
	if edge != fill {
		return []layer{boxesLayer(boxes, height*0.09, edge), boxesLayer(boxes, 0, fill)}
	}
	return []layer{boxesLayer(boxes, 0, fill)}
}

// boxesLayer 是一组方条合成的一层：落在任何一根里都算在里面。grow 把每根条向外放大的量，给描边用
func boxesLayer(boxes [][4]float64, grow float64, rgb [3]float64) layer {
	x0, y0 := boxes[0][0]-grow, boxes[0][1]-grow
	x1, y1 := boxes[0][2]+grow, boxes[0][3]+grow
	for _, b := range boxes {
		x0, y0 = math.Min(x0, b[0]-grow), math.Min(y0, b[1]-grow)
		x1, y1 = math.Max(x1, b[2]+grow), math.Max(y1, b[3]+grow)
	}
	return layer{
		sd: func(x, y float64) float64 {
			d := math.Inf(1)
			for _, b := range boxes {
				// 里面是负的；外面只按最大的那一头算，边缘渐变够用
				d = math.Min(d, math.Max(math.Max(b[0]-grow-x, x-b[2]-grow), math.Max(b[1]-grow-y, y-b[3]-grow)))
			}
			return d
		},
		feather: 1, rgb: rgb, opacity: 1,
		x0: x0 - 1, y0: y0 - 1, x1: x1 + 1, y1: y1 + 1,
	}
}

func toByte(c float64) uint8 {
	return uint8(math.Max(0, math.Min(1, c))*255 + 0.5)
}

// grainAmp 是颗粒的幅度，按亮度的比例算
const grainAmp = 0.08

// grain 是三层的格子噪声：细格 5 像素、中格 11 像素、粗格 26 像素，取值在正负 1 附近。
// 真实封面的疏密主要来自插画里的细节，抽象的色块没有，拿它顶。粗格给得少：它多了画面发乌
func grain(x, y float64, seed uint64) float64 {
	return 0.5*valueNoise(x/5, y/5, seed) +
		0.5*valueNoise(x/11, y/11, seed^0x9e3779b9) +
		0.25*valueNoise(x/26, y/26, seed^0xc2b2ae3d)
}

// valueNoise 是格子噪声：整数格点上各有一个随机值，格内平滑插值
func valueNoise(x, y float64, seed uint64) float64 {
	i, j := math.Floor(x), math.Floor(y)
	fx, fy := x-i, y-j
	fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
	top := lattice(i, j, seed)*(1-fx) + lattice(i+1, j, seed)*fx
	bottom := lattice(i, j+1, seed)*(1-fx) + lattice(i+1, j+1, seed)*fx
	return top*(1-fy) + bottom*fy
}

// lattice 是格点 (i, j) 上的随机值，在正负 1 之间
func lattice(i, j float64, seed uint64) float64 {
	z := uint64(int64(i))*0x9e3779b97f4a7c15 ^ uint64(int64(j))*0xc2b2ae3d27d4eb4f ^ seed
	return unit(mix(z))*2 - 1
}

// rng 是确定性的小随机数发生器（splitmix64），状态从 key 的哈希来。不用 math/rand 的全局源，
// 也不从 map 的遍历顺序取数：同一个 key 在哪台机器上都要画出同一张图
type rng struct{ state uint64 }

func newRNG(key string) *rng {
	sum := sha256.Sum256([]byte(key))
	return &rng{state: binary.LittleEndian.Uint64(sum[:8])}
}

func (r *rng) next() float64 {
	r.state += 0x9e3779b97f4a7c15
	return unit(mix(r.state))
}

// mix 是 splitmix64 的输出函数：把一个 64 位整数打散
func mix(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// unit 把打散后的 64 位整数映到 0 到 1
func unit(z uint64) float64 { return float64(z>>11) / (1 << 53) }

func (r *rng) between(a, b float64) float64 { return a + (b-a)*r.next() }

// pick 按权重抽一个下标
func (r *rng) pick(weights []float64) int {
	total := 0.0
	for _, weight := range weights {
		total += weight
	}
	x := r.next() * total
	for i, weight := range weights {
		x -= weight
		if x < 0 {
			return i
		}
	}
	return len(weights) - 1
}

// hue 按权重从五个色系里抽一个色相。红粉那一组的区间跨过了 0，取模绕回去
func (r *rng) hue(weights []float64) float64 {
	s := hueSpans[r.pick(weights)]
	return math.Mod(s.from+r.next()*(s.to-s.from), 1)
}

// shapeHue 是一枚色块的色相：多半跟着这一张的主色系偏一点，其余照全部彩色的色系另抽
func (r *rng) shapeHue(main float64) float64 {
	if r.next() < 0.65 {
		// 三个均匀分布相加减 1.5，是个近似的钟形，幅度约 12 度
		return math.Mod(main+(r.next()+r.next()+r.next()-1.5)*(24.0/360)+1, 1)
	}
	return r.hue(mixHueWeights)
}
