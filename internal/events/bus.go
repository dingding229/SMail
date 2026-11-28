// Package events 提供进程内有界事件重放和 SSE 连接管理。
package events

import (
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

const historySize = 1000
const connectionLimit = 5

type Entry struct {
	ID   uint64
	Name string
	Data json.RawMessage
}
type Cursor struct {
	ID                uint64
	Provided, Invalid bool
}
type connection struct{ done chan struct{} }

type Bus struct {
	mu                           sync.Mutex
	entries                      []Entry
	first, size                  int
	last                         uint64
	changed                      chan struct{}
	closed                       bool
	connections                  map[[32]byte][]*connection
	pending                      map[string]*pendingEvent
	folderWindow, progressWindow time.Duration
	progressLast                 time.Time
}

type pendingEvent struct {
	entry Entry
	timer *time.Timer
}

func New() *Bus { return newBus(historySize, time.Second, 500*time.Millisecond) }
func newBus(capacity int, folder, progress time.Duration) *Bus {
	return &Bus{entries: make([]Entry, capacity), last: uint64(time.Now().UnixMicro()), changed: make(chan struct{}),
		connections: make(map[[32]byte][]*connection), pending: make(map[string]*pendingEvent), folderWindow: folder, progressWindow: progress}
}

func (b *Bus) publish(entry Entry) {
	b.last++
	entry.ID = b.last
	index := (b.first + b.size) % len(b.entries)
	b.entries[index] = entry
	if b.size == len(b.entries) {
		b.first = (b.first + 1) % len(b.entries)
	} else {
		b.size++
	}
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *Bus) emit(name, key string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	entry := Entry{Name: name, Data: raw}
	var window time.Duration
	switch name {
	case "folder.updated":
		window = b.folderWindow
	case "sync.progress":
		// 全局最多每 500ms 发一条；窗口内始终保留最新进度。
		key = "progress"
		window = b.progressWindow - time.Since(b.progressLast)
		if window <= 0 && b.pending[key] == nil {
			b.progressLast = time.Now()
			b.publish(entry)
			return
		}
	default:
		b.publish(entry)
		return
	}
	if pending := b.pending[key]; pending != nil {
		pending.entry = entry
		return
	}
	pending := &pendingEvent{entry: entry}
	pending.timer = time.AfterFunc(max(window, 0), func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.closed || b.pending[key] != pending {
			return
		}
		delete(b.pending, key)
		if pending.entry.Name == "sync.progress" {
			b.progressLast = time.Now()
		}
		b.publish(pending.entry)
	})
	b.pending[key] = pending
}

// Open 注册连接并原子确定起始游标；只存储会话令牌散列。
func (b *Bus) Open(token string, cursor Cursor) (*Stream, error) {
	key := sha256.Sum256([]byte(token))
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrClosed
	}
	connections := b.connections[key]
	if len(connections) >= connectionLimit {
		close(connections[0].done)
		connections = connections[1:]
	}
	conn := &connection{done: make(chan struct{})}
	b.connections[key] = append(connections, conn)
	if !cursor.Provided {
		cursor.ID = b.last
	}
	return &Stream{bus: b, key: key, conn: conn, cursor: cursor}, nil
}

func (b *Bus) CloseSession(token string) {
	key := sha256.Sum256([]byte(token))
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, conn := range b.connections[key] {
		close(conn.done)
	}
	delete(b.connections, key)
}

// RevokeSessions 立即断开旧会话的事件流，但保留事件总线给新登录使用。
func (b *Bus) RevokeSessions() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.revokeSessions()
}
func (b *Bus) revokeSessions() {
	for _, group := range b.connections {
		for _, conn := range group {
			close(conn.done)
		}
	}
	clear(b.connections)
}

func (b *Bus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for _, event := range b.pending {
		event.timer.Stop()
	}
	b.pending = nil
	b.revokeSessions()
}

type Stream struct {
	bus    *Bus
	key    [32]byte
	conn   *connection
	cursor Cursor
}

func (s *Stream) Done() <-chan struct{} { return s.conn.done }
func (s *Stream) Close() {
	b := s.bus
	b.mu.Lock()
	defer b.mu.Unlock()
	group := b.connections[s.key]
	for i, conn := range group {
		if conn == s.conn {
			close(conn.done)
			group = append(group[:i], group[i+1:]...)
			if len(group) == 0 {
				delete(b.connections, s.key)
			} else {
				b.connections[s.key] = group
			}
			return
		}
	}
}

// Read 返回可读条目和一个在有更新时关闭的通道；慢客户端最多复制 1000 条。
func (s *Stream) Read() ([]Entry, <-chan struct{}) {
	b := s.bus
	b.mu.Lock()
	defer b.mu.Unlock()
	oldest := b.last
	if b.size > 0 {
		oldest = b.entries[b.first].ID
	}
	if s.cursor.Invalid || s.cursor.ID > b.last || s.cursor.ID < oldest && oldest-s.cursor.ID > 1 {
		s.cursor = Cursor{ID: b.last}
		return []Entry{{ID: b.last, Name: "reset", Data: json.RawMessage(`{}`)}}, b.changed
	}
	var out []Entry
	for i := 0; i < b.size; i++ {
		entry := b.entries[(b.first+i)%len(b.entries)]
		if entry.ID > s.cursor.ID {
			out = append(out, entry)
		}
	}
	s.cursor.ID = b.last
	return out, b.changed
}
