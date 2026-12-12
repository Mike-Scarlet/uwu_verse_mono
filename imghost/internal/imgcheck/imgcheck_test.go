package imgcheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// tiny.webp 是 Pillow 编的 16x12 有损 WebP（68 字节），fixture 进了库，跑测试不用装 Pillow。
func tinyWebP(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "tiny.webp"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestValidateOK(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want Meta
	}{
		{"png", makePNG(t, 32, 32), Meta{Width: 32, Height: 32, Format: "png"}},
		{"jpeg", makeJPEG(t, 40, 20), Meta{Width: 40, Height: 20, Format: "jpeg"}},
		{"webp", tinyWebP(t), Meta{Width: 16, Height: 12, Format: "webp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			meta, err := Validate(tc.data)
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if meta != tc.want {
				t.Fatalf("meta = %+v, want %+v", meta, tc.want)
			}
		})
	}
}

func TestValidateLimits(t *testing.T) {
	// 640 正好压线，过
	if _, err := Validate(makePNG(t, 640, 640)); err != nil {
		t.Fatalf("640x640 应该过: %v", err)
	}
	for _, dim := range [][2]int{{641, 1}, {1, 641}} {
		_, err := Validate(makePNG(t, dim[0], dim[1]))
		if !errors.Is(err, ErrDimensions) {
			t.Fatalf("%dx%d: want ErrDimensions, got %v", dim[0], dim[1], err)
		}
	}
}

func TestValidateSizeFirst(t *testing.T) {
	// 超过 512 KiB 就拒，哪怕根本不是图——先看长度，不白费解码
	data := bytes.Repeat([]byte{0}, MaxBytes+1)
	if _, err := Validate(data); !errors.Is(err, ErrSize) {
		t.Fatalf("want ErrSize, got %v", err)
	}
}

func TestValidateNotImage(t *testing.T) {
	// 假图：文本改扩展名，在 httpapi 那层就是这么进来的
	_, err := Validate([]byte("hello, this is definitely not an image"))
	if !errors.Is(err, ErrFormat) {
		t.Fatalf("want ErrFormat, got %v", err)
	}
}

func TestValidateGifRejected(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	_, err := Validate(buf.Bytes())
	if !errors.Is(err, ErrFormat) {
		t.Fatalf("gif 不在认的三种里，want ErrFormat, got %v", err)
	}
}

func TestContentKey(t *testing.T) {
	data := makePNG(t, 24, 24)
	meta, key, err := ContentKey(data)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])
	want := hexSum[:2] + "/" + hexSum + ".png"
	if key != want {
		t.Fatalf("key = %s, want %s", key, want)
	}
	if meta.Format != "png" {
		t.Fatalf("format = %s", meta.Format)
	}
	_, key2, err := ContentKey(data)
	if err != nil {
		t.Fatal(err)
	}
	if key2 != key {
		t.Fatalf("同内容算出不同 key: %s vs %s", key, key2)
	}
}

func TestExt(t *testing.T) {
	if Ext("jpeg") != "jpg" || Ext("webp") != "webp" || Ext("png") != "png" {
		t.Fatal("Ext 映射不对")
	}
}

func TestKeyExtOK(t *testing.T) {
	if !KeyExtOK("jpeg", "thumbs/a.jpg") || !KeyExtOK("jpeg", "thumbs/a.jpeg") {
		t.Fatal("jpeg 认 jpg/jpeg")
	}
	if KeyExtOK("jpeg", "thumbs/a.png") || KeyExtOK("png", "thumbs/a.jpg") {
		t.Fatal("扩展名跟格式不符的要拒")
	}
	if !KeyExtOK("webp", "thumbs/a.webp") || !KeyExtOK("png", "thumbs/a.png") {
		t.Fatal("同名扩展名要认")
	}
	if KeyExtOK("webp", "thumbs/无扩展名") {
		t.Fatal("没扩展名要拒")
	}
}
