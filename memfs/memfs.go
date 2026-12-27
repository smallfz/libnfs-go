// memfs includes an in-memory backend implementation for NFS server.
package memfs

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path"
	"sync"
	"time"

	"github.com/smallfz/libnfs-go/fs"
	"github.com/smallfz/libnfs-go/log"
)

const (
	InvalidId = 0xffffffffffffffff
)

type memFsNode struct {
	id       uint64
	name     string
	isDir    bool
	nodeId   uint64 // storage data-node id
	perm     os.FileMode
	uid      int
	gid      int
	aTime    time.Time
	cTime    time.Time
	mTime    time.Time
	size     int64
	children []*memFsNode
}

func (n *memFsNode) findChild(parts []string) (*memFsNode, bool) {
	if n.children == nil || !n.isDir {
		return nil, false
	}
	for _, child := range n.children {
		if child.name == parts[0] {
			if len(parts) == 1 {
				return child, true
			}
			return child.findChild(parts[1:])
		}
	}
	return nil, false
}

func (n *memFsNode) findPath(id uint64) ([]*memFsNode, bool) {
	if id == InvalidId {
		return nil, false
	}
	if id == n.id {
		return []*memFsNode{n}, true
	}
	if n.children == nil || !n.isDir {
		return nil, false
	}
	for _, child := range n.children {
		if arr, ok := child.findPath(id); ok {
			rs := []*memFsNode{n}
			rs = append(rs, arr...)
			return rs, true
		}
	}
	return nil, false
}

func (n *memFsNode) addChild(child *memFsNode) error {
	if !n.isDir {
		return os.ErrPermission
	}

	if n.children == nil {
		n.children = []*memFsNode{}
	}

	n.children = append(n.children, child)
	n.mTime = time.Now()

	return nil
}

func (n *memFsNode) removeChild(name string) (*memFsNode, bool) {
	if !n.isDir || n.children == nil {
		return nil, false
	}

	target := (*memFsNode)(nil)
	for _, child := range n.children {
		if child.name == name {
			target = child
			break
		}
	}

	if target == nil {
		return nil, false
	}

	cList := []*memFsNode{}
	for _, child := range n.children {
		if child.name != target.name {
			cList = append(cList, child)
		}
	}

	n.children = cList
	n.mTime = time.Now()

	return target, true
}

// -----

type MemFS struct {
	store      fs.Storage
	root       *memFsNode
	attributes fs.Attributes

	fileId uint64
	lck    sync.RWMutex
	idLck  sync.Mutex
}

func NewMemFS() *MemFS {
	store := NewStorage()
	return &MemFS{
		store: store,
		root: &memFsNode{
			id:    1000,
			name:  "",
			isDir: true,
			perm:  os.FileMode(0o755),
			cTime: time.Now(),
			mTime: time.Now(),
		},
		attributes: fs.Attributes{
			LinkSupport:     false,   // unsupported
			SymlinkSupport:  false,   // unsupported
			ChownRestricted: false,   // allow chown in memfs
			MaxName:         255,     // common value
			MaxRead:         1048576, // common value
			MaxWrite:        1048576, // common value
			NoTrunc:         false,
		},
	}
}

func (s *MemFS) nextId() uint64 {
	s.idLck.Lock()
	defer s.idLck.Unlock()

	if s.fileId < 1000 {
		s.fileId = 1000
	}

	s.fileId++
	return s.fileId
}

func (s *MemFS) getFileInfo(n *memFsNode) *fileInfo {
	nlinks := 1
	if n.isDir {
		nlinks += 1
	}
	if n.isDir && n.children != nil {
		nlinks += len(n.children)
	}
	return &fileInfo{
		id:       n.id,
		name:     path.Base(n.name),
		perm:     n.perm,
		uid:      uint32(n.uid),
		gid:      uint32(n.gid),
		size:     n.size,
		modTime:  n.mTime,
		aTime:    n.aTime,
		cTime:    n.cTime,
		isDir:    n.isDir,
		numLinks: nlinks,
	}
}

// getNode must be called with s.lck held.
func (s *MemFS) getNode(name string) (*memFsNode, bool) {
	parts := fs.BreakAll(name)
	if len(parts) <= 0 {
		return s.root, true
	}
	return s.root.findChild(parts)
}

func (s *MemFS) findNodes(prefix string) []*memFsNode {
	rs := []*memFsNode{}
	n, found := s.getNode(prefix)
	if !found {
		return rs
	}
	if n.isDir && n.children != nil {
		rs = append(rs, n.children...)
	}
	return rs
}

