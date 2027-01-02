package server

// 021 T032: one bridge process per live scan, so a stop reaches the process that
// started the scan.
//
// The bridge's ownership of a scan is in-memory in the process that spawned the
// engine, and every other call connects a fresh bridge (connectMCP then Close).
// That is right for reads - scan_status, findings and report all answer from the
// run directory - but it makes a stop impossible: `cancel` on a fresh bridge is
// refused, correctly, as "not ours". The product could start a scan it could not
// stop.
//
// The other way out was to let any bridge claim a scan from the run directory's
// own record. It is refused here: that file sits inside the directory the engine
// owns and can rewrite, and #254's review landed the rule that a stop path never
// depends on state the stopped process controls. So the connection is kept
// instead, and ownership never leaves the process that has it.

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// errStrixUnreachable marks a failure to reach the bridge at all, as opposed to a
// refusal from it. The two are different answers to an operator: a bridge that
// cannot be reached is a 502, and a bridge that refuses is a 409.
var errStrixUnreachable = errors.New("the strix bridge is not reachable")

// strixSession is one held bridge connection and the scan it owns.
type strixSession struct {
	scanID int64
	// mu serialises calls on the connection: the bridge answers one request at a
	// time over stdio, and two callers writing at once would interleave frames.
	mu     sync.Mutex
	client mcpClient
}

func (s *strixSession) call(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return nil, errors.New("the bridge connection for this scan is already closed")
	}
	return callMCPTool(ctx, s.client, name, args)
}

func (s *strixSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		_ = s.client.Close()
		s.client = nil
	}
}

// strixSessionRegistry holds the live sessions by scan id. The zero value is
// usable, so a Server built as a literal in a test has one.
type strixSessionRegistry struct {
	once   sync.Once
	mu     sync.Mutex
	byScan map[int64]*strixSession
}

func (r *strixSessionRegistry) init() {
	r.once.Do(func() { r.byScan = map[int64]*strixSession{} })
}

func (r *strixSessionRegistry) put(session *strixSession) *strixSession {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.byScan[session.scanID]
	r.byScan[session.scanID] = session
	return old
}

func (r *strixSessionRegistry) get(scanID int64) *strixSession {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byScan[scanID]
}

func (r *strixSessionRegistry) take(scanID int64) *strixSession {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.byScan[scanID]
	delete(r.byScan, scanID)
	return session
}

func (r *strixSessionRegistry) all() []*strixSession {
	r.init()
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*strixSession, 0, len(r.byScan))
	for _, session := range r.byScan {
		out = append(out, session)
	}
	return out
}

// strixOpenSession dials a bridge and keeps it as the owner of this scan. The
// caller uses the returned session for the start call, so the process that
// spawns the engine is the process that holds it.
func (s *Server) strixOpenSession(ctx context.Context, scanID int64) (*strixSession, error) {
	row, err := s.strixBridgeRowFromRegistry(ctx)
	if err != nil {
		return nil, err
	}
	client, err := connectMCP(ctx, row)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errStrixUnreachable, err)
	}
	session := &strixSession{scanID: scanID, client: client}
	if old := s.strixSess.put(session); old != nil {
		// Two sessions for one scan would mean two owners; the newer one just
		// started the engine, so it is the owner and the older connection goes.
		old.close()
	}
	return session, nil
}

// strixSessionCall calls one tool on the connection that owns this scan. A scan
// with no session in this process is refused rather than re-dialled: a fresh
// bridge does not own it, and pretending otherwise is what T032 is about.
func (s *Server) strixSessionCall(ctx context.Context, scanID int64, name string, args map[string]any) (map[string]any, error) {
	session := s.strixSess.get(scanID)
	if session == nil {
		return nil, fmt.Errorf("this scan has no live bridge connection in this server process, so it cannot be stopped from here " +
			"(the connection that started it is gone - a restart, or a scan started by another instance); it is reported, never guessed at")
	}
	return session.call(ctx, name, args)
}

// strixCloseSession closes and forgets the connection that owns this scan.
func (s *Server) strixCloseSession(scanID int64) {
	if session := s.strixSess.take(scanID); session != nil {
		session.close()
	}
}

// strixSweepSessions closes the connections whose scan is over, so a finished
// scan does not keep a bridge process alive. It is called before a new session
// is opened and after every stop or import - opportunistically, because the
// alternative is a timer goroutine per session, and a session that outlives its
// scan by one product action costs one idle process, not a wrong answer.
//
// A session whose row is still queued is kept: its pid is not reported yet, and
// "no pid" is not "dead" (the row is written before the bridge is asked).
func (s *Server) strixSweepSessions(ctx context.Context) {
	sessions := s.strixSess.all()
	if len(sessions) == 0 || s.m == nil || s.m.pg == nil {
		return
	}
	for _, session := range sessions {
		var status string
		var pid int
		err := s.m.pg.QueryRowContext(ctx,
			`SELECT status, COALESCE(pid,0) FROM external_scans WHERE id=$1`, session.scanID).Scan(&status, &pid)
		if err != nil {
			// A row that cannot be read is not evidence that the scan is over;
			// the connection stays until the stop path is asked about it.
			continue
		}
		over := false
		switch status {
		case "done", "failed", "cancelled":
			over = true
		case "queued", "running":
			over = pid > 0 && !strixProcessAlive(pid)
		}
		if over {
			s.strixCloseSession(session.scanID)
		}
	}
}
