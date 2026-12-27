package implv4

import (
	"bytes"
	"io"
	"math"
	"os"
	"testing"

	"github.com/smallfz/libnfs-go/auth"
	"github.com/smallfz/libnfs-go/backend"
	"github.com/smallfz/libnfs-go/fs"
	"github.com/smallfz/libnfs-go/memfs"
	"github.com/smallfz/libnfs-go/nfs"
	"github.com/smallfz/libnfs-go/xdr"
)

type limitsRPCContext struct {
	reader *xdr.Reader
	writer *xdr.Writer
	vfs    fs.FS
	stat   nfs.StatService
}

func (x *limitsRPCContext) Reader() *xdr.Reader { return x.reader }
func (x *limitsRPCContext) Writer() *xdr.Writer { return x.writer }
func (x *limitsRPCContext) Authenticate(_, _ *nfs.Auth) (*nfs.Auth, error) {
	return nfs.NewEmptyAuth(), nil
}
func (x *limitsRPCContext) GetFS() fs.FS          { return x.vfs }
func (x *limitsRPCContext) Stat() nfs.StatService { return x.stat }

func newLimitsContext(t *testing.T) (*limitsRPCContext, *memfs.MemFS) {
	t.Helper()
	vfs := memfs.NewMemFS()
	sess := backend.New(func() fs.FS { return vfs }, auth.Null).CreateSession(nil)
	return &limitsRPCContext{
		reader: xdr.NewReader(bytes.NewReader(nil)),
		writer: xdr.NewWriter(bytes.NewBuffer(nil)),
		vfs:    vfs,
		stat:   sess.GetStatService(),
	}, vfs
}

func createTestFile(t *testing.T, vfs *memfs.MemFS, stat nfs.StatService) (string, uint32, fs.File) {
	t.Helper()
	f, err := vfs.OpenFile("/test.txt", os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := f.Write([]byte("0123456789")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	seqId := stat.AddOpenedFile("/test.txt", f)
	return "/test.txt", seqId, f
}

func TestReadClampsToMaxRead(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	vfs.Attributes().MaxRead = 4
	_, seqId, f := createTestFile(t, vfs, ctx.stat)
	defer f.Close()

	res, err := read(ctx, &nfs.READ4args{
		StateId: &nfs.StateId4{SeqId: seqId},
		Count:   100,
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if res.Status != nfs.NFS4_OK {
		t.Fatalf("status = %d, expects NFS4_OK", res.Status)
	}
	if len(res.Ok.Data) != 4 || string(res.Ok.Data) != "0123" {
		t.Fatalf("data = %q, expects %q", res.Ok.Data, "0123")
	}
}

func TestReadRejectsOverflowOffset(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	_, seqId, f := createTestFile(t, vfs, ctx.stat)
	defer f.Close()

	res, err := read(ctx, &nfs.READ4args{
		StateId: &nfs.StateId4{SeqId: seqId},
		Offset:  math.MaxUint64,
		Count:   1,
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if res.Status != nfs.NFS4ERR_INVAL {
		t.Fatalf("status = %d, expects NFS4ERR_INVAL", res.Status)
	}
}

func TestWriteClampsToMaxWrite(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	vfs.Attributes().MaxWrite = 4
	_, seqId, f := createTestFile(t, vfs, ctx.stat)

	res, err := write(ctx, &nfs.WRITE4args{
		StateId: &nfs.StateId4{SeqId: seqId},
		Offset:  2,
		Data:    []byte("abcdefghij"),
	})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if res.Status != nfs.NFS4_OK {
		t.Fatalf("status = %d, expects NFS4_OK", res.Status)
	}
	if res.Ok.Count != 4 {
		t.Fatalf("count = %d, expects 4", res.Ok.Count)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	rf, err := vfs.Open("/test.txt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rf.Close()
	dat, err := io.ReadAll(rf)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(dat) != "01abcd6789" {
		t.Fatalf("file data = %q, expects %q", dat, "01abcd6789")
	}
}

func TestWriteRejectsOverflowOffset(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	_, seqId, f := createTestFile(t, vfs, ctx.stat)
	defer f.Close()

	res, err := write(ctx, &nfs.WRITE4args{
		StateId: &nfs.StateId4{SeqId: seqId},
		Offset:  math.MaxUint64,
		Data:    []byte("x"),
	})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if res.Status != nfs.NFS4ERR_INVAL {
		t.Fatalf("status = %d, expects NFS4ERR_INVAL", res.Status)
	}
}

func TestSetAttrRejectsMissingAttrs(t *testing.T) {
	ctx, _ := newLimitsContext(t)
	res, err := setAttr(ctx, &nfs.SETATTR4args{})
	if err != nil {
		t.Fatalf("setAttr: %v", err)
	}
	if res.Status != nfs.NFS4ERR_INVAL {
		t.Fatalf("status = %d, expects NFS4ERR_INVAL", res.Status)
	}
}

func TestRemoveNonEmptyDirectoryReturnsNFS4Error(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	if err := vfs.MkdirAll("/dir/child", 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	ctx.stat.SetCurrentHandle(vfs.GetRootHandle())

	res, err := remove(ctx, &nfs.REMOVE4args{Target: "dir"})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if res.Status != nfs.NFS4ERR_NOTEMPTY {
		t.Fatalf("status = %d, expects NFS4ERR_NOTEMPTY", res.Status)
	}
}
