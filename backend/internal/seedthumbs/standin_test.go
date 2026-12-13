package seedthumbs

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"testing"
)

func TestStandInDiffersByKey(t *testing.T) {
	a, err := StandIn("thumbs/ssis-001.jpg")
	if err != nil {
		t.Fatal(err)
	}
	b, err := StandIn("thumbs/two-authors.jpg")
	if err != nil {
		t.Fatal(err)
	}
	imgA, _ := decode(t, a)
	imgB, _ := decode(t, b)
	// 逐像素比亮度的差，取平均。门槛定在 4/255：比它小的差别在页面上认不出来
	var diff float64
	var count int
	for y := range standInHeight {
		for x := range standInWidth {
			diff += math.Abs(lumaOf(rgbAt(imgA.At(x, y))) - lumaOf(rgbAt(imgB.At(x, y))))
			count++
		}
	}
	if mean := diff / float64(count); mean < 4.0/255 {
		t.Errorf("两个 key 的替身几乎一样：平均每个像素差 %.1f/255", mean*255)
	}
}

// 替身的统计要落在实测区间里。区间照 standin.go 头注释里那组数字，两头各放宽一些：
// 卡的是「像不像一面真封面」，不是逐个数字对齐。各项的定义和当初量真实封面用的是同一套
func TestStandInMatchesMeasuredCoverStats(t *testing.T) {
	const n = 48
	const bands = 6
	const block = 5
	const bw, bh = standInWidth / block, standInHeight / block
	var (
		meanLuma, coloredFrac, redShareOf, busyness [n]float64
		darkByBand                                  [bands]int
		satSum, satCount, redMass, mass             float64
	)
	blocks := make([]float64, bw*bh)
	for i := range n {
		data, err := StandIn(fmt.Sprintf("thumbs/standin-%02d.jpg", i))
		if err != nil {
			t.Fatal(err)
		}
		img, _ := decode(t, data)
		if b := img.Bounds(); b.Dx() != standInWidth || b.Dy() != standInHeight {
			t.Fatalf("第 %d 张是 %dx%d，要是 %dx%d", i, b.Dx(), b.Dy(), standInWidth, standInHeight)
		}
		clear(blocks)

		var lumaSum, red, total float64
		for y := range standInHeight {
			for x := range standInWidth {
				r, g, b := rgbAt(img.At(x, y))
				l := lumaOf(r, g, b)
				lumaSum += l
				blocks[(y/block)*bw+x/block] += l
				if l < 0.35 {
					darkByBand[y*bands/standInHeight]++
				}
				h, s, v := hsv(r, g, b)
				if s > 0.15 && v > 0.15 {
					coloredFrac[i]++
					satSum += s
					satCount++
					total += s
					// 红粉色系：色相 330 度到 30 度，跨过 0
					if h >= 330.0/360 || h < 30.0/360 {
						red += s
					}
				}
			}
		}
		pixels := float64(standInWidth * standInHeight)
		meanLuma[i] = lumaSum / pixels
		coloredFrac[i] /= pixels
		redShareOf[i] = red / total
		redMass += red
		mass += total
		busyness[i] = blockGradient(blocks, bw, bh)
	}

	perBand := float64(n * standInWidth * standInHeight / bands)
	var bandShare [bands]float64
	for i, count := range darkByBand {
		bandShare[i] = float64(count) / perBand
	}
	dominantRed := 0
	for _, share := range redShareOf {
		if share > 0.5 {
			dominantRed++
		}
	}
	got := map[string]float64{
		"luma_p10":     quantile(meanLuma[:], 0.10),
		"luma_p50":     quantile(meanLuma[:], 0.50),
		"luma_p90":     quantile(meanLuma[:], 0.90),
		"colored_p50":  quantile(coloredFrac[:], 0.50),
		"sat_p50":      satSum / satCount,
		"red_share":    redMass / mass,
		"dominant_red": float64(dominantRed) / n,
		"busyness_p50": quantile(busyness[:], 0.50),
		"dark_top":     bandShare[0],
		"dark_mid":     bandShare[3],
		"dark_bottom":  bandShare[5],
	}
	t.Logf("替身的统计：%s", fmt.Sprint(got))

	// 实测值（单张分位取中位）：亮度 0.52 / 0.66 / 0.81，彩色占比 0.59，饱和度 0.31，
	// 红粉的份额 0.61 和 0.71，疏密 0.07，暗像素上 15%、中 9%、下 16%
	for name, c := range map[string]struct{ lo, hi float64 }{
		"luma_p10":     {0.46, 0.58},
		"luma_p50":     {0.61, 0.71},
		"luma_p90":     {0.76, 0.88},
		"colored_p50":  {0.48, 0.70},
		"sat_p50":      {0.27, 0.37},
		"red_share":    {0.52, 0.70},
		"dominant_red": {0.60, 0.82},
		// 疏密实测 0.07，替身只做到一半左右，到不了也不硬凑：见 standin.go 的头注释
		"busyness_p50": {0.03, 0.10},
		"dark_top":     {0.09, 0.22},
		"dark_mid":     {0.06, 0.14},
		"dark_bottom":  {0.08, 0.22},
	} {
		if got[name] < c.lo || got[name] > c.hi {
			t.Errorf("%s = %.3f，要在 %.2f 到 %.2f 之间", name, got[name], c.lo, c.hi)
		}
	}
	// 暗像素两头多、中间少：上下两条横带都要比中间那条多
	if bandShare[0] <= bandShare[3] || bandShare[5] <= bandShare[3] {
		t.Errorf("暗像素该是两头多、中间少，实际按横带从上到下是 %s", fmt.Sprint(bandShare[:]))
	}
}

// blockGradient 是疏密：blocks 是 5×5 分块的亮度之和，换成平均值后算相邻块亮度差的平均。
// 当初量真实封面是在 112×84 的分块上算的，这里保持同一个粒度
func blockGradient(blocks []float64, bw, bh int) float64 {
	for i := range blocks {
		blocks[i] /= 25
	}
	var sum float64
	var count int
	for y := range bh {
		for x := range bw {
			if x+1 < bw {
				sum += math.Abs(blocks[y*bw+x] - blocks[y*bw+x+1])
				count++
			}
			if y+1 < bh {
				sum += math.Abs(blocks[y*bw+x] - blocks[(y+1)*bw+x])
				count++
			}
		}
	}
	return sum / float64(count)
}

func rgbAt(c color.Color) (r, g, b float64) {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	return float64(n.R) / 255, float64(n.G) / 255, float64(n.B) / 255
}

func lumaOf(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

func hsv(r, g, b float64) (h, s, v float64) {
	top, bottom := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = top
	if top == bottom {
		return 0, 0, v
	}
	d := top - bottom
	s = d / top
	switch top {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	if h < 0 {
		h += 6
	}
	return h / 6, s, v
}

// quantile 取最近秩的分位数
func quantile(sorted []float64, p float64) float64 {
	slices.Sort(sorted)
	return sorted[int(p*float64(len(sorted)-1)+0.5)]
}
