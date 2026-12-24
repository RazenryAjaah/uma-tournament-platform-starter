package realtime

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Event matches the canonical realtime event contract in docs/architecture/REALTIME_ARCHITECTURE.md.
type Event struct {
	EventID      string    `json:"event_id"`
	Type         string    `json:"type"`
	TournamentID string    `json:"tournament_id"`
	EntityID     string    `json:"entity_id"`
	Version      int64     `json:"version"`
	OccurredAt   time.Time `json:"occurred_at"`
	Payload      any       `json:"payload"`
}

type subscriber struct {
	send chan []byte
}

// Hub manages tournament-scoped WebSocket broadcast channels (post-commit notifications only;
// PostgreSQL and REST API remain the single authoritative source of truth).
type Hub struct {
	mu      sync.RWMutex
	rooms   map[string]map[*subscriber]struct{}
	seq     atomic.Int64
	logger  *slog.Logger
	origins map[string]struct{}
}

// NewHub creates a WebSocket broadcast hub restricted to allowedOrigins (when Origin header is sent).
func NewHub(logger *slog.Logger, allowedOrigins []string) *Hub {
	origins := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		origins[o] = struct{}{}
	}
	return &Hub{
		rooms:   make(map[string]map[*subscriber]struct{}),
		logger:  logger,
		origins: origins,
	}
}

// Publish broadcasts a post-commit event to all subscribers listening on roomKey (e.g. tournament slug).
func (h *Hub) Publish(roomKey, eventType, tournamentID, entityID string, payload any) {
	if h == nil || roomKey == "" {
		return
	}

	evt := Event{
		EventID:      newEventID(),
		Type:         eventType,
		TournamentID: tournamentID,
		EntityID:     entityID,
		Version:      h.seq.Add(1),
		OccurredAt:   time.Now().UTC(),
		Payload:      payload,
	}

	data, err := json.Marshal(evt)
	if err != nil {
		return
	}

	h.mu.RLock()
	subs := h.rooms[roomKey]
	for sub := range subs {
		select {
		case sub.send <- data:
		default:
			// Slow consumer; client will resync via REST on reconnect or version gap.
		}
	}
	h.mu.RUnlock()
}

// ServePublicWS upgrades an HTTP connection to an RFC 6455 read-only public WebSocket stream.
func (h *Hub) ServePublicWS(w http.ResponseWriter, r *http.Request, roomKey string) {
	origin := r.Header.Get("Origin")
	if origin != "" && len(h.origins) > 0 {
		if _, ok := h.origins[origin]; !ok {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
	}

	if !headerContainsToken(r.Header.Get("Connection"), "upgrade") ||
		!strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		http.Error(w, "websocket upgrade required", http.StatusUpgradeRequired)
		return
	}

	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket hijacking unsupported", http.StatusInternalServerError)
		return
	}

	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	// Clear deadlines inherited from http.Server ReadTimeout/WriteTimeout so long-lived WebSocket streams stay open.
	_ = conn.SetDeadline(time.Time{})

	accept := computeAcceptKey(key)
	response := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := rw.WriteString(response); err != nil {
		return
	}
	if err := rw.Flush(); err != nil {
		return
	}

	sub := &subscriber{send: make(chan []byte, 32)}
	h.addSubscriber(roomKey, sub)
	defer h.removeSubscriber(roomKey, sub)

	done := make(chan struct{})
	go readLoop(conn, rw.Reader, done)

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case msg := <-sub.send:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := writeFrame(conn, 0x1, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := writeFrame(conn, 0x9, []byte("ping")); err != nil {
				return
			}
		}
	}
}

func (h *Hub) addSubscriber(roomKey string, sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[roomKey] == nil {
		h.rooms[roomKey] = make(map[*subscriber]struct{})
	}
	h.rooms[roomKey][sub] = struct{}{}
}

func (h *Hub) removeSubscriber(roomKey string, sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs, ok := h.rooms[roomKey]; ok {
		delete(subs, sub)
		if len(subs) == 0 {
			delete(h.rooms, roomKey)
		}
	}
}

func computeAcceptKey(key string) string {
	sum := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func writeFrame(conn net.Conn, opcode byte, payload []byte) error {
	var header []byte
	header = append(header, 0x80|opcode)
	n := len(payload)
	switch {
	case n < 126:
		header = append(header, byte(n))
	case n <= 65535:
		header = append(header, 126, byte(n>>8), byte(n))
	default:
		header = append(header, 127)
		var lenBuf [8]byte
		binary.BigEndian.PutUint64(lenBuf[:], uint64(n))
		header = append(header, lenBuf[:]...)
	}
	if _, err := conn.Write(header); err != nil {
		return err
	}
	if n > 0 {
		if _, err := conn.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func readLoop(conn net.Conn, r *bufio.Reader, done chan struct{}) {
	defer close(done)
	for {
		b0, err := r.ReadByte()
		if err != nil {
			return
		}
		b1, err := r.ReadByte()
		if err != nil {
			return
		}
		opcode := b0 & 0x0f
		masked := (b1 & 0x80) != 0
		payloadLen := uint64(b1 & 0x7f)
		switch payloadLen {
		case 126:
			var buf [2]byte
			if _, err := r.Read(buf[:]); err != nil {
				return
			}
			payloadLen = uint64(binary.BigEndian.Uint16(buf[:]))
		case 127:
			var buf [8]byte
			if _, err := r.Read(buf[:]); err != nil {
				return
			}
			payloadLen = binary.BigEndian.Uint64(buf[:])
		}
		if payloadLen > 4096 {
			return
		}
		var maskKey [4]byte
		if masked {
			if _, err := r.Read(maskKey[:]); err != nil {
				return
			}
		}
		if payloadLen > 0 {
			discard := make([]byte, payloadLen)
			if _, err := r.Read(discard); err != nil {
				return
			}
		}
		if opcode == 0x8 { // Close frame
			_ = writeFrame(conn, 0x8, nil)
			return
		}
		if opcode == 0x9 { // Ping -> Pong
			_ = writeFrame(conn, 0xA, nil)
		}
	}
}

func headerContainsToken(headerVal, token string) bool {
	for _, part := range strings.Split(headerVal, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}
	return false
}

func newEventID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "evt_fallback"
	}
	return "evt_" + hex.EncodeToString(b[:])
}
