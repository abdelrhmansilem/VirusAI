// Package ptysession is the ONE PTY session implementation shared by the
// operator WebSocket pane (server/pty_api.go) and the agent term_* tools
// (phase 014 FR-006 / US4).
//
// A Manager owns every live shell, enforces the concurrent-session cap, keeps
// a bounded tagged output buffer, and runs exactly one reader pump per shell.
// Both the pane and the tools subscribe to that pump, so the operator sees the
// model's commands and the model sees the operator's keystrokes through the
// same bytes — there is never a second PTY implementation.
package ptysession

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/abdelrhmansilem/virusai/pty"
)

const (
	// maxOutputBytes is the per-call output cap with an explicit marker (FR-006).
	maxOutputBytes = 64 << 10
	// maxBufferBytes bounds a session's retained history so a long-lived shell
	// cannot grow without limit. Oldest chunks are dropped first.
	maxBufferBytes = 256 << 10
	// subBuffer is the per-subscriber channel depth; a slow subscriber drops
	// bytes rather than blocking the single shell pump.
	subBuffer = 64
)

var (
	ErrTooMany   = errors.New("too many open terminal sessions")
	ErrNoSession = errors.New("terminal session not found")
	ErrCrossTask = errors.New("terminal session belongs to another task")
	ErrClosed    = errors.New("terminal session is closed")
)

// Chunk is one tagged piece of shell output. Actor is "model" when the agent
// caused the output (term_run) and "operator" when it came from the pane.
type Chunk struct {
	Seq   uint64 `json:"seq"`
	Actor string `json:"actor"`
	Text  string `json:"text"`
}

// ReadResult is the bounded answer of Read / Run. NextSince is passed back as
// `since` on the next read; Truncated is true when bytes were dropped.
type ReadResult struct {
	Chunks    []Chunk `json:"chunks"`
	NextSince string  `json:"next_since"`
	Truncated bool    `json:"truncated"`
}

// Starter launches a shell. Injected in tests so no real process is needed.
type Starter func(pty.Spec) (pty.Session, error)

// Manager owns all live sessions.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
	byTask   map[string]string // non-empty task id -> session id (one per task)
	max      int
	start    Starter
}

// Session is one managed shell with a task owner and a tagged output buffer.
type Session struct {
	ID      string
	TaskID  string
	Cwd     string
	Created time.Time

	shell      pty.Session
	done       chan struct{}
	finishOnce sync.Once

	mu         sync.Mutex
	chunks     []Chunk
	bufferSize int
	localSeq   uint64 // monotonic per-session chunk cursor
	actor      string // actor attributed to newly arriving output
	closed     bool
	subs       map[chan []byte]struct{}
}

// NewManager builds a Manager that starts real shells through pty.Start.
func NewManager(max int) *Manager { return NewManagerWithStarter(max, pty.Start) }

// NewManagerWithStarter builds a Manager with an injected shell starter.
func NewManagerWithStarter(max int, start Starter) *Manager {
	if max <= 0 {
		max = 8
	}
	return &Manager{
		sessions: make(map[string]*Session),
		byTask:   make(map[string]string),
		max:      max,
		start:    start,
	}
}

// HasCapacity reports whether another session may be opened. The pane checks
// this before the WebSocket upgrade so a full host still gets an HTTP 429.
func (m *Manager) HasCapacity() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions) < m.max
}

