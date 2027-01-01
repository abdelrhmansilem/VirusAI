package server

// 021 T001/T002: the external engine is off by default, and when it is off the
// product says which check failed rather than pretending the capability exists.
//
// This file is the whole reason phase 021 is fenced: an external scanner brings
// its own container with network freedom, so nothing about it may be assumed.
// Every check here is independent - Docker, the Strix binary, its version - and
// each reports its own detail. A single "not available" would leave the operator
// guessing whether to install Docker or the binary.

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// Settings keys (T002). Defaults live in defaultStrixConfig, not in the store,
// so a fresh install reads them without a write and an operator edit is the only
// thing that can change them.
const (
	settingStrixEnabled       = "strix.enabled"
	settingStrixPolicy        = "strix.policy"
	settingStrixDockerPath    = "strix.docker_path"
	settingStrixBinaryPath    = "strix.strix_path"
	settingStrixProfile       = "strix.provider_profile"
	settingStrixMaxConcurrent = "strix.max_concurrent"
)

// Strix policies (FR-005). lab-only is the default and the only one that needs
// no proxy; blocked refuses every call; proxied routes the container through the
// intercept proxy.
const (
	StrixPolicyLabOnly = "lab-only"
	StrixPolicyProxied = "proxied"
	StrixPolicyBlocked = "blocked"
)

// StrixConfig is what the operator set. Nothing here is derived.
type StrixConfig struct {
	Enabled         bool   `json:"enabled"`
	Policy          string `json:"policy"`
	DockerPath      string `json:"docker_path"`
	BinaryPath      string `json:"strix_path"`
	ProviderProfile string `json:"provider_profile"`
	MaxConcurrent   int    `json:"max_concurrent"`
}

func defaultStrixConfig() StrixConfig {
	return StrixConfig{
		Enabled:       false,
		Policy:        StrixPolicyLabOnly,
		DockerPath:    "docker",
		BinaryPath:    "strix",
		MaxConcurrent: 1,
	}
}

// normalize fills the defaults into an empty config and refuses a policy the
// product does not implement - a typo must not read as "blocked".
func (c StrixConfig) normalize() (StrixConfig, error) {
	d := defaultStrixConfig()
	if strings.TrimSpace(c.DockerPath) == "" {
		c.DockerPath = d.DockerPath
	}
	if strings.TrimSpace(c.BinaryPath) == "" {
		c.BinaryPath = d.BinaryPath
	}
	if c.MaxConcurrent <= 0 {
		c.MaxConcurrent = d.MaxConcurrent
	}
	switch c.Policy {
	case "":
		c.Policy = d.Policy
	case StrixPolicyLabOnly, StrixPolicyProxied, StrixPolicyBlocked:
	default:
		return c, fmt.Errorf("unknown strix policy %q: use %s, %s or %s", c.Policy, StrixPolicyLabOnly, StrixPolicyProxied, StrixPolicyBlocked)
	}
	return c, nil
}

// StrixCheck is one preflight result. Detail is what the operator acts on, so it
// carries the command's own words rather than a summary of them.
type StrixCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// StrixPreflight is the state the UI shows and the gate reads.
type StrixPreflight struct {
	Config         StrixConfig `json:"config"`
	Docker         StrixCheck  `json:"docker"`
	Binary         StrixCheck  `json:"binary"`
	DisabledReason string      `json:"disabled_reason"`
}

// Ready reports whether a scan may start. Every part must hold: the operator
// enabled it, and both preflight checks passed. FR-001 and FR-002 together.
func (p StrixPreflight) Ready() bool {
	return p.Config.Enabled && p.Docker.OK && p.Binary.OK
}

// strixRunner runs one probe command and returns its combined output. It is a
// field-level dependency so the tests can drive every branch without Docker or
// the binary installed - and so "no subprocess started" is a thing the tests can
// count rather than a claim.
type strixRunner func(ctx context.Context, name string, args ...string) (string, error)

