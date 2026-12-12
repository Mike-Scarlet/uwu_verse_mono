package seedthumbs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
)

// ErrUnreachable 是图床连不上。dev-db.sh 靠它区分「图床没起」和「上传出了别的事」
var ErrUnreachable = errors.New("图床连不上")

// uploadedBy 记进图床的账本（uploaded_by 那一列），和爬虫传的图分得开
const uploadedBy = "seed"

// Uploader 往一个图床传占位图。走 NewUploader，零值不能用。
//
// 地址是图床自己的上传地址，和 Go 拼缩略图地址用的 IMAGE_BASE_URL 不是同一个变量；
// 令牌放 Authorization 头；指定的 key 放表单的 key 字段。接口见 docs/image-host.md 11.2
type Uploader struct {
	base   string
	token  string
	client *http.Client
}

func NewUploader(base, token string, client *http.Client) *Uploader {
	return &Uploader{base: base, token: token, client: client}
}

// Check 探活：图床在不在
func (u *Uploader) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.base+"/health", nil)
	if err != nil {
		return fmt.Errorf("%w：%w", ErrUnreachable, err)
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w：%w", ErrUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w：/health 回了 %d", ErrUnreachable, resp.StatusCode)
	}
	return nil
}

// Upload 带指定的 key 传一张。图床对指定的 key 是覆盖文件加账本 UPSERT，所以重跑是幂等的
func (u *Uploader) Upload(ctx context.Context, key string, data []byte) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for field, value := range map[string]string{"key": key, "uploaded_by": uploadedBy} {
		if err := form.WriteField(field, value); err != nil {
			return fmt.Errorf("%s：拼表单失败: %w", key, err)
		}
	}
	file, err := form.CreateFormFile("file", path.Base(key))
	if err != nil {
		return fmt.Errorf("%s：拼表单失败: %w", key, err)
	}
	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("%s：拼表单失败: %w", key, err)
	}
	if err := form.Close(); err != nil {
		return fmt.Errorf("%s：拼表单失败: %w", key, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.base+"/upload", &body)
	if err != nil {
		return fmt.Errorf("%s：%w", key, err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+u.token)

	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s：%w：%w", key, ErrUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s：图床回了 %d：%s", key, resp.StatusCode, errorText(resp.Body))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// errorText 取图床错误体里的说明，最多看前 200 字节，够认出是哪一种拒绝
func errorText(r io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(r, 200))
	return string(bytes.TrimSpace(raw))
}
