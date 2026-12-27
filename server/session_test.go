package server

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/smallfz/libnfs-go/auth"
	"github.com/smallfz/libnfs-go/backend"
	"github.com/smallfz/libnfs-go/fs"
	"github.com/smallfz/libnfs-go/memfs"
)

func TestSessionRejectsOversizedRecord(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	b := backend.New(func() fs.FS { return memfs.NewMemFS() }, auth.Null)
	done := make(chan error, 1)
	go func() {
		done <- handleSession(context.Background(), b, server)
	}()

	// A record header declaring more than the maximum allowed size.
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, (1<<31)|(maxRPCRecordSize+1))
	if _, err := client.Write(buf); err != nil {
		t.Fatalf("Write: %v", err)
	}

	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("handleSession: expects error for oversized record")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handleSession did not reject oversized record")
	}
}