func runStrixProbe(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// preflightStrix runs the checks independently: a missing Docker must not hide a
// present Strix binary, because the operator fixes them differently.
func preflightStrix(ctx context.Context, run strixRunner, cfg StrixConfig) StrixPreflight {
	cfg, err := cfg.normalize()
	p := StrixPreflight{Config: cfg}
	if err != nil {
		p.DisabledReason = err.Error()
		p.Docker = StrixCheck{Name: "docker", Detail: "not checked: the configuration is invalid"}
		p.Binary = StrixCheck{Name: "strix", Detail: "not checked: the configuration is invalid"}
		return p
	}

	if out, err := run(ctx, cfg.DockerPath, "version", "--format", "{{.Server.Version}}"); err != nil {
		p.Docker = StrixCheck{Name: "docker", Detail: probeDetail(out, err)}
	} else {
		p.Docker = StrixCheck{Name: "docker", OK: true, Detail: out}
	}

	if out, err := run(ctx, cfg.BinaryPath, "--version"); err != nil {
		p.Binary = StrixCheck{Name: "strix", Detail: probeDetail(out, err)}
	} else {
		p.Binary = StrixCheck{Name: "strix", OK: true, Detail: out}
	}

	p.DisabledReason = disabledReason(p)
	return p
}

func probeDetail(out string, err error) string {
	if out != "" {
		return out
	}
	if err == nil {
		return "no output"
	}
	return err.Error()
}

// disabledReason names the first thing standing in the way, in the order the
// operator would fix it: off, then Docker, then the binary.
func disabledReason(p StrixPreflight) string {
	if !p.Config.Enabled {
		return "the external engine is off: enable it before a scan can start (021 FR-001)"
	}
	if !p.Docker.OK {
		return "docker: " + p.Docker.Detail
	}
	if !p.Binary.OK {
		return "strix: " + p.Binary.Detail
	}
	return ""
}

// Guard is the seam a scan start will call before it does anything else
// (FR-006): it refuses with the reason, so no caller can start a subprocess and
// only then discover the engine was unavailable.
//
// Nothing calls it yet: there is no scan-start path in this tree - no route and
// no StartScan - so this is the rule the first one has to honour, not a gate
// that is already in the way.
func (p StrixPreflight) Guard() error {
	if p.Ready() {
		return nil
	}
	if p.DisabledReason == "" {
		return fmt.Errorf("the external engine is not ready")
	}
	return fmt.Errorf("%s", p.DisabledReason)
}

// loadStrixConfig reads the operator's settings, falling back to the defaults.
func loadStrixConfig(pg *db.DB) (StrixConfig, error) {
	cfg := defaultStrixConfig()
	get := func(key string) string {
		v, ok, err := pg.GetSetting(key)
		if err != nil || !ok {
			return ""
		}
		return strings.TrimSpace(v)
	}
	if v := get(settingStrixEnabled); v != "" {
		on, err := strconv.ParseBool(v)
		if err != nil {
			return cfg, fmt.Errorf("setting %s is not a boolean: %q", settingStrixEnabled, v)
		}
		cfg.Enabled = on
	}
	if v := get(settingStrixPolicy); v != "" {
		cfg.Policy = v
	}
	if v := get(settingStrixDockerPath); v != "" {
		cfg.DockerPath = v
	}
	if v := get(settingStrixBinaryPath); v != "" {
		cfg.BinaryPath = v
	}
	if v := get(settingStrixProfile); v != "" {
		cfg.ProviderProfile = v
	}
	if v := get(settingStrixMaxConcurrent); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return cfg, fmt.Errorf("setting %s is not a number: %q", settingStrixMaxConcurrent, v)
		}
		cfg.MaxConcurrent = n
	}
	return cfg.normalize()
}

// strixPreflightHandler is the read the External Engines panel needs (T003): the
// config, both checks with their own detail, and the one reason the capability
// is off. Read-only on purpose - enabling the capability is an explicit operator
// write through the settings API, never a side effect of opening a page.
func (s *Server) strixPreflightHandler(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadStrixConfig(s.m.PG())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	p := preflightStrix(r.Context(), runStrixProbe, cfg)
	writeJSON(w, http.StatusOK, p)
}
