package httpapi

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/mike-scarlet/uwuverse-imghost/internal/catalog"
	"github.com/mike-scarlet/uwuverse-imghost/internal/imgcheck"
	"github.com/mike-scarlet/uwuverse-imghost/internal/store"
)

const testToken = "test-token"

var reHashKeyShape = regexp.MustCompile(`^[0-9a-f]{2}/[0-9a-f]{64}\.(webp|jpg|jpeg|png)$`)

type env struct {
	srv    *httptest.Server
	dir    string
	dbPath string
}

func newEnv(t *testing.T, token string) *env {
	t.Helper()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "images")
	dbPath := filepath.Join(tmp, "ledger.sqlite3")
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(Deps{Store: st, Catalog: cat, Token: token}))
	t.Cleanup(func() {
		srv.Close()
		cat.Close()
	})
	return &env{srv: srv, dir: dir, dbPath: dbPath}
}

// upload POST 一张图，返回响应。fields 塞 key / source_url / uploaded_by 这类表单字段；token 空串就不带头。
func (e *env) upload(t *testing.T, filename string, data []byte, token string, fields map[string]string) *http.Response {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest("POST", e.srv.URL+"/upload", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func respBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustKey(t *testing.T, resp *http.Response) string {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d, body = %s", resp.StatusCode, respBody(t, resp))
	}
	var out struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Key == "" {
		t.Fatal("回包里没有 key")
	}
	return out.Key
}

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func rowCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM image").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func fileCount(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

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

func tinyWebP(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "imgcheck", "testdata", "tiny.webp"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// 第 1、2 步的验收主项：上传 → 读回。同图两次同一 key、只一行一文件在 TestUploadDedup。
func TestUploadThenRead(t *testing.T) {
	e := newEnv(t, testToken)
	data := makePNG(t, 20, 30)
	key := mustKey(t, e.upload(t, "a.png", data, testToken, nil))

	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])
	if key != hexSum[:2]+"/"+hexSum+".png" {
		t.Fatalf("key = %s, want %s", key, hexSum[:2]+"/"+hexSum+".png")
	}

	getResp, err := http.Get(e.srv.URL + "/" + key)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d", getResp.StatusCode)
	}
	if cc := getResp.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if ct := getResp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type = %q", ct)
	}
	got, err := io.ReadAll(getResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("GET 回来的字节不对")
	}

	// HEAD：有头没身子
	headResp, err := http.Head(e.srv.URL + "/" + key)
	if err != nil {
		t.Fatal(err)
	}
	defer headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK {
		t.Fatalf("HEAD status = %d", headResp.StatusCode)
	}
	if cl := headResp.Header.Get("Content-Length"); cl == "" || cl == "0" {
		t.Fatalf("HEAD 该带上 Content-Length, got %q", cl)
	}
	if headResp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatal("HEAD 也该带缓存头")
	}
}

func TestUploadDedup(t *testing.T) {
	e := newEnv(t, testToken)
	data := makePNG(t, 12, 12)
	key1 := mustKey(t, e.upload(t, "a.png", data, testToken, nil))
	key2 := mustKey(t, e.upload(t, "b.png", data, testToken, nil))
	if key1 != key2 {
		t.Fatalf("同图两次 key 不同: %s vs %s", key1, key2)
	}
	db := openDB(t, e.dbPath)
	if n := rowCount(t, db); n != 1 {
		t.Fatalf("应该只记一行，got %d", n)
	}
	if n := fileCount(t, e.dir); n != 1 {
		t.Fatalf("应该只有一个文件，got %d", n)
	}
}

func TestUploadThreeFormats(t *testing.T) {
	e := newEnv(t, testToken)
	for name, data := range map[string][]byte{
		"a.png":  makePNG(t, 8, 8),
		"b.jpg":  makeJPEG(t, 16, 8),
		"c.webp": tinyWebP(t),
	} {
		key := mustKey(t, e.upload(t, name, data, testToken, nil))
		if !reHashKeyShape.MatchString(key) {
			t.Fatalf("%s: key 形状不对: %s", name, key)
		}
		ext := extOf(name)
		if !strings.HasSuffix(key, "."+ext) {
			t.Fatalf("%s: key %s 的扩展名不对", name, key)
		}
	}
}

func TestUploadFixedKey(t *testing.T) {
	e := newEnv(t, testToken)
	key := "thumbs/demo.jpg"
	v1 := makeJPEG(t, 10, 10)
	resp := e.upload(t, "demo.jpg", v1, testToken, map[string]string{
		"key": key, "source_url": "https://example.com/x", "uploaded_by": "seed",
	})
	if got := mustKey(t, resp); got != key {
		t.Fatalf("指定 key 该原样回来: %s", got)
	}
	// 再传不同内容，覆盖
	v2 := makeJPEG(t, 30, 20)
	mustKey(t, e.upload(t, "demo.jpg", v2, testToken, map[string]string{"key": key}))

	getResp, err := http.Get(e.srv.URL + "/" + key)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	got, err := io.ReadAll(getResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, v2) {
		t.Fatal("固定 key 该被新内容覆盖")
	}
	db := openDB(t, e.dbPath)
	var bts int64
	if err := db.QueryRow("SELECT bytes FROM image WHERE key = ?", key).Scan(&bts); err != nil {
		t.Fatal(err)
	}
	if bts != int64(len(v2)) {
		t.Fatalf("账上的 bytes 没更新: %d", bts)
	}
}

