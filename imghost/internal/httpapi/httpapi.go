// Package httpapi 图床的 HTTP 接口：POST /upload（令牌）、GET/HEAD /{key}（公开）、/health。
// 错误回简单 JSON {"error": "..."}，不套 D46 的业务码——那是站点接口的约定。
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/mike-scarlet/uwuverse-imghost/internal/catalog"
	"github.com/mike-scarlet/uwuverse-imghost/internal/imgcheck"
	"github.com/mike-scarlet/uwuverse-imghost/internal/store"
)

// multipart 表单总量在文件上限之外的余量：边界和字段的开销
const multipartSlack = 1 << 20

var (
	reHashKey  = regexp.MustCompile(`^[0-9a-f]{2}/[0-9a-f]{64}\.(webp|jpg|jpeg|png)$`)
	reFixedKey = regexp.MustCompile(`^thumbs/[A-Za-z0-9_-]+\.(webp|jpg|jpeg|png)$`)
)

// contentType 按扩展名发，不靠运行环境的 mime 表
var contentType = map[string]string{
	"webp": "image/webp",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"png":  "image/png",
}

type Deps struct {
	Store   *store.Store
	Catalog *catalog.Catalog
	Token   string           // 上传令牌；空串等于没配，上传一律 401
	Now     func() time.Time // 测试钉时间用；零值取 time.Now
}

func New(d Deps) http.Handler {
	h := &handler{deps: d}
	if h.deps.Now == nil {
		h.deps.Now = time.Now
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /upload", h.upload)
	// {key...}：内容 key 带一级子目录（ab/xx.webp），得吃到多段路径；GET 模式自动带上 HEAD
	mux.HandleFunc("GET /{key...}", h.get)
	return mux
}

type handler struct{ deps Deps }

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Catalog.Ping(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "catalog_down"})
		return
	}
	if err := h.deps.Store.Writable(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "dir_down"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// authorized 常量时间比对令牌，不漏计时侧信道
func (h *handler) authorized(r *http.Request) bool {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if len(auth) <= len(prefix) || auth[:len(prefix)] != prefix {
		return false
	}
	want := h.deps.Token
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(auth[len(prefix):]), []byte(want)) == 1
}

// upload 的内部次序（docs/image-host.md §11.3）：
// 令牌 → 读全量（超 512 KiB 拒）→ 文件头拿格式尺寸 → 完整解码 → 算 key
// → 账上已有就跳过写入 → 先落文件、后记 sqlite → 回 key。
func (h *handler) upload(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "令牌不对"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(imgcheck.MaxBytes)+multipartSlack)
	if err := r.ParseMultipartForm(multipartSlack); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "表单太大"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart 坏了"})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺 file 字段"})
		return
	}
	data, err := io.ReadAll(file)
	closeErr := file.Close()
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "表单太大"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读 file 失败"})
		return
	}
	if closeErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读 file 失败"})
		return
	}

	meta, err := imgcheck.Validate(data)
	if err != nil {
		status := http.StatusUnsupportedMediaType
		if errors.Is(err, imgcheck.ErrSize) {
			status = http.StatusRequestEntityTooLarge
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	key := r.FormValue("key")
	sourceURL := r.FormValue("source_url")
	uploadedBy := r.FormValue("uploaded_by")
	if uploadedBy == "" {
		uploadedBy = "crawler" // 现阶段唯一的上传方；seed 走上传接口时自己带
	}
	fixed := key != ""
	if fixed {
		// 指定 key 只给固定资源（占位图），形状和扩展名都要对
		if !reFixedKey.MatchString(key) || !imgcheck.KeyExtOK(meta.Format, key) {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "指定的 key 不合法：thumbs/<名>.<ext>，扩展名跟格式一致",
			})
			return
		}
	} else {
		key = imgcheck.HashKey(data, meta)
	}

	img := catalog.Image{
		Key:        key,
		Bytes:      int64(len(data)),
		Width:      meta.Width,
		Height:     meta.Height,
		Format:     meta.Format,
		UploadedAt: h.deps.Now().Unix(),
		UploadedBy: uploadedBy,
		SourceURL:  sourceURL,
	}
	if fixed {
		// 固定资源覆盖旧文件，账上 UPSERT
		if err := h.deps.Store.Put(key, data); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "落文件失败"})
			return
		}
		if err := h.deps.Catalog.Upsert(img); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "记账号失败"})
			return
		}
	} else {
		has, err := h.deps.Catalog.Has(key)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "查账号失败"})
			return
		}
		if has {
			// 同一张图重复提交只存一份；账在文件不在就补落
			if ok, err := h.deps.Store.Has(key); err == nil && !ok {
				if err := h.deps.Store.Put(key, data); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "落文件失败"})
					return
				}
			}
			writeJSON(w, http.StatusOK, map[string]string{"key": key})
			return
		}
		// 先落文件，后记账：账上不会有没文件的行，多出的孤儿文件无害
		if err := h.deps.Store.Put(key, data); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "落文件失败"})
			return
		}
		if err := h.deps.Catalog.Insert(img); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "记账号失败"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key})
}

// get 发文件，公开。key 的形状只认白名单里两种，其余一律 404——路径穿越被这一条挡死。
func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !validKey(key) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这张图"})
		return
	}
	f, info, err := h.deps.Store.Open(key)
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这张图"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读文件失败"})
		return
	}
	defer f.Close()
	// 内容不变才敢让缓存存一年；缓存头由图床自己加，开发和线上同一份代码（D54）
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	if ct, ok := contentType[extOf(key)]; ok {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func validKey(key string) bool {
	return reHashKey.MatchString(key) || reFixedKey.MatchString(key)
}

func extOf(key string) string {
	dot := strings.LastIndexByte(key, '.')
	if dot < 0 {
		return ""
	}
	return key[dot+1:]
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
