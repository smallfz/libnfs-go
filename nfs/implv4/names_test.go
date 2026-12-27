package implv4

import (
	"strings"
	"testing"

	"github.com/smallfz/libnfs-go/memfs"
	"github.com/smallfz/libnfs-go/nfs"
)

func TestValidateName(t *testing.T) {
	vfs := memfs.NewMemFS()
	vfs.Attributes().MaxName = 4

	cases := []struct {
		name   string
		status uint32
	}{
		{"ok", nfs.NFS4_OK},
		{"toolong", nfs.NFS4ERR_NAMETOOLONG},
		{"", nfs.NFS4ERR_BADNAME},
		{".", nfs.NFS4ERR_BADNAME},
		{"..", nfs.NFS4ERR_BADNAME},
		{"a/b", nfs.NFS4ERR_BADNAME},
		{"a\x00b", nfs.NFS4ERR_BADNAME},
	}
	for _, tc := range cases {
		if got := validateName(vfs, tc.name); got != tc.status {
			t.Fatalf("validateName(%q) = %d, expects %d", tc.name, got, tc.status)
		}
	}
}

func TestLookupRejectsInvalidName(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	ctx.stat.SetCurrentHandle(vfs.GetRootHandle())

	res, err := lookup(ctx, &nfs.LOOKUP4args{ObjName: ".."})
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if res.Status != nfs.NFS4ERR_BADNAME {
		t.Fatalf("status = %d, expects NFS4ERR_BADNAME", res.Status)
	}
}

func TestRemoveRejectsNestedPath(t *testing.T) {
	ctx, vfs := newLimitsContext(t)
	ctx.stat.SetCurrentHandle(vfs.GetRootHandle())

	res, err := remove(ctx, &nfs.REMOVE4args{Target: "a/" + strings.Repeat("b", 1)})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if res.Status != nfs.NFS4ERR_BADNAME {
		t.Fatalf("status = %d, expects NFS4ERR_BADNAME", res.Status)
	}
}
