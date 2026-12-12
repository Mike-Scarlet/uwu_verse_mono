package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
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

func TestPutHasOpen(t *testing.T) {
	s := newStore(t)
	key := "ab/aabb.bin"
	if ok, err := s.Has(key); ok || err != nil {
		t.Fatalf("初始不该有: ok=%v err=%v", ok, err)
	}
	want := []byte("hello imghost")
	if err := s.Put(key, want); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Has(key); !ok || err != nil {
		t.Fatalf("落了就该有: ok=%v err=%v", ok, err)
	}
	f, info, err := s.Open(key)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got := make([]byte, info.Size())
	if _, err := f.Read(got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("读回来的内容不对")
	}
}

func TestPutOverwrite(t *testing.T) {
	s := newStore(t)
	key := "thumbs/demo.bin"
	if err := s.Put(key, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(key, []byte("v2-longer")); err != nil {
		t.Fatal(err)
	}
	if n := fileCount(t, s.dir); n != 1 {
		t.Fatalf("覆盖后应该只剩一个文件，got %d", n)
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "thumbs", "demo.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "v2-longer" {
		t.Fatalf("覆盖后的内容不对: %q", data)
	}
}

func TestBadKeyRejected(t *testing.T) {
	s := newStore(t)
	for _, key := range []string{"", "..", "../x", "/abs", "a//b", "./x", "a/./b", "dir/", `a\b`} {
		if _, err := s.Has(key); !errors.Is(err, ErrBadKey) {
			t.Errorf("Has(%q): want ErrBadKey, got %v", key, err)
		}
		if err := s.Put(key, []byte("x")); !errors.Is(err, ErrBadKey) {
			t.Errorf("Put(%q): want ErrBadKey, got %v", key, err)
		}
	}
}

func TestOpenMissing(t *testing.T) {
	s := newStore(t)
	if _, _, err := s.Open("ab/cafe.bin"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("want ErrNotExist, got %v", err)
	}
}

func TestWritable(t *testing.T) {
	s := newStore(t)
	if err := s.Writable(); err != nil {
		t.Fatalf("目录可写要过: %v", err)
	}
}
