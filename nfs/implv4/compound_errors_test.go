package implv4

import (
	"bytes"
	"testing"

	"github.com/smallfz/libnfs-go/auth"
	"github.com/smallfz/libnfs-go/backend"
	"github.com/smallfz/libnfs-go/fs"
	"github.com/smallfz/libnfs-go/memfs"
	"github.com/smallfz/libnfs-go/nfs"
	"github.com/smallfz/libnfs-go/xdr"
)

type compoundTestContext struct {
	reader *xdr.Reader
	writer *xdr.Writer
	vfs    fs.FS
	stat   nfs.StatService
}

func (x *compoundTestContext) Reader() *xdr.Reader { return x.reader }
func (x *compoundTestContext) Writer() *xdr.Writer { return x.writer }
func (x *compoundTestContext) Authenticate(_, _ *nfs.Auth) (*nfs.Auth, error) {
	return nfs.NewEmptyAuth(), nil
}
func (x *compoundTestContext) GetFS() fs.FS          { return x.vfs }
func (x *compoundTestContext) Stat() nfs.StatService { return x.stat }

type compoundOpBuilder func(w *xdr.Writer)

func opnum(op uint32) compoundOpBuilder {
	return func(w *xdr.Writer) {
		w.WriteUint32(op)
	}
}

func lookupOp(name string) compoundOpBuilder {
	return func(w *xdr.Writer) {
		w.WriteUint32(nfs.OP4_LOOKUP)
		w.WriteAny(name)
	}
}

func callCompoundWithOps(t *testing.T, minor uint32, ops ...compoundOpBuilder) *xdr.Reader {
	t.Helper()

	args := bytes.NewBuffer(nil)
	w := xdr.NewWriter(args)
	w.WriteAny("")
	w.WriteUint32(minor)
	w.WriteUint32(uint32(len(ops)))
	for _, op := range ops {
		op(w)
	}

	vfs := memfs.NewMemFS()
	sess := backend.New(func() fs.FS { return vfs }, auth.Null).CreateSession(nil)
	reply := bytes.NewBuffer(nil)
	ctx := &compoundTestContext{
		reader: xdr.NewReader(args),
		writer: xdr.NewWriter(reply),
		vfs:    vfs,
		stat:   sess.GetStatService(),
	}

	h := &nfs.RPCMsgCall{
		Xid:     0x11223344,
		MsgType: nfs.RPC_CALL,
		Vers:    4,
		Proc:    nfs.PROC4_COMPOUND,
	}
	if _, err := Compound(h, ctx); err != nil {
		t.Fatalf("Compound: %v", err)
	}
	return xdr.NewReader(reply)
}

type compoundOpResult struct {
	op     uint32
	status uint32
}

func readCompoundReply(t *testing.T, reader *xdr.Reader) (uint32, string, []compoundOpResult) {
	t.Helper()

	if _, err := reader.ReadUint32(); err != nil {
		t.Fatalf("xid: %v", err)
	}
	msgType, err := reader.ReadUint32()
	if err != nil {
		t.Fatalf("msg type: %v", err)
	}
	if msgType != xdr.RPC_REPLY {
		t.Fatalf("msg type = %d, expects RPC_REPLY", msgType)
	}
	replyStat, err := reader.ReadUint32()
	if err != nil {
		t.Fatalf("reply stat: %v", err)
	}
	if replyStat != nfs.MSG_ACCEPTED {
		t.Fatalf("reply stat = %d, expects MSG_ACCEPTED", replyStat)
	}
	verf := &nfs.Auth{}
	if _, err := reader.ReadAs(verf); err != nil {
		t.Fatalf("verifier: %v", err)
	}
	acceptStatus, err := reader.ReadUint32()
	if err != nil {
		t.Fatalf("accept status: %v", err)
	}
	if acceptStatus != nfs.ACCEPT_SUCCESS {
		t.Fatalf("accept status = %d, expects ACCEPT_SUCCESS", acceptStatus)
	}

	status, err := reader.ReadUint32()
	if err != nil {
		t.Fatalf("compound status: %v", err)
	}
	tag := ""
	if _, err := reader.ReadAs(&tag); err != nil {
		t.Fatalf("tag: %v", err)
	}
	opsCnt, err := reader.ReadUint32()
	if err != nil {
		t.Fatalf("results count: %v", err)
	}
	results := make([]compoundOpResult, 0, opsCnt)
	for i := uint32(0); i < opsCnt; i++ {
		op, err := reader.ReadUint32()
		if err != nil {
			t.Fatalf("result[%d] op: %v", i, err)
		}
		st, err := reader.ReadUint32()
		if err != nil {
			t.Fatalf("result[%d] status: %v", i, err)
		}
		results = append(results, compoundOpResult{op: op, status: st})
	}
	return status, tag, results
}

