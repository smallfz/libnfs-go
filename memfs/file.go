package memfs

import (
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/smallfz/libnfs-go/fs"
)

type fileOpenFlags struct {
	append bool
}

func (f *fileOpenFlags) String() string {
	return fmt.Sprintf("{append=%v}", f.append)
}

type memFile struct {
	mu     sync.Mutex
	s      *MemFS
	n      *memFsNode
	cur    int64
	closed bool
}

func newMemFile(s *MemFS, n *memFsNode, flag *fileOpenFlags) *memFile {
	cur := int64(0)
	if flag != nil && flag.append {
		cur = n.size
	}

	return &memFile{
		s:   s,
		n:   n,
		cur: cur,
	}
}

func (f *memFile) Name() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.s.lck.RLock()
	defer f.s.lck.RUnlock()

	return f.s.getFileInfo(f.n).name
}

func (f *memFile) Stat() (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.s.lck.RLock()
	defer f.s.lck.RUnlock()

	return f.s.getFileInfo(f.n), nil
}

func (f *memFile) Read(buff []byte) (int, error) {
	if len(buff) == 0 {
		return 0, nil
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.n.isDir {
		return 0, io.EOF
	}

	f.s.lck.RLock()
	data := f.s.readNodeDataLocked(f.n)
	f.s.lck.RUnlock()

	if f.cur < 0 || f.cur >= int64(len(data)) {
		return 0, io.EOF
	}

	count := copy(buff, data[f.cur:])
	f.cur += int64(count)
	return count, nil
}

func (f *memFile) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.n.isDir {
		return 0, io.EOF
	}

	f.s.lck.Lock()
	defer f.s.lck.Unlock()

	if f.cur < 0 || f.cur > MaxFileSize || int64(len(data)) > MaxFileSize-f.cur {
		return 0, fmt.Errorf("memfs: file too large")
	}

	cur := f.s.readNodeDataLocked(f.n)
	end := f.cur + int64(len(data))
	if int64(len(cur)) < end {
		cur = append(cur, make([]byte, end-int64(len(cur)))...)
	}

	count := copy(cur[f.cur:], data)
	if err := f.s.writeNodeDataLocked(f.n, cur); err != nil {
		return 0, err
	}

	f.cur += int64(count)
	return count, nil
}

func (f *memFile) Seek(offset int64, whence int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.n.isDir {
		return 0, io.EOF
	}

	f.s.lck.RLock()
	size := int64(len(f.s.readNodeDataLocked(f.n)))
	f.s.lck.RUnlock()

	var cur int64
	switch whence {
	case io.SeekStart:
		cur = offset
	case io.SeekCurrent:
		cur = f.cur + offset
	case io.SeekEnd:
		cur = size + offset
	default:
		return f.cur, fmt.Errorf("memfs: invalid whence: %d", whence)
	}

	if cur < 0 {
		return f.cur, fmt.Errorf("invalid seeking position")
	}

	f.cur = cur
	return f.cur, nil
}

func (f *memFile) Truncate() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.n.isDir {
		return io.EOF
	}

	f.s.lck.Lock()
	defer f.s.lck.Unlock()

	if f.cur < 0 || f.cur > MaxFileSize {
		return fmt.Errorf("memfs: file too large")
	}

	data := f.s.readNodeDataLocked(f.n)
	if f.cur > int64(len(data)) {
		// Growing the file fills the hole with zero bytes.
		data = append(data, make([]byte, f.cur-int64(len(data)))...)
	} else {
		data = data[:f.cur]
	}

	return f.s.writeNodeDataLocked(f.n, data)
}

func (f *memFile) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.closed {
		return os.ErrClosed
	}
	f.closed = true
	return nil
}

func (f *memFile) Sync() error {
	return nil
}

func (f *memFile) Readdir(n int) ([]fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.n.isDir {
		return nil, io.EOF
	}

	f.s.lck.RLock()
	defer f.s.lck.RUnlock()

	fiList := []fs.FileInfo{}
	for _, child := range f.n.children {
		fiList = append(fiList, f.s.getFileInfo(child))
	}
	return fiList, nil
}
