package engine

import (
	"strings"
	"sync"
	"time"
)

// LogEntry represents a structured runtime log line streamed to Windows & Android diagnostics UIs.
type LogEntry struct {
	ID        int64  `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`  // info | warn | error | debug
	Source    string `json:"source"` // core | sing-box | warp | shields | system
	Message   string `json:"message"`
}

// LogBuffer is a thread-safe bounded ring buffer with live subscriber fan-out.
type LogBuffer struct {
	mu      sync.RWMutex
	maxSize int
	nextID  int64
	entries []LogEntry
	subs    map[chan LogEntry]struct{}
}

// NewLogBuffer creates a bounded ring buffer holding up to maxSize recent entries.
func NewLogBuffer(maxSize int) *LogBuffer {
	if maxSize <= 0 {
		maxSize = 300
	}
	return &LogBuffer{
		maxSize: maxSize,
		entries: make([]LogEntry, 0, maxSize),
		subs:    make(map[chan LogEntry]struct{}),
	}
}

// Append records a log line and non-blockingly fans it out to WebSocket/mobile subscribers.
func (b *LogBuffer) Append(level, source, message string) LogEntry {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return LogEntry{}
	}
	if level == "" {
		level = "info"
	}
	if source == "" {
		source = "core"
	}

	b.mu.Lock()
	b.nextID++
	entry := LogEntry{
		ID:        b.nextID,
		Timestamp: time.Now().UTC().Format("15:04:05.000"),
		Level:     strings.ToLower(level),
		Source:    source,
		Message:   msg,
	}
	if len(b.entries) >= b.maxSize {
		copy(b.entries, b.entries[1:])
		b.entries[len(b.entries)-1] = entry
	} else {
		b.entries = append(b.entries, entry)
	}
	for ch := range b.subs {
		select {
		case ch <- entry:
		default:
		}
	}
	b.mu.Unlock()
	return entry
}

// Write implements io.Writer so standard/core log output streams straight into LogBuffer.
func (b *LogBuffer) Write(p []byte) (int, error) {
	lines := strings.Split(strings.ReplaceAll(string(p), "\r\n", "\n"), "\n")
	for _, line := range lines {
		clean := strings.TrimSpace(line)
		if clean == "" {
			continue
		}
		lvl := "info"
		lower := strings.ToLower(clean)
		switch {
		case strings.Contains(lower, "error") || strings.Contains(lower, "fatal") || strings.Contains(lower, "failed"):
			lvl = "error"
		case strings.Contains(lower, "warn"):
			lvl = "warn"
		case strings.Contains(lower, "debug"):
			lvl = "debug"
		}
		b.Append(lvl, "sing-box", clean)
	}
	return len(p), nil
}

// Entries returns the latest up to limit log entries (newest last).
func (b *LogBuffer) Entries(limit int) []LogEntry {
	b.mu.RLock()
	defer b.mu.RUnlock()
	total := len(b.entries)
	if limit <= 0 || limit >= total {
		out := make([]LogEntry, total)
		copy(out, b.entries)
		return out
	}
	out := make([]LogEntry, limit)
	copy(out, b.entries[total-limit:])
	return out
}

// Clear empties all buffered log entries.
func (b *LogBuffer) Clear() {
	b.mu.Lock()
	b.entries = b.entries[:0]
	b.mu.Unlock()
}

// Subscribe registers a live log channel and returns an unsubscribe cleanup function.
func (b *LogBuffer) Subscribe() (<-chan LogEntry, func()) {
	ch := make(chan LogEntry, 64)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	unsub := func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
	return ch, unsub
}
