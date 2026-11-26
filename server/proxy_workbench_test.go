package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

func TestProxyRepeaterScopeMatrixAndNoRedirect(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()

	task, err := m.CreateTask("repeater scope", "verify local proxy Repeater", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) }()
	if _, err := m.pg.Assets().RegisterTaskAssetScopes(scopeTaskID(t, task.ID), []db.ScopeInput{{Kind: "ip", Value: "127.0.0.1"}}); err != nil {
		t.Fatal(err)
	}

	var redirected int
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/final" {
			redirected++
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Location", "/final")
		w.WriteHeader(http.StatusFound)
	}))
	defer target.Close()

	s := &Server{m: m}
	call := func(taskID, raw, targetURL string) *httptest.ResponseRecorder {
		t.Helper()
		payload, marshalErr := json.Marshal(map[string]string{"task_id": taskID, "raw": raw, "url": targetURL})
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		rec := httptest.NewRecorder()
		s.proxyRepeater(rec, httptest.NewRequest(http.MethodPost, "/api/proxy/repeater", bytes.NewReader(payload)))
		return rec
	}

	// No task/stale task/out-of-scope must refuse before any outbound connection.
	if rec := call("", "GET / HTTP/1.1\nHost: 127.0.0.1\n\n", target.URL); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing task status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call("999999", "GET / HTTP/1.1\nHost: 127.0.0.1\n\n", target.URL); rec.Code != http.StatusNotFound {
		t.Fatalf("stale task status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call(task.ID, "GET / HTTP/1.1\nHost: 203.0.113.1\n\n", "http://203.0.113.1/"); rec.Code != http.StatusForbidden {
		t.Fatalf("out of scope status=%d body=%s", rec.Code, rec.Body.String())
	}

	port := target.Listener.Addr().(*net.TCPAddr).Port
	host := "127.0.0.1:" + strconv.Itoa(port)
	if rec := call(task.ID, fmt.Sprintf("GET /start HTTP/1.1\nHost: %s\n\n", host), target.URL+"/start"); rec.Code != http.StatusOK {
		t.Fatalf("in-scope repeat status=%d body=%s", rec.Code, rec.Body.String())
	} else if !bytes.Contains(rec.Body.Bytes(), []byte(`"status":302`)) {
		t.Fatalf("expected raw 302 result, got %s", rec.Body.String())
	}
	if redirected != 0 {
		t.Fatalf("repeater followed redirect to /final %d time(s)", redirected)
	}

	// A mismatched Host could select another virtual target and must not be sent.
	if rec := call(task.ID, "GET / HTTP/1.1\nHost: other.example\n\n", target.URL); rec.Code != http.StatusBadRequest {
		t.Fatalf("mismatched Host status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestProxyAttributionPersistsSelectedTaskAndActiveIDIsDisplayOnly(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	task, err := m.CreateTask("proxy attribution", "persist task selection", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) }()
	if !m.SetActive(task.ID) {
		t.Fatal("could not set active task")
	}

	s := &Server{m: m}
	set := httptest.NewRecorder()
	s.proxyAttribution(set, httptest.NewRequest(http.MethodPut, "/api/proxy/attribution", bytes.NewBufferString(`{"task_id":"`+task.ID+`"}`)))
	if set.Code != http.StatusOK {
		t.Fatalf("save attribution status=%d body=%s", set.Code, set.Body.String())
	}
	get := httptest.NewRecorder()
	s.proxyAttribution(get, httptest.NewRequest(http.MethodGet, "/api/proxy/attribution", nil))
	if get.Code != http.StatusOK || !bytes.Contains(get.Body.Bytes(), []byte(`"task_id":"`+task.ID+`"`)) {
		t.Fatalf("persisted attribution response=%d %s", get.Code, get.Body.String())
	}
	active := httptest.NewRecorder()
	s.activeTaskIDHandler(active, httptest.NewRequest(http.MethodGet, "/api/tasks/active/id", nil))
	if active.Code != http.StatusOK || !bytes.Contains(active.Body.Bytes(), []byte(`"task_id":"`+task.ID+`"`)) {
		t.Fatalf("active id response=%d %s", active.Code, active.Body.String())
	}

	// The selection stays in settings; moving the active task later cannot alter
	// an already selected proxy attribution implicitly.
	if got, ok, err := m.pg.GetSetting(settingProxyAttributionTask); err != nil || !ok || got != task.ID {
		t.Fatalf("saved attribution = %q, %v, %v", got, ok, err)
	}
}
