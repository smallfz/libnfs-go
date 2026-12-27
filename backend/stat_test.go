package backend

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/smallfz/libnfs-go/memfs"
	"github.com/smallfz/libnfs-go/nfs"
)

func TestStatConcurrentAccess(t *testing.T) {
	vfs := memfs.NewMemFS()
	stat := new(Stat)

	const workers = 8
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				stat.SetCurrentHandle(nfs.FileHandle4{byte(i), byte(j)})
				_ = stat.CurrentHandle()
				stat.SetClientId(uint64(i + 1))
				_, _ = stat.ClientId()
				name := fmt.Sprintf("/file-%d-%d", i, j)
				f, err := vfs.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o644)
				if err != nil {
					t.Errorf("OpenFile: %v", err)
					return
				}
				seq := stat.AddOpenedFile(name, f)
				_ = stat.GetOpenedFile(seq)
				_ = stat.FindOpenedFiles(name)
				_ = stat.RemoveOpenedFile(seq)
				_ = f.Close()
			}
		}(i)
	}
	wg.Wait()
}
