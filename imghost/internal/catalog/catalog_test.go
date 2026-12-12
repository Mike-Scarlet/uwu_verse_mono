package catalog

import (
	"path/filepath"
	"testing"
)

func newCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := Open(filepath.Join(t.TempDir(), "ledger.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func sample() Image {
	return Image{
		Key: "ab/aabb.png", Bytes: 123, Width: 10, Height: 20,
		Format: "png", UploadedAt: 1700000000, UploadedBy: "crawler", SourceURL: "https://example.com/a.png",
	}
}

func TestInsertHas(t *testing.T) {
	c := newCatalog(t)
	if ok, err := c.Has("ab/aabb.png"); ok || err != nil {
		t.Fatalf("初始不该有: ok=%v err=%v", ok, err)
	}
	if err := c.Insert(sample()); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.Has("ab/aabb.png"); !ok || err != nil {
		t.Fatalf("记了就该有: ok=%v err=%v", ok, err)
	}
	if ok, err := c.Has("ab/cccc.png"); ok || err != nil {
		t.Fatalf("别的 key 不该有: ok=%v err=%v", ok, err)
	}
	if err := c.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestInsertDuplicateFails(t *testing.T) {
	c := newCatalog(t)
	if err := c.Insert(sample()); err != nil {
		t.Fatal(err)
	}
	if err := c.Insert(sample()); err == nil {
		t.Fatal("重复 key 要报错")
	}
}

func TestUpsert(t *testing.T) {
	c := newCatalog(t)
	img := sample()
	if err := c.Upsert(img); err != nil {
		t.Fatal(err)
	}
	img2 := img
	img2.Bytes = 999
	img2.Width = 55
	img2.UploadedBy = "seed"
	if err := c.Upsert(img2); err != nil {
		t.Fatal(err)
	}
	// 还是一行，值是新的
	var bts, width int
	var uploadedBy string
	err := c.db.QueryRow("SELECT bytes, width, uploaded_by FROM image WHERE key = ?", img.Key).
		Scan(&bts, &width, &uploadedBy)
	if err != nil {
		t.Fatal(err)
	}
	if bts != 999 || width != 55 || uploadedBy != "seed" {
		t.Fatalf("upsert 没生效: bytes=%d width=%d by=%s", bts, width, uploadedBy)
	}
	var count int
	if err := c.db.QueryRow("SELECT COUNT(*) FROM image").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("应该只有一行，got %d", count)
	}
}

func TestSourceURLNullable(t *testing.T) {
	c := newCatalog(t)
	img := sample()
	img.SourceURL = ""
	if err := c.Insert(img); err != nil {
		t.Fatal(err)
	}
	var src *string
	if err := c.db.QueryRow("SELECT source_url FROM image WHERE key = ?", img.Key).Scan(&src); err != nil {
		t.Fatal(err)
	}
	if src != nil {
		t.Fatalf("空串该记成 NULL, got %q", *src)
	}
}
