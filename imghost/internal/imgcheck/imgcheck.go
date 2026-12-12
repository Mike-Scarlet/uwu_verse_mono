// Package imgcheck 验上传的图：大小、格式、尺寸都在上限内，并算内容 key。
// 只验不加工（D54）：编码是上传方的事，这里用解码器拦错，不用 cgo。
package imgcheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // 解码器登记：jpeg、png 是标准库
	_ "image/png"
	"strings"

	_ "golang.org/x/image/webp" // webp 只有解码（golang/go #45121）
)

const (
	// MaxBytes 单张上限 512 KiB。先看长度再解码，不白费解大文件的功夫。
	MaxBytes = 512 << 10
	// MaxSide 宽高都不超过 640，跟卡片盒子一个量级。
	MaxSide = 640
)

var (
	ErrSize       = errors.New("超过 512 KiB")
	ErrDimensions = errors.New("宽高超过 640")
	ErrFormat     = errors.New("不是认的图（webp/jpeg/png），或者解不开")
)

var allowedFormats = map[string]bool{"webp": true, "jpeg": true, "png": true}

type Meta struct {
	Width  int
	Height int
	Format string // webp / jpeg / png
}

// Validate 把图验一遍：大小 → 文件头（格式、尺寸）→ 完整解码拦坏文件。
// 错误是 ErrSize / ErrDimensions / ErrFormat 之一，用 errors.Is 判。
func Validate(data []byte) (Meta, error) {
	if len(data) > MaxBytes {
		return Meta{}, ErrSize
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Meta{}, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	if !allowedFormats[format] {
		return Meta{}, fmt.Errorf("%w: 不认格式 %s", ErrFormat, format)
	}
	if cfg.Width > MaxSide || cfg.Height > MaxSide {
		return Meta{Width: cfg.Width, Height: cfg.Height, Format: format}, ErrDimensions
	}
	// 只看头不够：完整解一遍，拦下头对得上、身子解不动的坏文件
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return Meta{}, fmt.Errorf("%w: 完整解码失败: %v", ErrFormat, err)
	}
	return Meta{Width: cfg.Width, Height: cfg.Height, Format: format}, nil
}

// ContentKey 算内容 key：SHA-256 前两位做子目录，扩展名跟格式走。
// 同内容的 key 永远一样，重复提交在 httpapi 那层靠它去重。
func ContentKey(data []byte) (Meta, string, error) {
	meta, err := Validate(data)
	if err != nil {
		return Meta{}, "", err
	}
	return meta, HashKey(data, meta), nil
}

// HashKey 算 key 本体，前提是 data 已过 Validate。想单独算 key 时用 ContentKey。
func HashKey(data []byte, meta Meta) string {
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])
	return hexSum[:2] + "/" + hexSum + "." + Ext(meta.Format)
}

// Ext 内容 key 用的扩展名，每种格式一个确定值（jpeg 统一记 jpg）。
func Ext(format string) string {
	if format == "jpeg" {
		return "jpg"
	}
	return format // webp / png
}

// KeyExtOK 指定 key（固定资源）的扩展名要跟实际格式对上——Content-Type 按扩展名发，
// 扩展名骗人浏览器就骗人。
func KeyExtOK(format, key string) bool {
	dot := strings.LastIndexByte(key, '.')
	if dot < 0 {
		return false
	}
	switch format {
	case "webp":
		return key[dot+1:] == "webp"
	case "jpeg":
		return key[dot+1:] == "jpg" || key[dot+1:] == "jpeg"
	case "png":
		return key[dot+1:] == "png"
	}
	return false
}
