// Package catalog 管图床的 sqlite 账本：图床上有哪些文件，一行一个 key。
// 主库记的是谁用哪张图，这里记的是自己有哪些文件，两本账谁也不是谁的副本（D54）。
package catalog

import (
	"database/sql"
	"errors"

	_ "modernc.org/sqlite" // 驱动名 "sqlite"，不带 cgo
)

type Image struct {
	Key        string
	Bytes      int64
	Width      int
	Height     int
	Format     string // webp / jpeg / png
	UploadedAt int64  // unix 秒
	UploadedBy string // crawler / seed / 以后的后台和创作者账号
	SourceURL  string // 源地址，可缺；空串记 NULL
}

type Catalog struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS image (
    key         text PRIMARY KEY,  -- 内容哈希；固定资源用指定的名字
    bytes       integer NOT NULL,
    width       integer NOT NULL,
    height      integer NOT NULL,
    format      text NOT NULL,     -- webp / jpeg / png
    uploaded_at integer NOT NULL,  -- unix 秒
    uploaded_by text NOT NULL,     -- crawler / seed / 以后的后台和创作者账号
    source_url  text               -- 源地址，可缺。丢了重抓时用得上
);`

func Open(path string) (*Catalog, error) {
	// pragma 走 DSN：驱动在建连接时逐条 Exec，不用猜哪条 PRAGMA 回不回行
	//（v1.64 实测 synchronous 赋值不返回行，QueryRow().Scan() 会撞 ErrNoRows）
	dsn := path +
		"?_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// 图床只有自己一个进程写，连接数压到 1，busy_timeout 兜底，不会有 SQLITE_BUSY
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Catalog{db: db}, nil
}

func (c *Catalog) Close() error { return c.db.Close() }

// Ping 真探账本，/health 用。
func (c *Catalog) Ping() error {
	return c.db.QueryRow("SELECT 1").Scan(new(int))
}

func (c *Catalog) Has(key string) (bool, error) {
	var one int
	err := c.db.QueryRow("SELECT 1 FROM image WHERE key = ?", key).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// Insert 记一行新图。key 重复会报错——重复提交在 httpapi 那层已经跳过了。
func (c *Catalog) Insert(img Image) error {
	_, err := c.db.Exec(
		`INSERT INTO image (key, bytes, width, height, format, uploaded_at, uploaded_by, source_url)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		img.Key, img.Bytes, img.Width, img.Height, img.Format,
		img.UploadedAt, img.UploadedBy, nullIfEmpty(img.SourceURL),
	)
	return err
}

// Upsert 给指定 key 的固定资源用：覆盖旧文件后把账一并更新。
func (c *Catalog) Upsert(img Image) error {
	_, err := c.db.Exec(
		`INSERT INTO image (key, bytes, width, height, format, uploaded_at, uploaded_by, source_url)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET
		   bytes = excluded.bytes,
		   width = excluded.width,
		   height = excluded.height,
		   format = excluded.format,
		   uploaded_at = excluded.uploaded_at,
		   uploaded_by = excluded.uploaded_by,
		   source_url = excluded.source_url`,
		img.Key, img.Bytes, img.Width, img.Height, img.Format,
		img.UploadedAt, img.UploadedBy, nullIfEmpty(img.SourceURL),
	)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
