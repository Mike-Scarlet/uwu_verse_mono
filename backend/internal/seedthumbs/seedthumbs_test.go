package seedthumbs

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"testing"
)

// 图床收图的上限：宽高都不超过 640，单张不超过 512 KiB（docs/image-host.md 第 3 节第 3 条）
const (
	maxSide  = 640
	maxBytes = 512 * 1024
)

// 两种样式。下面按「每种都要守」写的测试挨个过一遍
var styles = map[string]func(string) ([]byte, error){
	"flat":    Placeholder,
	"standin": StandIn,
}

func decode(t *testing.T, data []byte) (image.Image, string) {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("占位图解不开: %v", err)
	}
	return img, format
}

func TestPlaceholderIsDeterministic(t *testing.T) {
	for style, generate := range styles {
		t.Run(style, func(t *testing.T) {
			for _, key := range []string{"thumbs/ssis-001.jpg", "thumbs/nihongo.jpg", "thumbs/a.png"} {
				first, err := generate(key)
				if err != nil {
					t.Fatalf("%s: %v", key, err)
				}
				second, err := generate(key)
				if err != nil {
					t.Fatalf("%s: %v", key, err)
				}
				if !bytes.Equal(first, second) {
					t.Errorf("%s：同一个 key 生成的两张图不一样，重跑会换图", key)
				}
			}
		})
	}
}

// 图床只验不加工：扩展名要和实际格式一致，宽高和大小都在上限内，图要能完整解码
func TestPlaceholderFitsImageHostRules(t *testing.T) {
	cases := map[string]string{
		"thumbs/ssis-001.jpg": "jpeg",
		"thumbs/cover.jpeg":   "jpeg",
		"thumbs/cover.png":    "png",
	}
	for style, generate := range styles {
		t.Run(style, func(t *testing.T) {
			for key, wantFormat := range cases {
				data, err := generate(key)
				if err != nil {
					t.Fatalf("%s: %v", key, err)
				}
				img, format := decode(t, data)
				b := img.Bounds()
				if format != wantFormat {
					t.Errorf("%s：格式是 %s，要是 %s", key, format, wantFormat)
				}
				if b.Dx() > maxSide || b.Dy() > maxSide {
					t.Errorf("%s：宽高 %dx%d，超过 %d", key, b.Dx(), b.Dy(), maxSide)
				}
				if len(data) > maxBytes {
					t.Errorf("%s：%d 字节，超过 %d", key, len(data), maxBytes)
				}
			}
		})
	}
}

func TestPlaceholderRejectsOtherExtensions(t *testing.T) {
	for style, generate := range styles {
		t.Run(style, func(t *testing.T) {
			for _, key := range []string{"thumbs/cover.webp", "thumbs/cover", "ab/cdef.webp"} {
				_, err := generate(key)
				if !errors.Is(err, ErrUnsupportedExt) {
					t.Errorf("%s：要报不支持的扩展名，得到 %v", key, err)
				}
			}
		})
	}
}

// 颜色由 key 决定：不同的 key 看得出区别，页面上才发现得了图对错了位置。
// 只管两层色块：它的版式是固定的，区别全在底色上。替身的对应测试在 standin_test.go
func TestPlaceholderColourFollowsKey(t *testing.T) {
	a, err := Placeholder("thumbs/ssis-001.jpg")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Placeholder("thumbs/two-authors.jpg")
	if err != nil {
		t.Fatal(err)
	}
	imgA, _ := decode(t, a)
	imgB, _ := decode(t, b)
	bgA := color.RGBAModel.Convert(imgA.At(0, 0)).(color.RGBA)
	bgB := color.RGBAModel.Convert(imgB.At(0, 0)).(color.RGBA)
	if bgA == bgB {
		t.Errorf("两个 key 的底色一样：%v", bgA)
	}
}
