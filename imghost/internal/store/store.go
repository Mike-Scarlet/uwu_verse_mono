// Package store 管图床的文件本体：key 当图片目录里的相对路径（ab/xx.webp、thumbs/xx.ext）。
// key 的形状由 httpapi 的白名单把关，这里只再挡一道文件系统上危险的名字。
package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var ErrBadKey = errors.New("bad key")

type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) path(key string) (string, error) {
	// fs.ValidPath 挡掉 ..、绝对路径、空段；反斜杠一并拒（Windows 上是分隔符）。
	// 白名单形状（ab/<hex>.ext、thumbs/<名>.ext）不在这里管。
	if !fs.ValidPath(key) || strings.Contains(key, `\`) {
		return "", ErrBadKey
	}
	return filepath.Join(s.dir, filepath.FromSlash(key)), nil
}

// Has 报 key 对应的文件在不在。
func (s *Store) Has(key string) (bool, error) {
	p, err := s.path(key)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// Put 落文件：先写同目录临时文件再原子改名，同 key 覆盖（固定资源的覆盖语义靠它）。
func (s *Store) Put(key string, data []byte) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".put-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // 改名成功后是多余的，失败时兜底
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, p)
}

// Open 打开文件本体，发文件用。不存在时返回包着 os.ErrNotExist 的错。
func (s *Store) Open(key string) (*os.File, os.FileInfo, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

// Writable 探目录可写，/health 用。探针名不可能是合法 key（白名单要求带前缀和扩展名）。
func (s *Store) Writable() error {
	probe := filepath.Join(s.dir, ".probe")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return err
	}
	return os.Remove(probe)
}
