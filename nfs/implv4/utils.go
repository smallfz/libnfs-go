package implv4

import (
	"encoding/json"
	"strings"

	"github.com/smallfz/libnfs-go/fs"
	"github.com/smallfz/libnfs-go/nfs"
)

func toJson(v interface{}) string {
	d, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(d)
}

// validateName checks that name is a single path component accepted by the
// server's filesystem.
func validateName(vfs fs.FS, name string) uint32 {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return nfs.NFS4ERR_BADNAME
	}
	if max := vfs.Attributes().MaxName; max > 0 && uint32(len(name)) > max {
		return nfs.NFS4ERR_NAMETOOLONG
	}
	return nfs.NFS4_OK
}