func TestUploadFixedKeyBad(t *testing.T) {
	e := newEnv(t, testToken)
	jpegData := makeJPEG(t, 8, 8)
	for _, tc := range []struct {
		name string
		key  string
	}{
		{"形状不对", "cover/demo.jpg"},
		{"穿越", "../evil.jpg"},
		{"扩展名跟格式不符", "thumbs/demo.png"},
	} {
		resp := e.upload(t, "x.jpg", jpegData, testToken, map[string]string{"key": tc.key})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d", tc.name, resp.StatusCode)
		}
	}
}

func TestUploadAuth(t *testing.T) {
	e := newEnv(t, testToken)
	data := makePNG(t, 4, 4)
	if resp := e.upload(t, "a.png", data, "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("没令牌 want 401, got %d", resp.StatusCode)
	}
	if resp := e.upload(t, "a.png", data, "wrong-token", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("令牌错 want 401, got %d", resp.StatusCode)
	}
	req, err := http.NewRequest("POST", e.srv.URL+"/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("Bearer 以外 want 401, got %d", resp.StatusCode)
	}
}

func TestUploadRejections(t *testing.T) {
	e := newEnv(t, testToken)
	// 假图：文本改扩展名
	resp := e.upload(t, "fake.png", []byte("this is text, not an image at all"), testToken, nil)
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("假图 want 415, got %d", resp.StatusCode)
	}
	// 超 640
	resp = e.upload(t, "big.png", makePNG(t, 800, 100), testToken, nil)
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("超 640 want 415, got %d", resp.StatusCode)
	}
	// 超 512 KiB
	big := bytes.Repeat([]byte{0xde}, imgcheck.MaxBytes+1)
	resp = e.upload(t, "huge.png", big, testToken, nil)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("超 512 KiB want 413, got %d", resp.StatusCode)
	}
	// 缺 file 字段
	req, err := http.NewRequest("POST", e.srv.URL+"/upload", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=xyz")
	resp, err = e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("缺 file want 400, got %d", resp.StatusCode)
	}
}

func TestGetBadKeys(t *testing.T) {
	e := newEnv(t, testToken)
	for _, key := range []string{
		"foo.png",                                // 没有白名单前缀
		"ab/zzz.png",                             // 不是 hex
		"ab/" + strings.Repeat("a", 63) + ".png", // 少一位
		"ab/" + strings.Repeat("a", 64) + ".gif", // 扩展名不认
		"thumbs/a%20b.png",                       // 名字里有空格
		"ab/" + strings.Repeat("a", 64) + ".png", // 形状对但没传过
	} {
		resp, err := http.Get(e.srv.URL + "/" + key)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %q: want 404, got %d", key, resp.StatusCode)
		}
		resp.Body.Close()
	}
	// 穿越请求不能 200：要么被 mux 清洗成 301，要么白名单 404
	resp, err := http.Get(e.srv.URL + "/thumbs/..%2F..%2Fgo.mod")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode == http.StatusOK {
		t.Fatal("穿越请求不该 200")
	}
	resp.Body.Close()
}

func TestUploadMetadata(t *testing.T) {
	e := newEnv(t, testToken)
	key := mustKey(t, e.upload(t, "a.png", makePNG(t, 6, 6), testToken, map[string]string{
		"source_url":  "https://example.com/page",
		"uploaded_by": "crawler",
	}))
	db := openDB(t, e.dbPath)
	var src sql.NullString
	var by string
	if err := db.QueryRow("SELECT source_url, uploaded_by FROM image WHERE key = ?", key).Scan(&src, &by); err != nil {
		t.Fatal(err)
	}
	if !src.Valid || src.String != "https://example.com/page" {
		t.Fatalf("source_url = %v", src)
	}
	if by != "crawler" {
		t.Fatalf("uploaded_by = %s", by)
	}
	// 不带 uploaded_by 时默认 crawler（现阶段唯一的上传方）
	key2 := mustKey(t, e.upload(t, "b.png", makePNG(t, 7, 7), testToken, nil))
	var by2 string
	if err := db.QueryRow("SELECT uploaded_by FROM image WHERE key = ?", key2).Scan(&by2); err != nil {
		t.Fatal(err)
	}
	if by2 != "crawler" {
		t.Fatalf("默认 uploaded_by = %s", by2)
	}
}

func TestHealth(t *testing.T) {
	e := newEnv(t, testToken)
	resp, err := http.Get(e.srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, respBody(t, resp))
	}
	var out map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out["status"] != "ok" {
		t.Fatalf("status = %v", out)
	}
}
