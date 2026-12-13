// Package seedthumbs 给样例数据引用的缩略图 key 造占位图，传给本机的图床
// （docs/image-host.md 第 3 节第 9 条、11.5）。只在开发环境用，由 backend/cmd/seedthumbs 驱动。
package seedthumbs

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"path"
	"strings"
)

// 占位图的宽高。图床收图的上限是宽高都不超过 640（docs/image-host.md 第 3 节第 3 条）
const (
	Width  = 320
	Height = 240
)

// ErrUnsupportedExt 是 key 的扩展名造不出占位图：图床要求扩展名和图片格式一致，
// Go 的标准库编不了 WebP
var ErrUnsupportedExt = errors.New("占位图只认 .jpg、.jpeg、.png 结尾的 key")

// Placeholder 按 key 生成一张确定性的占位图：同一个 key 每次生成的字节都一样，重跑不换图。
// 颜色由 key 决定，不同的 key 颜色不同，页面上看得出哪张图对错了位置。
// 这是两层色块的默认样式；按真实封面的统计造的替身封面见 standin.go
func Placeholder(key string) ([]byte, error) {
	bg, fg := palette(key)
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	// 中间一块深色的，免得整张图只有一个颜色
	draw.Draw(img, image.Rect(40, 40, Width-40, Height-40), &image.Uniform{C: fg}, image.Point{}, draw.Src)
	return encode(key, img)
}

// encode 按 key 的扩展名挑格式。图床要求扩展名和图片格式一致，Go 的标准库编不了 WebP
func encode(key string, img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	switch strings.ToLower(path.Ext(key)) {
	case ".jpg", ".jpeg":
		err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
		if err != nil {
			return nil, fmt.Errorf("%s：编 JPEG 失败: %w", key, err)
		}
	case ".png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, fmt.Errorf("%s：编 PNG 失败: %w", key, err)
		}
	default:
		return nil, fmt.Errorf("%s：%w", key, ErrUnsupportedExt)
	}
	return buf.Bytes(), nil
}

// palette 从 key 的哈希里取一个色相，配成同色相的一深一浅
func palette(key string) (bg, fg color.RGBA) {
	sum := sha256.Sum256([]byte(key))
	h := float64(sum[0]) / 256.0
	return hsl(h, 0.45, 0.68), hsl(h, 0.45, 0.42)
}

// hsl 转 RGB，按标准公式写。h 的单位是圈（0 到 1），s 和 l 在 0 到 1 之间
func hsl(h float64, s, l float64) color.RGBA {
	c := hslf(h, s, l)
	return color.RGBA{R: uint8(c[0] * 255), G: uint8(c[1] * 255), B: uint8(c[2] * 255), A: 255}
}

// hslf 和 hsl 是同一个公式，给出 0 到 1 的浮点颜色。替身封面要拿颜色做叠加，8 位整数不够用。
// 公式里的色相是按 60 度一档走的（0 到 6），进来先从圈换算过去：原先少了这一步，传 0 到 1 进来
// 全落在第一档，颜色只出得了红到黄
func hslf(h float64, s, l float64) [3]float64 {
	var r, g, b float64
	h = math.Mod(h+1, 1) * 6
	c := (1 - math.Abs(l*2-1)) * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	m := l - c/2
	switch {
	case h < 1:
		r, g, b = c, x, 0
	case h < 2:
		r, g, b = x, c, 0
	case h < 3:
		r, g, b = 0, c, x
	case h < 4:
		r, g, b = 0, x, c
	case h < 5:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return [3]float64{r + m, g + m, b + m}
}
