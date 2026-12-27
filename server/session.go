package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime/debug"
	"time"

	"github.com/smallfz/libnfs-go/log"
	"github.com/smallfz/libnfs-go/nfs"
	"github.com/smallfz/libnfs-go/xdr"
)

const (
	maxRPCRecordSize = 16 << 20 // 16 MiB
	sessionIOTimeout = 30 * time.Second
)

type SessionMux interface {
	HandleProc(*nfs.RPCMsgCall) (int, error)
}

type rpcHeader struct {
	Xid  uint32
	Type uint32
}

type Session struct {
	conn    net.Conn
	backend nfs.Backend
}

func (sess *Session) sendResponse(dat []byte) error {
	frag := uint32(len(dat)) | uint32(1<<31)
	writer := xdr.NewWriter(sess.conn)
	if _, err := writer.WriteUint32(frag); err != nil {
		return err
	}
	if _, err := writer.Write(dat); err != nil {
		return err
	}
	return nil
}

func (sess *Session) Conn() net.Conn {
	return sess.conn
}

func (sess *Session) Start(ctx context.Context) (err error) {
	conn := sess.conn
	defer func() {
		conn.Close()
		log.Debugf("Disconnected from %v.", conn.RemoteAddr())
	}()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("session panic: %v", r)
			log.Errorf("session panic: %v\n%s", r, debug.Stack())
		}
	}()

	backendSession := sess.backend.CreateSession(sess)
	defer backendSession.Close()

	auth := backendSession.Authentication()
	vfs := backendSession.GetFS()
	stat := backendSession.GetStatService()

	reader := xdr.NewReader(conn)

	for {
		// Idle connections may wait indefinitely for the next request, but
		// once a fragment header arrives the rest of the record must be read
		// promptly.
		frag, err := reader.ReadUint32()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("ReadUint32(frag): %w", err)
		}
		if err := conn.SetReadDeadline(time.Now().Add(sessionIOTimeout)); err != nil {
			return fmt.Errorf("SetReadDeadline: %w", err)
		}

		if frag&(1<<31) == 0 {
			return errors.New("(!)ignored: fragmented request")
		}

		headerSize := frag & ((1 << 31) - 1)
		if headerSize == 0 {
			return errors.New("empty rpc record")
		}
		if headerSize > maxRPCRecordSize {
			return fmt.Errorf(
				"rpc record too large: %d bytes (limit %d)",
				headerSize, maxRPCRecordSize,
			)
		}

		// Restrict decoding to the current RPC record so that malformed
		// lengths cannot consume bytes belonging to the next request.
		record := &io.LimitedReader{R: conn, N: int64(headerSize)}
		recordReader := xdr.NewReader(record)

		header := &nfs.RPCMsgCall{}
		if _, err := recordReader.ReadAs(header); err != nil {
			return fmt.Errorf("ReadAs(%T): %v", header, err)
		}

		if header.MsgType != nfs.RPC_CALL {
			return errors.New("expecting a rpc call message")
		}

		// log.Infof("header: %v", header)

		mux := (SessionMux)(nil)

		buff := bytes.NewBuffer([]byte{})
		writer := xdr.NewWriter(buff)

		switch header.Vers {
		case 4:
			mux = &Muxv4{
				reader: recordReader,
				writer: writer,
				auth:   auth,
				fs:     vfs,
				stat:   stat,
			}

		case 3:
			mux = &Mux{
				reader: recordReader,
				writer: writer,
				auth:   auth,
				fs:     vfs,
				stat:   stat,
			}

		default:
			seq := []interface{}{
				&nfs.RPCMsgReply{
					Xid:       header.Xid,
					MsgType:   nfs.RPC_REPLY,
					ReplyStat: nfs.MSG_ACCEPTED,
				},
				nfs.NewEmptyAuth(),
				nfs.ACCEPT_PROG_MISMATCH,
				uint32(3), // low:  v3
				uint32(4), // high: v4
			}
			for _, v := range seq {
				if _, err := writer.WriteAny(v); err != nil {
					return err
				}
			}
		}

		if mux != nil {
			if _, err := mux.HandleProc(header); err != nil {
				return fmt.Errorf("mux.HandlerProc(%d): %v", header.Proc, err)
			}
		} else {
			return errors.New("invalid rpc message: no suitable mux")
		}

		if err := conn.SetWriteDeadline(time.Now().Add(sessionIOTimeout)); err != nil {
			return fmt.Errorf("SetWriteDeadline: %w", err)
		}
		if err := sess.sendResponse(buff.Bytes()); err != nil {
			return fmt.Errorf("sendResponse: %v", err)
		}

		if record.N > 0 {
			log.Warnf("%d bytes unread.", record.N)
			if _, err := io.Copy(io.Discard, record); err != nil {
				return fmt.Errorf("discard unread record bytes: %w", err)
			}
		}

		if err := conn.SetReadDeadline(time.Time{}); err != nil {
			return fmt.Errorf("SetReadDeadline: %w", err)
		}
	}
}

func handleSession(ctx context.Context, backend nfs.Backend, conn net.Conn) error {
	sess := &Session{
		conn:    conn,
		backend: backend,
	}
	return sess.Start(ctx)
}
