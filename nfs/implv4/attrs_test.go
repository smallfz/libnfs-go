package implv4

import (
	"encoding/json"
	"io"
	"os"
	"testing"

	"github.com/smallfz/libnfs-go/log"
	"github.com/smallfz/libnfs-go/memfs"
)

func TestFAttr4Decoding(t *testing.T) {
	a0 := newFAttr4(
		[]uint32{1575194, 11575866},
		"AAAAAQAAAABiCghRAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAIgvZEdjdmJtOXliV0ZzTDNOeWN3PT0vc3JzL2RhdGEvc3IvNmQwOTNjNzgzZTg2MTFlYmI2MWVjYWU4YTgyOTA4MTUvU2NyZWVuc2hvdF8yMDIwMTIxNV8xMTMwMDJfY29tLmNoaW5hdW5pY29tLmdlYXNzaXN0YW50XzE2MDgwMDMyNjQuanBnAAAAAAAAAaYAAAGkAAAAAQAAAAEwAAAAAAAAATAAAAAAAAAAAAAAAAAAAAAAABAAAAAAAGIKCFEAAAAAAAAAAGIKCFEAAAAAAAAAAGIKCFEAAAAAAAAAAAAAAaY=",
	)

	a1 := newFAttr4(
		[]uint32{1575194, 11575866},
		"AAAAAQAAAABiCimLAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAHMvc3JzL2RhdGEvc3IvNmQwOTNjNzgzZTg2MTFlYmI2MWVjYWU4YTgyOTA4MTUvU2NyZWVuc2hvdF8yMDIwMTIxNV8xMTMwMDJfY29tLmNoaW5hdW5pY29tLmdlYXNzaXN0YW50XzE2MDgwMDMyNjQuanBnAAAAAAAAAAT0AAAB7QAAAAEAAAABMAAAAAAAAAEwAAAAAAAAAAAAAAAAAAAAAAAQAAAAAABiCimLAAAAAAAAAABiCimLAAAAAAAAAABiCimLAAAAAAAAAAAAAAT0",
	)

	if aa0, err := decodeFAttrs4(a0); err != nil {
		t.Fatalf("decodeFAttrs4(a0): %v", err)
	} else {
		if dat, err := json.MarshalIndent(aa0, "", "  "); err != nil {
			t.Fatalf("json.MarshalIndent: %v", err)
		} else {
			log.Println("aa0:")
			log.Println(string(dat))
		}
	}

	if aa1, err := decodeFAttrs4(a1); err != nil {
		t.Fatalf("decodeFAttrs4(a1): %v", err)
	} else {
		if dat, err := json.MarshalIndent(aa1, "", "  "); err != nil {
			t.Fatalf("json.MarshalIndent: %v", err)
		} else {
			log.Println("aa1:")
			log.Println(string(dat))
		}
	}
}

func TestFileInfoToAttrsOwnerGroup(t *testing.T) {
	vfs := memfs.NewMemFS()
	f, err := vfs.OpenFile("/owned", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := io.WriteString(f, "x"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := vfs.Chown("/owned", 1234, 5678); err != nil {
		t.Fatalf("Chown: %v", err)
	}
	fi, err := vfs.Stat("/owned")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	a := fileInfoToAttrs(vfs, "/owned", fi, map[int]bool{
		A_owner:       true,
		A_owner_group: true,
	})
	dec, err := decodeFAttrs4(a)
	if err != nil {
		t.Fatalf("decodeFAttrs4: %v", err)
	}
	if dec.Owner != "1234" || dec.OwnerGroup != "5678" {
		t.Fatalf("owner/group = %q/%q, expects 1234/5678", dec.Owner, dec.OwnerGroup)
	}
}
