package memfs

import (
	"io"
	"os"
	"testing"
)

func TestMemFSSharedFileData(t *testing.T) {
	vfs := NewMemFS()

	f, err := vfs.OpenFile("/shared", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := f.Write([]byte("hello")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	w1, err := vfs.OpenFile("/shared", os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("OpenFile w1: %v", err)
	}
	defer w1.Close()
	w2, err := vfs.OpenFile("/shared", os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("OpenFile w2: %v", err)
	}
	defer w2.Close()
	r, err := vfs.Open("/shared")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()

	if _, err := w1.Write([]byte("AB")); err != nil {
		t.Fatalf("w1.Write: %v", err)
	}
	// The other handle must observe the updated data immediately.
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	dat, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(dat) != "ABllo" {
		t.Fatalf("data = %q, expects %q", dat, "ABllo")
	}

	// Concurrent open handles must not overwrite each other with stale snapshots.
	if _, err := w2.Seek(2, io.SeekStart); err != nil {
		t.Fatalf("w2.Seek: %v", err)
	}
	if _, err := w2.Write([]byte("XY")); err != nil {
		t.Fatalf("w2.Write: %v", err)
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	dat, err = io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(dat) != "ABXYo" {
		t.Fatalf("data = %q, expects %q", dat, "ABXYo")
	}
}
