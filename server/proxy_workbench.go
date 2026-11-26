package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/abdelrhmansilem/virusai/intercept"
	proxytools "github.com/abdelrhmansilem/virusai/server/tools_proxy"
	"github.com/abdelrhmansilem/virusai/traffic"
)

const settingProxyAttributionTask = "proxy.attribution_task_id"

// activeTaskID exposes the task currently open in the workspace. It is a
// display/defaulting signal only: proxy and Repeater enforcement never falls
// back to it, and each request must name its own task.
func (s *Server) activeTaskIDHandler(w http.ResponseWriter, _ *http.Request) {
	id := ""
	if task := s.m.ActiveTask(); task != nil {
		id = task.ID
	}
	writeJSON(w, http.StatusOK, map[string]string{"task_id": id})
}

func (s *Server) proxyAttribution(w http.ResponseWriter, r *http.Request) {
	if s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "settings store unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		id, _, err := s.m.pg.GetSetting(settingProxyAttributionTask)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "read proxy attribution: "+err.Error())
			return
		}
		_, exists := s.m.Task(id)
		writeJSON(w, http.StatusOK, map[string]any{"task_id": id, "task_exists": id != "" && exists})
	case http.MethodPut:
		var body struct {
			TaskID string `json:"task_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid proxy attribution: "+err.Error())
			return
		}
		body.TaskID = strings.TrimSpace(body.TaskID)
		if body.TaskID != "" {
			if _, ok := s.m.Task(body.TaskID); !ok {
				writeErr(w, http.StatusNotFound, "task not found")
				return
			}
		}
		if err := s.m.pg.SetSetting(settingProxyAttributionTask, body.TaskID); err != nil {
			writeErr(w, http.StatusInternalServerError, "save proxy attribution: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"task_id": body.TaskID})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) proxyStats(w http.ResponseWriter, _ *http.Request) {
	tr := s.m.Traffic()
	if tr == nil {
		writeJSON(w, http.StatusOK, map[string]any{"count": 0, "blocked": 0})
		return
	}
	count, err := tr.Count()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "count proxy traffic: "+err.Error())
		return
	}
	stats := tr.ScopeStats()
	writeJSON(w, http.StatusOK, map[string]any{
		"count":             count,
		"blocked":           stats.Blocked,
		"last_block_reason": stats.LastBlockReason,
	})
}

// proxyRepeater sends exactly one request from the local workbench. It first
// applies the task's declared proxy scope, then the optional target approval
// gate, and finally uses the pinned dialer. Redirects are returned to the
// caller rather than followed. That combination prevents Repeater from being
// an SSRF bypass or from silently crossing to another target.
func (s *Server) proxyRepeater(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TaskID string `json:"task_id"`
		Raw    string `json:"raw"`
		URL    string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, proxytools.MaxRepeaterRequestBytes+(64<<10))).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid repeater request: "+err.Error())
		return
	}
	body.TaskID = strings.TrimSpace(body.TaskID)
	if body.TaskID == "" {
		writeErr(w, http.StatusBadRequest, "task_id is required")
		return
	}
	task, ok := s.m.Task(body.TaskID)
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	req, err := proxytools.RequestFromRaw(body.Raw, body.URL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := url.Parse(req.URL)
	if err != nil || u.Hostname() == "" {
		writeErr(w, http.StatusBadRequest, "invalid repeater target URL")
		return
	}
	if host := req.Header["Host"]; host != "" && !sameRepeaterAuthority(u, host) {
		writeErr(w, http.StatusBadRequest, "Host header must match the repeater target URL")
		return
	}
	allowed, reason, err := s.m.scopeLoaderWithTask()(u.Hostname(), task.ID)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "scope check failed")
		return
	}
	if !allowed {
		if tr := s.m.Traffic(); tr != nil {
			tr.RecordScopeBlock(reason)
		}
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error":       "scope_blocked",
			"reason":      reason,
			"remediation": "Select the correct task and add the host to its approved scope before retrying.",
		})
		return
	}

	ctx := intercept.WithTaskContext(r.Context(), task.ID, "proxy-repeater", nil)
	ctx = intercept.WithTargetScope(ctx, task.targetScope(30*time.Second))
	if blocked := intercept.GateRenderedURL(ctx, "proxy_repeater", req.URL); blocked.Code != "" {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":       "target_gate_blocked",
			"code":        blocked.Code,
			"reason":      blocked.Reason,
			"host":        blocked.Host,
			"port":        blocked.Port,
			"remediation": "Approve the target for this task, then retry the request.",
		})
		return
	}

	started := time.Now()
	response, err := proxytools.SendRepeater(ctx, req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "repeater request failed: "+err.Error())
		return
	}
	result := map[string]any{
		"status":      response.Status,
		"status_text": http.StatusText(response.Status),
		"headers":     response.Header,
		"body":        response.Body,
		"duration_ms": time.Since(started).Milliseconds(),
	}
	if tr := s.m.Traffic(); tr != nil {
		if err := tr.RecordExternal(traffic.ExternalExchange{
			Method: req.Method, URL: req.URL, Status: response.Status,
			RequestHeaders: req.Header, RequestBody: req.Body,
			ResponseHeaders: response.Header, ResponseBody: response.Body,
		}); err != nil {
			// The response was already received; surface the missing evidence rather
			// than pretending that the replay did not happen.
			result["recording_error"] = "response received but local traffic evidence could not be saved"
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func sameRepeaterAuthority(target *url.URL, requestHost string) bool {
	targetAuthority, ok := repeaterAuthority(target.Scheme, target.Host)
	if !ok {
		return false
	}
	requestAuthority, ok := repeaterAuthority(target.Scheme, requestHost)
	return ok && strings.EqualFold(targetAuthority, requestAuthority)
}

func repeaterAuthority(scheme, rawHost string) (string, bool) {
	u, err := url.Parse(scheme + "://" + strings.TrimSpace(rawHost))
	if err != nil || u.Hostname() == "" {
		return "", false
	}
	port := u.Port()
	if port == "" {
		if strings.EqualFold(scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port), true
}
