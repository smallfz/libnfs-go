package nfs

import (
	"os"
	"syscall"
	"testing"
)

func TestNFS4errMapsSyscallErrors(t *testing.T) {
	cases := []struct {
		err    error
		status uint32
	}{
		{&os.PathError{Op: "remove", Path: "/x", Err: syscall.ENOTEMPTY}, NFS4ERR_NOTEMPTY},
		{&os.PathError{Op: "open", Path: "/x", Err: syscall.EISDIR}, NFS4ERR_ISDIR},
		{&os.PathError{Op: "open", Path: "/x", Err: syscall.ENOTDIR}, NFS4ERR_NOTDIR},
		{&os.PathError{Op: "write", Path: "/x", Err: syscall.ENOSPC}, NFS4ERR_NOSPC},
		{&os.PathError{Op: "write", Path: "/x", Err: syscall.EROFS}, NFS4ERR_ROFS},
		{&os.PathError{Op: "read", Path: "/x", Err: syscall.EINVAL}, NFS4ERR_INVAL},
	}
	for _, tc := range cases {
		if got := NFS4err(tc.err); got != tc.status {
			t.Fatalf("NFS4err(%v) = %d, expects %d", tc.err, got, tc.status)
		}
	}
}
