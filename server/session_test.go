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
	"github.com/smallfz/libnfs-go/nfs"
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

func TestSessionReturnsUnexpectedEOF(t *testing.T) {
	client, server := net.Pipe()

	b := backend.New(func() fs.FS { return memfs.NewMemFS() }, auth.Null)
	done := make(chan error, 1)
	go func() {
		done <- handleSession(context.Background(), b, server)
	}()

	if _, err := client.Write([]byte{0, 0}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	client.Close()

	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("handleSession: expects error for truncated fragment header")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handleSession did not return on unexpected EOF")
	}
}

type panicBackend struct{}

func (panicBackend) CreateSession(nfs.SessionState) nfs.BackendSession {
	return panicSession{}
}

type panicSession struct{}

func (panicSession) Authentication() nfs.AuthenticationHandler { panic("boom") }
func (panicSession) GetFS() fs.FS                              { return nil }
func (panicSession) GetStatService() nfs.StatService           { return nil }
func (panicSession) Close() error                              { return nil }

func TestSessionRecoversFromPanic(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	done := make(chan error, 1)
	go func() {
		done <- handleSession(context.Background(), panicBackend{}, server)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("handleSession: expects error after panic")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("handleSession did not recover from panic")
	}
}
