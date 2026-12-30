package server

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

// A threshold of warn keeps warn and error lines and drops info ones: the ring,
// the persisted rows and the live stream all read from the same keep() decision
// (FR-15).
func TestLogSinkDropsLinesBelowThreshold(t *testing.T) {
	sink := newLogSink(10, io.Discard)
	if !sink.SetLevel(LogLevelWarn) {
		t.Fatal("warn rejected as a level")
	}

	for _, line := range []string{
		"2026/12/30 10:00:00 [pg] connected to database", // info
		"2026/12/30 10:00:01 [traffic] proxy disabled",   // warn
		"2026/12/30 10:00:02 [engine] task failed: boom", // error
	} {
		if _, err := sink.Write([]byte(line + "\n")); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	lines, _ := sink.recent(0, 0)
	if len(lines) != 2 {
		t.Fatalf("kept %d lines at warn, want 2 (warn + error): %+v", len(lines), lines)
	}
	if lines[0].Level != LogLevelWarn || lines[1].Level != LogLevelError {
		t.Fatalf("kept levels %q,%q want warn,error", lines[0].Level, lines[1].Level)
	}
}

// debug keeps everything, which is what an operator asking for debug expects.
func TestLogSinkDebugKeepsEverything(t *testing.T) {
	sink := newLogSink(10, io.Discard)
	sink.SetLevel(LogLevelDebug)
	for _, line := range []string{"[pg] connected", "[traffic] proxy disabled", "[engine] task failed"} {
		_, _ = sink.Write([]byte(line + "\n"))
	}
	if lines, _ := sink.recent(0, 0); len(lines) != 3 {
		t.Fatalf("kept %d lines at debug, want 3", len(lines))
	}
}

// An unknown level is refused rather than applied: a typo in the setting must
// not silence the log.
func TestSetLevelRejectsUnknownLevel(t *testing.T) {
	sink := newLogSink(10, io.Discard)
	if sink.SetLevel("verbose") {
		t.Fatal("unknown level accepted")
	}
	if got := sink.Level(); got != LogLevelInfo {
		t.Fatalf("level=%q after a rejected value, want the previous info", got)
	}
}

// A source build defaults to debug, a released binary to info.
func TestDefaultLogLevel(t *testing.T) {
	previous := BuildVersion
	defer func() { BuildVersion = previous }()

	BuildVersion = "dev"
	if got := defaultLogLevel(); got != LogLevelDebug {
		t.Fatalf("source build default=%q want debug", got)
	}
	BuildVersion = "0.2.0-beta.1"
	if got := defaultLogLevel(); got != LogLevelInfo {
		t.Fatalf("release default=%q want info", got)
	}
}

// The settings endpoint refuses an unknown level with 400 and changes nothing,
// before it touches the database.
func TestPutSettingsRejectsUnknownLogLevel(t *testing.T) {
	before := logSink.Level()
	s := &Server{m: &Manager{}}
	w := httptest.NewRecorder()
	s.putSettings(w, httptest.NewRequest("PUT", "/api/settings", strings.NewReader(`{"log_level":"verbose"}`)))

	if w.Code != 400 {
		t.Fatalf("status=%d want 400; body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "debug, info, warn or error") {
		t.Fatalf("400 does not say what is allowed: %s", w.Body.String())
	}
	if got := logSink.Level(); got != before {
		t.Fatalf("rejected request changed the level from %q to %q", before, got)
	}
}
