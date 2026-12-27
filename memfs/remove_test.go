package memfs

import (
	"io"
	"os"
	"testing"
)

func TestRemoveDeletesBackingStorage(t *testing.T) {
	vfs := NewMemFS()

	f, err := vfs.OpenFile("/leak", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := io.WriteString(f, "some data"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	vfs.lck.RLock()
	n, ok := vfs.getNode("/leak")
	if !ok {
		vfs.lck.RUnlock()
		t.Fatalf("node not found")
	}
	nodeID := n.nodeId
	vfs.lck.RUnlock()
	if nodeID == 0 {
		t.Fatalf("file has no backing storage node")
	}

	if err := vfs.Remove("/leak"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if got := vfs.store.Get(nodeID); got != nil {
		t.Fatalf("backing storage node %d still exists", nodeID)
	}
}