// readNodeDataLocked returns the current data for n. Caller must hold s.lck.
func (s *MemFS) readNodeDataLocked(n *memFsNode) []byte {
	if n == nil || n.nodeId == 0 {
		return nil
	}
	dn := s.store.Get(n.nodeId)
	if dn == nil {
		return nil
	}
	data, err := io.ReadAll(dn.Reader())
	if err != nil {
		return nil
	}
	return data
}

// writeNodeDataLocked replaces the contents of n with data. Caller must hold s.lck.
func (s *MemFS) writeNodeDataLocked(n *memFsNode, data []byte) error {
	src := bytes.NewReader(data)
	if n.nodeId == 0 || s.store.Get(n.nodeId) == nil {
		id, err := s.store.Create(src)
		if err != nil {
			return err
		}
		n.nodeId = id
	} else {
		if _, err := s.store.Update(n.nodeId, src); err != nil {
			return err
		}
	}

	now := time.Now()
	n.aTime = now
	n.mTime = now
	n.cTime = now
	n.size = int64(len(data))
	return nil
}

func (s *MemFS) SetCreds(creds fs.Creds) {}

func (s *MemFS) Open(name string) (fs.File, error) {
	return s.OpenFile(name, os.O_RDONLY, os.FileMode(0o644))
}

func (s *MemFS) OpenFile(name string, flag int, perm os.FileMode) (fs.File, error) {
	s.lck.Lock()
	defer s.lck.Unlock()

	parts := fs.BreakAll(name)

	autoCreate := (flag & os.O_CREATE) > 0
	overwrite := (flag & os.O_EXCL) == 0

	n, found := s.getNode(name)
	if !found {
		if !autoCreate {
			return nil, os.ErrNotExist
		}

		folderPath := fs.Abs(fs.Join(parts[:len(parts)-1]...))
		folder, found := s.getNode(folderPath)
		if !found {
			return nil, os.ErrPermission
		}

		baseName := parts[len(parts)-1]

		n := &memFsNode{
			id:    s.nextId(),
			name:  baseName,
			isDir: false,
			perm:  perm,
			cTime: time.Now(),
			mTime: time.Now(),
		}
		if err := folder.addChild(n); err != nil {
			return nil, err
		}

		log.Printf("MemFS.OpenFile: new file(name=%s) created.", baseName)

		flags := &fileOpenFlags{
			append: (flag & os.O_APPEND) > 0,
		}
		return newMemFile(s, n, flags), nil

	}

	flagW := os.O_WRONLY | os.O_RDWR | os.O_APPEND | os.O_TRUNC | os.O_CREATE
	writing := (flag & flagW) > 0
	if writing && !overwrite {
		return nil, os.ErrExist
	}

	log.Printf("MemFS.OpenFile: flag = %v", flag)
	log.Printf("  O_RDONLY: %v", os.O_RDONLY&flag)
	log.Printf("  O_WRONLY: %v", os.O_WRONLY&flag)
	log.Printf("  O_RDWR: %v", os.O_RDWR&flag)
	log.Printf("  O_APPEND: %v", os.O_APPEND&flag)
	log.Printf("  O_CREATE: %v", os.O_CREATE&flag)
	log.Printf("  O_EXCL: %v", os.O_EXCL&flag)
	log.Printf("  O_SYNC: %v", os.O_SYNC&flag)
	log.Printf("  O_TRUNC: %v", os.O_TRUNC&flag)

	trunc := (flag & os.O_TRUNC) > 0
	if trunc {
		if n.nodeId != 0 || n.size != 0 {
			if err := s.writeNodeDataLocked(n, nil); err != nil {
				return nil, err
			}
		} else {
			n.size = 0
		}
	}

	flags := &fileOpenFlags{
		append: (flag & os.O_APPEND) > 0,
	}

	return newMemFile(s, n, flags), nil
}

func (s *MemFS) Stat(name string) (fs.FileInfo, error) {
	s.lck.RLock()
	defer s.lck.RUnlock()

	n, found := s.getNode(name)
	if !found {
		return nil, os.ErrNotExist
	}
	return s.getFileInfo(n), nil
}

func (s *MemFS) Chmod(name string, perm os.FileMode) error {
	s.lck.Lock()
	defer s.lck.Unlock()

	n, found := s.getNode(name)
	if !found {
		return os.ErrNotExist
	}

	mask := (uint32(1) << 24) - 1
	p := uint32(perm) & mask

	typ := ((uint32(1) << 8) - 1) << 24
	typ = typ & uint32(n.perm)

	n.perm = os.FileMode(typ | p)

	n.mTime = time.Now()
	n.cTime = time.Now()
	return nil
}

