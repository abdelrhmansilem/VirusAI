package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Capability names stored in roles.capabilities. Capabilities are a security
// contract: the finding state machine consults the seed catalog below (not
// operator edits), so an edit to the roles table cannot self-escalate a role
// into validate/report in the middle of a run.
const (
	CapabilityFind     = "find"
	CapabilityValidate = "validate"
	CapabilityReport   = "report"
	CapabilityManage   = "manage"
)

// Role is one row in the phase-016 role registry (FR-001). PromptKey names an
// entry in agent_prompts; no prompt text lives in Go.
type Role struct {
	Name         string    `json:"name"`
	PromptKey    string    `json:"prompt_key"`
	Capabilities []string  `json:"capabilities"`
	ToolFamilies []string  `json:"tool_families"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
}

// seededRoles is the single source of truth for the nineteen built-in roles
// (plan.md section 3), used by both SeedRoles and the state machine's
// capability gate. prompt_key == role name: prompts stay in agent_prompts.
var seededRoles = []Role{
	// The default role for a task an operator creates. It grants exactly what a
	// role-less task receives today - every family and every capability - because
	// a role change must not move the tool set a normal run has. Separation of
	// duties stays enforced by the finding state machine's actor checks, not by
	// withholding the tools.
	{Name: "general", PromptKey: "general", Capabilities: []string{CapabilityFind, CapabilityValidate, CapabilityReport, CapabilityManage}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting", "orchestration", "fs-read", "proxy-read", "browser-read", "ide", "squad"}},
	// The floor role: a task with NO role row is held to this. Since creation now
	// assigns the default role, it covers only rows that predate that default, so
	// an old task cannot keep the full pre-016 tool set. It can do the one thing
	// that gets it a role - spawn a task with one - and report, nothing else. It
	// is deliberately not 'manager': a role-less task was never appointed to
	// manage, and an audit that reads 'manager' would say it was.
	{Name: "unassigned", PromptKey: "unassigned", Capabilities: []string{CapabilityManage, CapabilityReport}, ToolFamilies: []string{"orchestration"}},
	{Name: "manager", PromptKey: "manager", Capabilities: []string{CapabilityManage, CapabilityReport}, ToolFamilies: []string{"orchestration", "hunting", "fs-read", "proxy-read"}},
	{Name: "recon", PromptKey: "recon", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "webapp", PromptKey: "webapp", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "api", PromptKey: "api", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy-read", "hunting"}},
	{Name: "mobile", PromptKey: "mobile", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "hunting"}},
	{Name: "cloud", PromptKey: "cloud", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy-read", "hunting"}},
	{Name: "critic", PromptKey: "critic", Capabilities: []string{CapabilityValidate}, ToolFamilies: []string{"fs-read", "proxy-read", "browser-read"}},
	{Name: "validator", PromptKey: "validator", Capabilities: []string{CapabilityValidate}, ToolFamilies: []string{"fs-read", "proxy", "browser-read"}},
	{Name: "reporter", PromptKey: "reporter", Capabilities: []string{CapabilityReport}, ToolFamilies: []string{"fs-read", "ide"}},
	{Name: "qa", PromptKey: "qa", Capabilities: []string{CapabilityValidate, CapabilityReport}, ToolFamilies: []string{"fs-read"}},
	// Phase 024 family specialists (FR-001). Nine roles, each owning one closed
	// vulnerability family from agent/families/manifest.json. They are finders:
	// `find` and never `validate`, so the state machine cannot let one approve
	// its own candidate. The tool families match the 016 finder roles.
	{Name: "family-injection", PromptKey: "family-injection", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-client-side", PromptKey: "family-client-side", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-access-auth", PromptKey: "family-access-auth", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-request-forgery", PromptKey: "family-request-forgery", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-file-path", PromptKey: "family-file-path", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-business-logic", PromptKey: "family-business-logic", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-infra", PromptKey: "family-infra", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-api", PromptKey: "family-api", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
	{Name: "family-llm-security", PromptKey: "family-llm-security", Capabilities: []string{CapabilityFind}, ToolFamilies: []string{"fs", "term", "proxy", "browser", "hunting"}},
}

// roleCapabilities indexes the seed catalog by role name. It is the policy the
// state machine enforces; see the note on CapabilityFind above.
var roleCapabilities = func() map[string][]string {
	m := make(map[string][]string, len(seededRoles))
	for _, r := range seededRoles {
		m[r.Name] = r.Capabilities
	}
	return m
}()

// roleHasCapability reports whether role (by seed-definition) carries capability.
func roleHasCapability(role, capability string) bool {
	for _, c := range roleCapabilities[role] {
		if c == capability {
			return true
		}
	}
	return false
}

// RoleCarriesCapability reports whether the seed definition of role carries
// capability. Exported for the phase-019 spawn gate, which asks the same seed
// catalog the state machine trusts rather than the editable roles table: an
// operator edit must not be able to turn a non-hunter into a hunter mid-run.
func RoleCarriesCapability(role, capability string) bool {
	return roleHasCapability(role, capability)
}

// phase016SchemaPresent reports whether migration 0009 has been applied. The
// phase-016 seed and legacy backfill no-op when it has not, so Open still works
// against the partial-migration databases used by db/migrate_test.go.
func (d *DB) phase016SchemaPresent(ctx context.Context) (bool, error) {
	var ok bool
	err := d.QueryRowContext(ctx, `SELECT to_regclass('public.roles') IS NOT NULL`).Scan(&ok)
	return ok, err
}

// SeedRoles inserts the built-in roles once. ON CONFLICT DO NOTHING keeps
// operator edits (capabilities, families, active, prompt_key) intact on restart:
// the seed is first-insert-only, never an overwrite.
func (d *DB) SeedRoles(ctx context.Context) error {
	present, err := d.phase016SchemaPresent(ctx)
	if err != nil {
		return fmt.Errorf("check phase-016 schema: %w", err)
	}
	if !present {
		return nil
	}
	for _, r := range seededRoles {
		_, err := d.ExecContext(ctx, `
INSERT INTO roles(name, prompt_key, capabilities, tool_families)
VALUES ($1, $2, $3, $4)
ON CONFLICT (name) DO NOTHING`, r.Name, r.PromptKey, r.Capabilities, r.ToolFamilies)
		if err != nil {
			return fmt.Errorf("seed role %s: %w", r.Name, err)
		}
	}
	return nil
}

// splitPGList parses the flattened form of a role's TEXT[] columns. pgx's
// database/sql bridge returns arrays as a driver string, so the readers ask
// Postgres to flatten them with array_to_string instead.
func splitPGList(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

const roleSelectCols = `name, prompt_key, array_to_string(capabilities, ','), array_to_string(tool_families, ','), active, created_at`

func scanRole(rows interface {
	Scan(...any) error
}) (*Role, error) {
	var r Role
	var caps, families string
	if err := rows.Scan(&r.Name, &r.PromptKey, &caps, &families, &r.Active, &r.CreatedAt); err != nil {
		return nil, err
	}
	r.Capabilities = splitPGList(caps)
	r.ToolFamilies = splitPGList(families)
	return &r, nil
}

// ListRoles returns every role row, active or not, ordered by name.
func (d *DB) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+roleSelectCols+` FROM roles ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Role
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// GetRole returns one role by name, or (nil, nil) when it does not exist.
func (d *DB) GetRole(ctx context.Context, name string) (*Role, error) {
	r, err := scanRole(d.QueryRowContext(ctx, `SELECT `+roleSelectCols+` FROM roles WHERE name=$1`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}
