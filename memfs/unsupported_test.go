package memfs

import (
	"os"
	"testing"
)

func TestMemFSUnsupportedLinkOperations(t *testing.T) {
	vfs := NewMemFS()
	if vfs.Attributes().LinkSupport {
		t.Fatalf("LinkSupport must be false when links are unsupported")
	}
	if vfs.Attributes().SymlinkSupport {
		t.Fatalf("SymlinkSupport must be false when symlinks are unsupported")
	}

	if err := vfs.Link("/a", "/b"); err == nil {
		t.Fatalf("Link: expects error")
	}
	if err := vfs.Symlink("/a", "/b"); err == nil {
		t.Fatalf("Symlink: expects error")
	}
	if _, err := vfs.Readlink("/a"); err == nil {
		t.Fatalf("Readlink: expects error")
	}
	if _, err := vfs.Readlink("/a"); !os.IsPermission(err) {
		t.Fatalf("Readlink: expects permission error, got %v", err)
	}
}
