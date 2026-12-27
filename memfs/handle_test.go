package memfs

import (
	"os"
	"testing"
)

func TestResolveHandleRejectsShortHandles(t *testing.T) {
	vfs := NewMemFS()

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