// Len reports the number of live sessions.
func (m *Manager) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// Open starts a shell. A non-empty taskID gets at most one session: a second
// Open for the same task returns the existing session (idempotent reuse).
// The pane passes an empty taskID and gets an independent session each time.
func (m *Manager) Open(taskID, cwd, actor string, spec pty.Spec) (*Session, error) {
	m.mu.Lock()
	if len(m.sessions) >= m.max {
		m.mu.Unlock()
		return nil, ErrTooMany
	}
	if taskID != "" {
		if id, ok := m.byTask[taskID]; ok {
			if existing := m.sessions[id]; existing != nil {
				m.mu.Unlock()
				return existing, nil
			}
			delete(m.byTask, taskID)
		}
	}
	spec.Cwd = cwd
	shell, err := m.start(spec)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	id := newID()
	sess := &Session{
		ID: id, TaskID: taskID, Cwd: cwd, Created: time.Now(),
		shell: shell, done: make(chan struct{}), actor: actor,
		subs: make(map[chan []byte]struct{}),
	}
	m.sessions[id] = sess
	if taskID != "" {
		m.byTask[taskID] = id
	}
	m.mu.Unlock()

	go m.pump(sess)
	return sess, nil
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

// get resolves a session and enforces task scoping on every operation.
func (m *Manager) get(id, taskID string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[id]
	if !ok {
		return nil, ErrNoSession
	}
	// An empty taskID is the operator pane, which may address any session.
	// Every tool passes a concrete task id and is refused across tasks.
	if taskID != "" && sess.TaskID != taskID {
		return nil, ErrCrossTask
	}
	sess.mu.Lock()
	closed := sess.closed
	sess.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	return sess, nil
}

// Find returns a session by id with task scoping, for callers that need its
// metadata (e.g. term_open's cwd in the result).
func (m *Manager) Find(id, taskID string) (*Session, error) { return m.get(id, taskID) }

// pump is the single reader for a shell: it appends a tagged chunk and fans the
// bytes out to every subscriber (the pane and any in-flight term_run).
func (m *Manager) pump(sess *Session) {
	buf := make([]byte, 32*1024)
	for {
		n, err := sess.shell.Read(buf)
		if n > 0 {
			data := append([]byte(nil), buf[:n]...)
			sess.mu.Lock()
			sess.appendLocked(string(data))
			for ch := range sess.subs {
				select {
				case ch <- data:
				default: // slow subscriber: drop, never block the shell
				}
			}
			sess.mu.Unlock()
		}
		if err != nil {
			m.finish(sess)
			return
		}
	}
}

func (m *Manager) finish(sess *Session) {
	sess.finishOnce.Do(func() {
		sess.mu.Lock()
		sess.closed = true
		close(sess.done)
		sess.mu.Unlock()
		m.mu.Lock()
		delete(m.sessions, sess.ID)
		if sess.TaskID != "" && m.byTask[sess.TaskID] == sess.ID {
			delete(m.byTask, sess.TaskID)
		}
		m.mu.Unlock()
	})
}

// appendLocked adds text to the bounded tagged buffer. Caller holds sess.mu.
func (s *Session) appendLocked(text string) {
	s.localSeq++ // per-session monotonic cursor, no second lock needed
	s.chunks = append(s.chunks, Chunk{Seq: s.localSeq, Actor: s.actor, Text: text})
	s.bufferSize += len(text)
	for len(s.chunks) > 0 && s.bufferSize > maxBufferBytes {
		s.bufferSize -= len(s.chunks[0].Text)
		s.chunks = s.chunks[1:]
	}
}

// Write sends bytes to the shell and sets the actor attributed to its output.
func (m *Manager) Write(id, taskID, data, actor string) error {
	sess, err := m.get(id, taskID)
	if err != nil {
		return err
	}
	sess.mu.Lock()
	sess.actor = actor
	sess.mu.Unlock()
	_, err = sess.shell.Write([]byte(data))
	return err
}

// Resize changes the shell's terminal dimensions.
func (m *Manager) Resize(id, taskID string, cols, rows int) error {
	sess, err := m.get(id, taskID)
	if err != nil {
		return err
	}
	return sess.shell.Resize(cols, rows)
}

// Close terminates a shell and removes it from the manager.
func (m *Manager) Close(id, taskID string) error {
	sess, err := m.get(id, taskID)
	if err != nil {
		return err
	}
	err = sess.shell.Close()
	m.finish(sess)
	return err
}

// Subscribe returns a channel of raw output bytes and an unsubscribe func.
// Both the pane and term_run consume this one stream.
func (m *Manager) Subscribe(id, taskID string) (<-chan []byte, func(), error) {
	sess, err := m.get(id, taskID)
	if err != nil {
		return nil, nil, err
	}
	ch := make(chan []byte, subBuffer)
	sess.mu.Lock()
	sess.subs[ch] = struct{}{}
	sess.mu.Unlock()
	unsub := func() {
		sess.mu.Lock()
		delete(sess.subs, ch)
		sess.mu.Unlock()
	}
	return ch, unsub, nil
}

// Mark returns the current last chunk sequence, used as a `since` cursor.
func (m *Manager) Mark(id, taskID string) (uint64, error) {
	sess, err := m.get(id, taskID)
	if err != nil {
		return 0, err
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.localSeq, nil
}

// Read returns buffered chunks after `since`, capped at 64 KB with a marker.
func (m *Manager) Read(id, taskID, since string) (ReadResult, error) {
	sess, err := m.get(id, taskID)
	if err != nil {
		return ReadResult{}, err
	}
	var after uint64
	if since != "" {
		after, _ = strconv.ParseUint(since, 10, 64)
	}
	out := ReadResult{Chunks: []Chunk{}}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	size := 0
	for _, c := range sess.chunks {
		if c.Seq <= after {
			continue
		}
		room := maxOutputBytes - size
		if len(c.Text) > room {
			// Include as much as fits with an explicit truncation marker, then
			// advance past this chunk so the next read cannot loop forever.
			if room > 0 {
				out.Chunks = append(out.Chunks, Chunk{Seq: c.Seq, Actor: c.Actor, Text: c.Text[:room]})
				out.NextSince = strconv.FormatUint(c.Seq+1, 10)
			}
			out.Truncated = true
			break
		}
		out.Chunks = append(out.Chunks, c)
		size += len(c.Text)
		out.NextSince = strconv.FormatUint(c.Seq, 10)
	}
	if out.NextSince == "" {
		out.NextSince = since
		if out.NextSince == "" {
			out.NextSince = "0"
		}
	}
	return out, nil
}

// Run writes a command (actor=model) and reads until the shell prompt or the
// timeout, returning only the output produced by that command.
func (m *Manager) Run(id, taskID, command string, timeout time.Duration, prompt *regexp.Regexp) (ReadResult, error) {
	since, err := m.Mark(id, taskID)
	if err != nil {
		return ReadResult{}, err
	}
	ch, unsub, err := m.Subscribe(id, taskID)
	if err != nil {
		return ReadResult{}, err
	}
	defer unsub()
	if err := m.Write(id, taskID, command+"\r\n", "model"); err != nil {
		return ReadResult{}, err
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var tail []byte
	done := false
	for !done {
		select {
		case data := <-ch:
			tail = append(tail, data...)
			if prompt != nil && prompt.Match(tail) {
				done = true
			}
		case <-timer.C:
			done = true
		}
	}
	return m.Read(id, taskID, strconv.FormatUint(since, 10))
}
