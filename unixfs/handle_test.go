package unixfs_test

import (
	"io"
	"os"
	"testing"

	"github.com/smallfz/libnfs-go/unixfs"
)

func TestResolveHandleRejectsShortHandles(t *testing.T) {
	workdir := t.TempDir()
	vfs, err := unixfs.New(workdir)
	if err != nil {
		t.Fatalf("unixfs.New: %v", err)
	}

	for _, fh := range [][]byte{nil, {}, {0}, {0, 0, 0, 1}} {
		if _, err := vfs.ResolveHandle(fh); err == nil {
			t.Fatalf("ResolveHandle(%v): expects error for short handle", fh)
		} else if !os.IsNotExist(err) {
			t.Fatalf("ResolveHandle(%v): expects not-exist error, got %v", fh, err)
		}
	}

	root, err := vfs.ResolveHandle(vfs.GetRootHandle())
	if err != nil {
		t.Fatalf("ResolveHandle(root): %v", err)
	}
	if root != "/" {
		t.Fatalf("ResolveHandle(root) = %q, expects %q", root, "/")
	}
}

func TestFileTruncateAtCurrentOffset(t *testing.T) {
	workdir := t.TempDir()
	vfs, err := unixfs.New(workdir)
	if err != nil {
		t.Fatalf("unixfs.New: %v", err)
	}

	f, err := vfs.OpenFile("/truncate.txt", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := f.Write([]byte("hello world")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if _, err := f.Seek(5, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if err := f.Truncate(); err != nil {
		t.Fatalf("Truncate: %v", err)
	}

	fi, err := f.Stat()
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if fi.Size() != 5 {
		t.Fatalf("size = %d, expects 5", fi.Size())
	}

	if _, err := f.Seek(20, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if err := f.Truncate(); err != nil {
		t.Fatalf("Truncate grow: %v", err)
	}
	fi, err = f.Stat()
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if fi.Size() != 20 {
		t.Fatalf("size = %d, expects 20", fi.Size())
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
