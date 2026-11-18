package traffic

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/abdelrhmansilem/virusai/egress"
	mproxy "github.com/lqqyt2423/go-mitmproxy/proxy"
)

// paceWaitMax bounds the pacing wait of one request. Past it the request is
// sent unpaced: pacing never blocks a command indefinitely.
const paceWaitMax = 30 * time.Second

// Requestheaders runs for every request the proxy sees: the CONNECT that opens
// a tunnel, each request inside an intercepted tunnel, and each plain-HTTP
// request. The recording proxy takes no credentials, so a Proxy-Authorization
// header is only ever meant for it (clients send the proxy URL's userinfo
// there): it is dropped here, before anything is forwarded, and never reaches
// the target or the recording. When it carries the pace marker
// (egress.PaceUser), the client connection is marked; every request on it,
// including those inside its tunnel, is then paced by the current noise
// profile before it goes upstream. Unmarked connections are not paced here.
//
// The marker's password is the producing task ID (FR-A). It is read BEFORE the
// Proxy-Authorization is deleted, stored against the client connection, and
// written as X-VirusAI-Task on every non-CONNECT request of that connection.
// The sink is Addons[0], so the scope gate (Addons[1]) reads the header in its
// own Requestheaders and strips it before the upstream dial. Task attribution
// is connection-scoped exactly like pacing, so it also covers HTTPS tunnels.
func (s *sink) Requestheaders(f *mproxy.Flow) {
	if f.Request == nil || f.ConnContext == nil || f.ConnContext.ClientConn == nil {
		return
	}
	// FR-A hardening: a task header supplied by the client is never trusted.
	// Delete any client-supplied value before reading the marker or setting our
	// own, so the only X-VirusAI-Task that can reach the scope gate is the one
	// derived from this connection's pace marker. X-Task-ID is an accepted alias
	// at the gate, so it is scrubbed here too.
	f.Request.Header.Del("X-VirusAI-Task")
	f.Request.Header.Del("X-Task-ID")
	id := f.ConnContext.ClientConn.Id
	proxyAuthorization := f.Request.Header.Get("Proxy-Authorization")
	if egress.IsPaceMarker(proxyAuthorization) {
		s.paced.Store(id, struct{}{})
	}
	if taskID := egress.TaskIDFromProxyAuthorization(proxyAuthorization); taskID != "" {
		s.taskByConn.Store(id, taskID)
	}
	f.Request.Header.Del("Proxy-Authorization")
	if f.Request.Method == http.MethodConnect || f.Request.URL == nil {
		return
	}
	if taskID, ok := s.taskByConn.Load(id); ok {
		f.Request.Header.Set("X-VirusAI-Task", taskID.(string))
	}
	if _, marked := s.paced.Load(id); marked {
		pace(f)
	}
}

// ClientDisconnected forgets a closed connection's pace mark and task ID.
func (s *sink) ClientDisconnected(c *mproxy.ClientConn) {
	if c != nil {
		s.paced.Delete(c.Id)
		s.taskByConn.Delete(c.Id)
	}
}

// pace waits for the request's host under the current noise profile, bounded
// by paceWaitMax and by the request's own context. Off returns at once.
func pace(f *mproxy.Flow) {
	ctx := context.Background()
	if raw := f.Request.Raw(); raw != nil {
		ctx = raw.Context()
	}
	ctx, cancel := context.WithTimeout(ctx, paceWaitMax)
	defer cancel()
	host := egress.HostKey(f.Request.URL)
	if err := egress.Wait(ctx, host); err != nil {
		log.Printf("[traffic] pacing a Bash request to %s stopped waiting (%v); sending it unpaced", host, err)
	}
}
