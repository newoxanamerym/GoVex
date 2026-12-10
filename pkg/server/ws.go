package server

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	wsGUID         = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsWriteTimeout = 10 * time.Second
	wsMaxFrameSize = 256 << 10
)

func checkSameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// wsConn is a minimal, zero-dependency RFC 6455 WebSocket connection.
type wsConn struct {
	conn        net.Conn
	br          *bufio.Reader
	mu          sync.Mutex
	readTimeout time.Duration
}

func upgradeWebSocket(w http.ResponseWriter, r *http.Request) (*wsConn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("ws: missing Upgrade: websocket header")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, errors.New("ws: missing Sec-WebSocket-Key header")
	}

	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		if errors.Is(err, http.ErrNotSupported) {
			return nil, errors.New("ws: response writer does not support hijacking")
		}
		return nil, fmt.Errorf("ws: hijack: %w", err)
	}

	h := sha1.New()
	h.Write([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))

	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"

	if _, err := rw.WriteString(resp); err != nil {
		conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		conn.Close()
		return nil, err
	}

	return &wsConn{
		conn: conn,
		br:   rw.Reader,
	}, nil
}

// ReadText reads the next text message from the WebSocket client, handling ping/pong/close frames.
func (ws *wsConn) ReadText() ([]byte, error) {
	var full []byte
	var hdr [2]byte
	var ext2 [2]byte
	var ext8 [8]byte
	for {
		if ws.readTimeout > 0 {
			_ = ws.conn.SetReadDeadline(time.Now().Add(ws.readTimeout))
		}
		if _, err := io.ReadFull(ws.br, hdr[:]); err != nil {
			return nil, err
		}

		fin := hdr[0]&0x80 != 0
		opcode := hdr[0] & 0x0F
		masked := hdr[1]&0x80 != 0
		payloadLen := uint64(hdr[1] & 0x7F)

		switch payloadLen {
		case 126:
			if _, err := io.ReadFull(ws.br, ext2[:]); err != nil {
				return nil, err
			}
			payloadLen = uint64(binary.BigEndian.Uint16(ext2[:]))
		case 127:
			if _, err := io.ReadFull(ws.br, ext8[:]); err != nil {
				return nil, err
			}
			payloadLen = binary.BigEndian.Uint64(ext8[:])
		}

		var maskKey [4]byte
		if masked {
			if _, err := io.ReadFull(ws.br, maskKey[:]); err != nil {
				return nil, err
			}
		}

		// Guard against oversized single or fragmented incoming frames
		if payloadLen > wsMaxFrameSize || uint64(len(full))+payloadLen > wsMaxFrameSize {
			return nil, errors.New("ws: frame too large")
		}

		// RFC 6455 section 5.1: client-to-server frames must be masked.
		if !masked {
			_ = ws.writeFrame(0x8, []byte{0x03, 0xEA})
			return nil, errors.New("ws: unmasked client frame")
		}

		payload := make([]byte, payloadLen)
		if _, err := io.ReadFull(ws.br, payload); err != nil {
			return nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}

		switch opcode {
		case 0x8: // Close
			_ = ws.writeFrame(0x8, nil)
			return nil, io.EOF
		case 0x9: // Ping -> reply Pong
			_ = ws.writeFrame(0xA, payload)
			continue
		case 0xA: // Pong
			continue
		case 0x1, 0x0: // Text or continuation
			full = append(full, payload...)
			if fin {
				return full, nil
			}
		}
	}
}

// WriteText sends a text frame to the client.
func (ws *wsConn) WriteText(data []byte) error {
	return ws.writeFrame(0x1, data)
}

// WritePing sends a WebSocket Ping control frame for heartbeat liveness checks.
func (ws *wsConn) WritePing() error {
	return ws.writeFrame(0x9, nil)
}

// SetReadDeadline sets the read deadline on the underlying network connection.
func (ws *wsConn) SetReadDeadline(t time.Time) error {
	return ws.conn.SetReadDeadline(t)
}

// SetReadTimeout sets an inactivity timeout refreshed on every received frame (including Ping/Pong).
func (ws *wsConn) SetReadTimeout(d time.Duration) {
	ws.readTimeout = d
}

func (ws *wsConn) writeFrame(opcode byte, payload []byte) error {
	ws.mu.Lock()
	defer ws.mu.Unlock()

	_ = ws.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))

	var hdrBuf [10]byte
	hdrBuf[0] = 0x80 | opcode
	n := len(payload)
	hdrLen := 2
	switch {
	case n < 126:
		hdrBuf[1] = byte(n)
	case n < 65536:
		hdrBuf[1] = 126
		binary.BigEndian.PutUint16(hdrBuf[2:4], uint16(n))
		hdrLen = 4
	default:
		hdrBuf[1] = 127
		binary.BigEndian.PutUint64(hdrBuf[2:10], uint64(n))
		hdrLen = 10
	}

	if n == 0 {
		_, err := ws.conn.Write(hdrBuf[:hdrLen])
		return err
	}
	bufs := net.Buffers{hdrBuf[:hdrLen], payload}
	_, err := bufs.WriteTo(ws.conn)
	return err
}

func (ws *wsConn) Close() error {
	return ws.conn.Close()
}