func TestCompoundUnhandledOperation(t *testing.T) {
	t.Run("known but unimplemented", func(t *testing.T) {
		reader := callCompoundWithOps(t, 0, opnum(nfs.OP4_PUTROOTFH), opnum(nfs.OP4_LOCK))
		status, _, results := readCompoundReply(t, reader)
		if status != nfs.NFS4ERR_NOTSUPP {
			t.Fatalf("compound status = %d, expects %d", status, nfs.NFS4ERR_NOTSUPP)
		}
		if len(results) != 2 {
			t.Fatalf("results count = %d, expects 2", len(results))
		}
		if results[0].op != nfs.OP4_PUTROOTFH || results[0].status != nfs.NFS4_OK {
			t.Fatalf("result 0 = %+v, expects putrootfh/NFS4_OK", results[0])
		}
		if results[1].op != nfs.OP4_LOCK || results[1].status != nfs.NFS4ERR_NOTSUPP {
			t.Fatalf("result 1 = %+v, expects lock/NFS4ERR_NOTSUPP", results[1])
		}
	})

	t.Run("unknown opnum", func(t *testing.T) {
		reader := callCompoundWithOps(t, 0, opnum(nfs.OP4_PUTROOTFH), opnum(1024))
		status, _, results := readCompoundReply(t, reader)
		if status != nfs.NFS4ERR_OP_ILLEGAL {
			t.Fatalf("compound status = %d, expects %d", status, nfs.NFS4ERR_OP_ILLEGAL)
		}
		if len(results) != 2 {
			t.Fatalf("results count = %d, expects 2", len(results))
		}
		if results[1].op != nfs.OP4_ILLEGAL || results[1].status != nfs.NFS4ERR_OP_ILLEGAL {
			t.Fatalf("result 1 = %+v, expects illegal/NFS4ERR_OP_ILLEGAL", results[1])
		}
	})
}

func TestCompoundStopsAfterFailedOperation(t *testing.T) {
	reader := callCompoundWithOps(
		t,
		0,
		opnum(nfs.OP4_PUTROOTFH),
		lookupOp("does-not-exist"),
		opnum(nfs.OP4_PUTROOTFH),
	)
	status, _, results := readCompoundReply(t, reader)
	if status != nfs.NFS4ERR_NOENT {
		t.Fatalf("compound status = %d, expects %d", status, nfs.NFS4ERR_NOENT)
	}
	if len(results) != 2 {
		t.Fatalf("results count = %d, expects 2", len(results))
	}
	if results[1].op != nfs.OP4_LOOKUP || results[1].status != nfs.NFS4ERR_NOENT {
		t.Fatalf("result 1 = %+v, expects lookup/NFS4ERR_NOENT", results[1])
	}
}

func TestCompoundRejectsUnsupportedMinorVersion(t *testing.T) {
	reader := callCompoundWithOps(t, 1, opnum(nfs.OP4_PUTROOTFH))
	status, tag, results := readCompoundReply(t, reader)
	if status != nfs.NFS4ERR_MINOR_VERS_MISMATCH {
		t.Fatalf("compound status = %d, expects %d", status, nfs.NFS4ERR_MINOR_VERS_MISMATCH)
	}
	if tag != "" {
		t.Fatalf("tag = %q, expects empty", tag)
	}
	if len(results) != 0 {
		t.Fatalf("results count = %d, expects 0", len(results))
	}
}
