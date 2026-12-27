package memfs

import (
	"fmt"
	"io"
	"os"
	"sync"
	"testing"
)

func TestMemFSConcurrentAccess(t *testing.T) {
	vfs := NewMemFS()
	if err := vfs.MkdirAll("/concurrent", 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	const workers = 16
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("/concurrent/file-%d", i)
			f, err := vfs.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o644)
			if err != nil {
				errCh <- err
				return
			}
			if _, err := io.WriteString(f, fmt.Sprintf("data-%d", i)); err != nil {
				f.Close()
				errCh <- err
				return
			}
			if err := f.Close(); err != nil {
				errCh <- err
				return
			}
			if _, err := vfs.Stat(name); err != nil {
				errCh <- err
				return
			}
			if _, err := vfs.ResolveHandle(vfs.GetRootHandle()); err != nil {
				errCh <- err
				return
			}
			d, err := vfs.Open("/concurrent")
			if err != nil {
				errCh <- err
				return
			}
			_, _ = d.Readdir(-1)
			d.Close()
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent operation: %v", err)
	}

	d, err := vfs.Open("/concurrent")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()
	entries, err := d.Readdir(-1)
	if err != nil {
		t.Fatalf("Readdir: %v", err)
	}
	if len(entries) != workers {
		t.Fatalf("entries = %d, expects %d", len(entries), workers)
	}
}