func (s *MemFS) Rename(oldName, newName string) error {
	s.lck.Lock()
	defer s.lck.Unlock()

	name := fs.Abs(oldName)
	newName = fs.Abs(newName)

	if name == fs.ROOT || newName == fs.ROOT || name == newName {
		return os.ErrPermission
	}

	folder, _ := path.Split(name)
	folderDst, _ := path.Split(newName)

	if folder != folderDst {
		return os.ErrPermission
	}

	if _, found := s.getNode(newName); found {
		return os.ErrExist
	}

	n, found := s.getNode(name)
	if !found {
		return os.ErrNotExist
	} else {
		n.name = fs.Base(newName)
	}

	return nil
}

func (s *MemFS) Remove(name string) error {
	s.lck.Lock()
	defer s.lck.Unlock()

	name = fs.Abs(name)

	if name == fs.ROOT {
		return os.ErrPermission
	}

	nHit, found := s.getNode(name)
	if !found {
		return os.ErrNotExist
	}

	if nHit.isDir {
		if nHit.children != nil && len(nHit.children) > 0 {
			// has children, no cascading removing allowed
			return os.ErrExist
		}
	}

	folderPath := fs.Dir(name)
	folder, found := s.getNode(folderPath)
	if !found {
		return os.ErrPermission
	}

	if _, ok := folder.removeChild(fs.Base(name)); !ok {
		return os.ErrNotExist
	}

	if !nHit.isDir && nHit.nodeId != 0 {
		s.store.Delete(nHit.nodeId)
		nHit.nodeId = 0
		nHit.size = 0
	}

	return nil
}

func (s *MemFS) MkdirAll(name string, perm os.FileMode) error {
	s.lck.Lock()
	defer s.lck.Unlock()

	return s.mkdirAllLocked(name, perm)
}

func (s *MemFS) mkdirAllLocked(name string, perm os.FileMode) error {
	name = fs.Abs(name)

	if name == fs.ROOT {
		return nil
	}

	n, found := s.getNode(name)
	if found {
		return os.ErrExist
	}

	folderPath := fs.Dir(name)
	folder, found := s.getNode(folderPath)
	if !found {
		if err := s.mkdirAllLocked(folderPath, perm); err != nil {
			if !os.IsExist(err) {
				return err
			}
		}
		folder, found = s.getNode(folderPath)
		if !found {
			// looks like failed creating parent.
			return os.ErrPermission
		}
	}

	n = &memFsNode{
		id:    s.nextId(),
		name:  fs.Base(name),
		isDir: true,
		perm:  perm,
		cTime: time.Now(),
		mTime: time.Now(),
	}
	folder.addChild(n)

	return nil
}

func (s *MemFS) GetFileId(fi fs.FileInfo) uint64 {
	switch i := fi.(type) {
	case *fileInfo:
		return i.id
	}
	return InvalidId
}

func (s *MemFS) GetHandle(fi fs.FileInfo) ([]byte, error) {
	id := s.GetFileId(fi)
	if id == InvalidId {
		return nil, os.ErrNotExist
	}
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, id)
	return buf, nil
}

func (s *MemFS) GetRootHandle() []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, s.root.id)
	return buf
}

// ResolveHandle resolves a file-handle(eg. nfs_fh4) to a full path name.
func (s *MemFS) ResolveHandle(fh []byte) (string, error) {
	if len(fh) < 8 {
		return "", os.ErrNotExist
	}

	id := binary.BigEndian.Uint64(fh[:8])

	s.lck.RLock()
	defer s.lck.RUnlock()

	rs, ok := s.root.findPath(id)
	if !ok {
		return "", os.ErrNotExist
	}

	parts := []string{}
	for _, n := range rs {
		parts = append(parts, n.name)
	}

	return fs.Abs(fs.Join(parts...)), nil
}

func (s *MemFS) Chown(name string, uid, gid int) error {
	s.lck.Lock()
	defer s.lck.Unlock()

	node, found := s.getNode(name)
	if !found {
		return os.ErrNotExist
	}
	node.uid = uid
	node.gid = gid
	return nil
}

func (s *MemFS) Link(oldName, newName string) error {
	log.Warn("TODO: memfs.Link not implemented")
	return os.ErrPermission
}

func (s *MemFS) Symlink(oldName, newName string) error {
	log.Warn("TODO: memfs.Symlink not implemented")
	return os.ErrPermission
}

func (s *MemFS) Readlink(name string) (string, error) {
	log.Warn("TODO: memfs.Readlink not implemented")
	return "", os.ErrPermission
}

func (s *MemFS) Attributes() *fs.Attributes {
	return &s.attributes
}
