package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// A minimal RFC 6455 client, just enough to open /ws, send text frames and
// read the echoes. It uses only the standard library so the bench module
// needs no dependencies. Fragmented messages are not supported: the server
// under test sends each reply as one frame.

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

const (
	opText  = 0x1
	opClose = 0x8
	opPing  = 0x9
	opPong  = 0xA
)

// maxClientFrame bounds what readFrame will allocate for one frame.
const maxClientFrame = 1 << 20

type wsConn struct {
	conn net.Conn
	br   *bufio.Reader
}

func (w *wsConn) Close() error { return w.conn.Close() }

// dialWS connects to <baseURL>/ws and completes the upgrade handshake,
// checking Sec-WebSocket-Accept.
func dialWS(ctx context.Context, baseURL string) (*wsConn, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*wsConn, error) {
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return fail(err)
	}
	key := base64.StdEncoding.EncodeToString(raw)
	req := fmt.Sprintf("GET /ws HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", u.Host, key)
	if _, err := io.WriteString(conn, req); err != nil {
		return fail(err)
	}
	br := bufio.NewReaderSize(conn, 1024)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		return fail(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return fail(fmt.Errorf("websocket upgrade got status %d", resp.StatusCode))
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	if resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		return fail(errors.New("websocket upgrade returned a wrong Sec-WebSocket-Accept"))
	}
	_ = conn.SetDeadline(time.Time{})
	return &wsConn{conn: conn, br: br}, nil
}

// writeFrame sends one final, masked frame in a single Write.
func writeFrame(w io.Writer, op byte, payload []byte) error {
	n := len(payload)
	buf := make([]byte, 0, 14+n)
	buf = append(buf, 0x80|op)
	switch {
	case n < 126:
		buf = append(buf, 0x80|byte(n))
	case n < 1<<16:
		buf = append(buf, 0x80|126, byte(n>>8), byte(n))
	default:
		buf = append(buf, 0x80|127)
		buf = binary.BigEndian.AppendUint64(buf, uint64(n))
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	buf = append(buf, mask[:]...)
	for i, b := range payload {
		buf = append(buf, b^mask[i%4])
	}
	_, err := w.Write(buf)
	return err
}

// readFrame reads one unmasked server frame.
func readFrame(br *bufio.Reader) (op byte, payload []byte, err error) {
	var hdr [2]byte
	if _, err = io.ReadFull(br, hdr[:]); err != nil {
		return 0, nil, err
	}
	op = hdr[0] & 0x0f
	n := uint64(hdr[1] & 0x7f)
	switch n {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(br, ext[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(br, ext[:]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(ext[:])
	}
	if n > maxClientFrame {
		return 0, nil, fmt.Errorf("websocket frame of %d bytes is over the client cap", n)
	}
	if hdr[1]&0x80 != 0 {
		return 0, nil, errors.New("server sent a masked frame")
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(br, payload); err != nil {
		return 0, nil, err
	}
	return op, payload, nil
}

// serve reads frames until the connection ends, answering pings so the
// server's keepalive does not drop an idle connection.
func (w *wsConn) serve() {
	for {
		op, p, err := readFrame(w.br)
		if err != nil || op == opClose {
			return
		}
		if op == opPing {
			if writeFrame(w.conn, opPong, p) != nil {
				return
			}
		}
	}
}
