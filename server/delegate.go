package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// Phase 016 delegation tool (US1 / FR-002 / FR-012). delegate(role, goal,
// scope, done_when) creates a child task with an explicit role + copied scope,
// starts it on the existing launchTask path, and returns a STRUCTURED result
// assembled from DB rows â€” never from model text.
//
// Security invariants:
//   - actor and parent task id come from the run context (intercept), never from
//     a model-supplied argument;
//   - the child scope must be a subset of the parent scope (the existing
//     db.ScopeAllowsHost gate, no second host check);
//   - depth and width caps stop delegation storms.

const (
	settingDelegateMaxDepth    = "delegate_max_depth"
	settingDelegateMaxChildren = "delegate_max_children"

	defaultDelegateMaxDepth    = 3
	defaultDelegateMaxChildren = 8
)

// delegateCaps reads the depth/width caps from settings (caller-overridable),
// with the plan's defaults. A non-positive or unparseable value falls back.
func delegateCaps(pg *db.DB) (depth, width int) {
	depth = settingInt(pg, settingDelegateMaxDepth, defaultDelegateMaxDepth)
	width = settingInt(pg, settingDelegateMaxChildren, defaultDelegateMaxChildren)
	return
}

func settingInt(pg *db.DB, key string, def int) int {
	v, ok, err := pg.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// delegateParentID resolves the parent task from the run context only. The
// model cannot supply it: taskID is the WithTaskContext id, with the target-gate
// scope as the documented fallback (both set by the server, never by the LLM).
func delegateParentID(ctx context.Context) (parentID int64, actor string) {
	taskID, agentName := intercept.TaskActorFromContext(ctx)
	actor = agentName
	if strings.TrimSpace(taskID) == "" {
		if scope, ok := intercept.TargetScopeFromContext(ctx); ok {
			taskID = scope.TaskID
		}
	}
	parentID, _ = strconv.ParseInt(strings.TrimSpace(taskID), 10, 64)
	return parentID, actor
}

// delegateDepth is the number of delegated ancestors of taskID, bounded so a
// corrupt cycle cannot spin. A parent at depth >= cap cannot delegate again.
func delegateDepth(pg *db.DB, taskID int64) int {
	depth := 0
	seen := map[int64]bool{}
	for taskID > 0 && depth < 1000 {
		if seen[taskID] {
			break
		}
		seen[taskID] = true
		var parent sql.NullInt64
		err := pg.QueryRow(`SELECT delegated_by FROM tasks WHERE id=$1`, taskID).Scan(&parent)
		if err != nil || !parent.Valid || parent.Int64 <= 0 {
			break
		}
		depth++
		taskID = parent.Int64
	}
	return depth
}

func delegateChildCount(pg *db.DB, parentID int64) int {
	var n int
	_ = pg.QueryRow(`SELECT count(*) FROM tasks WHERE delegated_by=$1 AND deleted_at IS NULL`, parentID).Scan(&n)
	return n
}

// scopeEntry is one requested child-scope row. scope may arrive as a bare
// string ("api.example.com") or an object {kind,value,host}.
type scopeEntry struct {
	Kind  string
	Value string
	Host  string
}

func parseDelegateScope(raw json.RawMessage) ([]scopeEntry, error) {
	// An omitted scope means "inherit the parent scope" — an equal subset.
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return []scopeEntry{}, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("scope must be an array of hosts or {kind,value} rows: %w", err)
	}
	out := make([]scopeEntry, 0, len(items))
	for _, item := range items {
		var e scopeEntry
		var s string
		if json.Unmarshal(item, &s) == nil {
			e.Value = strings.TrimSpace(s)
		} else if json.Unmarshal(item, &e) != nil {
			return nil, fmt.Errorf("invalid scope entry: %s", string(item))
		}
		host := strings.TrimSpace(e.Host)
		if host == "" {
			host = strings.TrimSpace(e.Value)
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		e.Host = strings.TrimSuffix(strings.ToLower(host), ".")
		if e.Kind == "" {
			e.Kind = inferScopeKind(e.Value)
		}
		out = append(out, e)
	}
	return out, nil
}

func inferScopeKind(value string) string {
	v := strings.TrimSpace(value)
	if strings.Contains(v, "/") {
		if _, _, err := net.ParseCIDR(v); err == nil {
			return "cidr"
		}
	}
	if net.ParseIP(strings.TrimSuffix(v, ".")) != nil {
		return "ip"
	}
	if strings.Contains(v, ".") {
		return "subdomain"
	}
	return "keyword"
}

// delegateScopeKinds are the scope row kinds AddAgentScope accepts. An explicit
// kind outside this set is refused rather than silently stored.
var delegateScopeKinds = map[string]bool{
	"company": true, "root_domain": true, "subdomain": true,
	"ip": true, "cidr": true, "icp": true, "keyword": true,
}

func isHostScopeKind(kind string) bool {
	switch kind {
	case "root_domain", "subdomain", "ip", "cidr":
		return true
	}
	return false
}

func canonicalScopeValue(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// parentScopeKeys indexes the parent's declared scope rows by (kind, canonical
// value). Company rows are keyed by BOTH numeric id and name so a child can name
// the same company either way. Host-bearing rows are indexed too, but their
// subset check goes through ScopeAllowsHost (which admits narrower hosts/nets).
func parentScopeKeys(rows []db.TaskScope) map[string]bool {
	keys := make(map[string]bool, len(rows)*2)
	for _, r := range rows {
		kind := strings.ToLower(strings.TrimSpace(r.Kind))
		switch kind {
		case "company":
			if r.CompanyID != nil && *r.CompanyID > 0 {
				keys[kind+"\x00"+canonicalScopeValue(strconv.FormatInt(*r.CompanyID, 10))] = true
			}
			if r.CompanyName != "" {
				keys[kind+"\x00"+canonicalScopeValue(r.CompanyName)] = true
			}
		case "root_domain", "subdomain":
			keys[kind+"\x00"+canonicalScopeValue(r.Domain)] = true
		case "ip", "cidr":
			keys[kind+"\x00"+canonicalScopeValue(r.Net)] = true
		case "icp", "keyword":
			keys[kind+"\x00"+canonicalScopeValue(r.Value)] = true
		}
	}
	return keys
}

// validateDelegateScope is the G-scope gate: every requested child scope row
// must be a subset of a parent row. Host-bearing kinds keep the project's host
// gate (ScopeAllowsHost); non-host kinds require an exact (kind, canonical
// value) match in the parent. Unknown kinds are refused outright.
func validateDelegateScope(as *db.AssetStore, parentID int64, parentRows []db.TaskScope, entries []scopeEntry) error {
	parentKeys := parentScopeKeys(parentRows)
	for i := range entries {
		e := &entries[i]
		kind := strings.ToLower(strings.TrimSpace(e.Kind))
		if !delegateScopeKinds[kind] {
			return fmt.Errorf("invalid scope kind %q (want company/root_domain/subdomain/ip/cidr/icp/keyword)", e.Kind)
		}
		e.Kind = kind // normalise before the row is written to the child

		if isHostScopeKind(kind) {
			if e.Host == "" {
				return fmt.Errorf("scope row kind %q needs a host value", kind)
			}
			allowed, err := as.ScopeAllowsHost(parentID, e.Host)
			if err != nil {
				return fmt.Errorf("scope check failed: %w", err)
			}
			// An equal row is always a subset, even where the host gate cannot
			// parse the value as a host (e.g. a CIDR written as ip/cidr).
			value := canonicalScopeValue(e.Value)
			if value == "" {
				value = canonicalScopeValue(e.Host)
			}
			if !allowed && !parentKeys[kind+"\x00"+value] {
				return fmt.Errorf("scope host %q is not inside parent task %d scope (widening is not allowed)", e.Host, parentID)
			}
			continue
		}

		// Non-host kinds (company/icp/keyword) never reach the host gate: they
		// must be declared by the parent as the same kind with the same value.
		value := canonicalScopeValue(e.Value)
		if value == "" {
			value = canonicalScopeValue(e.Host)
		}
		if value == "" {
			return fmt.Errorf("scope row kind %q needs a value", kind)
		}
		if !parentKeys[kind+"\x00"+value] {
			return fmt.Errorf("scope row (%s,%s) is not in parent task %d scope (widening is not allowed)", kind, value, parentID)
		}
		e.Value = value
	}
	return nil
}

// copyParentScope copies all of a parent's scope rows into the child (used when
// the delegate call omits an explicit narrower scope â€” an equal subset).
func copyParentScope(as *db.AssetStore, parentID, childID int64) error {
	rows, err := as.ListTaskScope(parentID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		value := ""
		switch r.Kind {
		case "root_domain", "subdomain":
			value = r.Domain
		case "ip", "cidr":
			value = r.Net
		case "company":
			if r.CompanyID != nil {
				value = strconv.FormatInt(*r.CompanyID, 10)
			} else {
				value = r.CompanyName
			}
		case "icp", "keyword":
			value = r.Value
		}
		if value == "" {
			continue
		}
		if _, err := as.AddAgentScope(childID, r.Kind, value, "delegated from parent task "+strconv.FormatInt(parentID, 10), db.ScopeSourceDelegated); err != nil {
			return fmt.Errorf("copy scope %s/%s: %w", r.Kind, value, err)
		}
	}
	return nil
}

// toolDelegate builds the delegate tool. It is registered in orchestrationTools
// so every orchestration agent can compose a squad.
func (s *Server) toolDelegate() actool.CoreTool {
	return wrTool("delegate",
		"Delegate one piece of work to a specialist role. Validates the role and that scope is a subset of this task's scope, then creates and starts a child task carrying the role. Returns a structured result built from the child's rows: task_id, role, candidates, evidence, coverage_summary, open_questions. The caller's role and task id are taken from the run context, never from arguments.",
		objSchema(map[string]any{
			"role":      strParam("required: an active role name (e.g. recon, webapp, critic, validator, reporter). Unknown roles are refused with the list of known roles."),
			"goal":      strParam("required: what the child must achieve"),
			"scope":     map[string]any{"type": "array", "description": "optional: a SUBSET of this task's scope â€” hosts, or {kind,value} rows (kind: root_domain/subdomain/ip/cidr/company/icp/keyword). Omit to inherit the full parent scope. Widening is refused.", "items": map[string]any{"type": "string"}},
			"done_when": strParam("optional: the deliverable that marks this delegation done; stored with the child task"),
		}, "role", "goal"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Role     string          `json:"role"`
				Goal     string          `json:"goal"`
				Scope    json.RawMessage `json:"scope"`
				DoneWhen string          `json:"done_when"`
			}
			_ = json.Unmarshal(in, &a)
			if strings.TrimSpace(a.Role) == "" {
				return actool.Errorf("delegation refused: role is required"), nil
			}
			if strings.TrimSpace(a.Goal) == "" {
				return actool.Errorf("delegation refused: goal is required"), nil
			}

			pg := s.m.PG()
			parentID, actor := delegateParentID(ctx)
			if parentID <= 0 {
				return actool.Errorf("delegation refused: no parent task in run context"), nil
			}

			// Caller role comes from the task row, never from a model argument.
			callerRole, _ := roleResolverFromDB(pg)(parentID)
			if callerRole != "" {
				caps, _, err := manifestForRole(ctx, pg, callerRole)
				if err == nil && !hasCapability(caps, db.CapabilityManage) {
					return actool.Errorf(fmt.Sprintf("delegation refused: role %q lacks %q capability", callerRole, db.CapabilityManage)), nil
				}
			}

			// 1. Child role must exist and be active; refused with known-role list.
			if _, _, err := manifestForRole(ctx, pg, strings.TrimSpace(a.Role)); err != nil {
				return actool.Errorf("delegation refused: " + err.Error()), nil
			}

			// 2. Depth / width caps.
			maxDepth, maxChildren := delegateCaps(pg)
			if d := delegateDepth(pg, parentID); d >= maxDepth {
				return actool.Errorf(fmt.Sprintf("delegation refused: depth cap %d reached (parent task %d is at depth %d)", maxDepth, parentID, d)), nil
			}
			if n := delegateChildCount(pg, parentID); n >= maxChildren {
				return actool.Errorf(fmt.Sprintf("delegation refused: width cap %d reached (task %d already has %d children)", maxChildren, parentID, n)), nil
			}

			// 3. Scope subset validation. Host-bearing rows keep the project's
			// ScopeAllowsHost gate; non-host rows are matched (kind, canonical
			// value) against the parent's declared rows — no widening of any type.
			as := s.m.Assets()
			if as == nil {
				return actool.Errorf("delegation refused: asset store unavailable for scope validation"), nil
			}
			parentRows, err := as.ListTaskScope(parentID)
			if err != nil {
				return actool.Errorf("delegation refused: read parent scope: " + err.Error()), nil
			}
			entries, err := parseDelegateScope(a.Scope)
			if err != nil {
				return actool.Errorf("delegation refused: " + err.Error()), nil
			}
			if err := validateDelegateScope(as, parentID, parentRows, entries); err != nil {
				return actool.Errorf("delegation refused: " + err.Error()), nil
			}

			// 4. Create the child atomically with role + delegated_by. done_when is
			// stored by appending to the description (there is no task metadata
			// column; see the delegation contract note in the delivery report).
			desc := strings.TrimSpace(a.Goal)
			if dw := strings.TrimSpace(a.DoneWhen); dw != "" {
				desc += "\n[done_when] " + dw
			}
			child, err := s.m.CreateTaskWithOptions(desc, a.Goal, db.TaskCreateOptions{
				Name:        "delegate:" + strings.TrimSpace(a.Role),
				Role:        strings.TrimSpace(a.Role),
				DelegatedBy: parentID,
			})
			if err != nil {
				return actool.Errorf("delegation failed: " + err.Error()), nil
			}
			if err := s.m.PG().SetParentRef(delegateTaskID(child.ID), strconv.FormatInt(parentID, 10)); err != nil {
				return actool.Errorf("delegation failed to link parent: " + err.Error()), nil
			}
			if len(entries) == 0 {
				if err := copyParentScope(as, parentID, delegateTaskID(child.ID)); err != nil {
					return actool.Errorf("delegation failed to copy scope: " + err.Error()), nil
				}
			} else {
				for _, e := range entries {
					if _, err := as.AddAgentScope(delegateTaskID(child.ID), e.Kind, e.Value, "delegated from parent task "+strconv.FormatInt(parentID, 10), db.ScopeSourceDelegated); err != nil {
						return actool.Errorf("delegation failed to add scope: " + err.Error()), nil
					}
				}
			}
			_ = actor // audit attribution: the run-context actor is what the gate saw.

			// 5. Start on the existing launch path so the run loop + trace tools work.
			s.launchTask(child, a.Goal, false)

			res, err := buildDelegateResult(ctx, pg, delegateTaskID(child.ID), strings.TrimSpace(a.Role))
			if err != nil {
				return actool.Errorf(fmt.Sprintf("delegation created task %s but result build failed: %v", child.ID, err)), nil
			}
			return jsonResult(res)
		})
}

func delegateTaskID(s string) int64 {
	id, _ := strconv.ParseInt(s, 10, 64)
	return id
}

// delegateCandidate / delegateEvidence are the row-backed result shapes.
type delegateCandidate struct {
	FindingID int64  `json:"finding_id"`
	Name      string `json:"name"`
	Class     string `json:"class"`
	State     string `json:"state"`
	Worker    string `json:"worker"`
}

type delegateEvidence struct {
	FindingID int64  `json:"finding_id"`
	Ref       string `json:"ref"`
}

// delegateResult is FR-012's structured delegation result. Every field is read
// from the child task's DB rows; none is copied from the model's prompt text.
type delegateResult struct {
	TaskID          string              `json:"task_id"`
	Role            string              `json:"role"`
	Candidates      []delegateCandidate `json:"candidates"`
	Evidence        []delegateEvidence  `json:"evidence"`
	CoverageSummary *db.CoverageSummary `json:"coverage_summary"`
	OpenQuestions   []string            `json:"open_questions"`
}

// buildDelegateResult assembles the structured result from DB rows. Exposed so
// the test can assert a value that could not have come from the prompt text
// (e.g. a DB-assigned finding id / worker written after delegation).
func buildDelegateResult(ctx context.Context, pg *db.DB, taskID int64, role string) (*delegateResult, error) {
	res := &delegateResult{
		TaskID: strconv.FormatInt(taskID, 10), Role: role,
		Candidates: []delegateCandidate{}, Evidence: []delegateEvidence{}, OpenQuestions: []string{},
	}
	// Role is read back from the row, not trusted from the caller's string.
	var dbRole sql.NullString
	if err := pg.QueryRowContext(ctx, `SELECT COALESCE(role,'') FROM tasks WHERE id=$1`, taskID).Scan(&dbRole); err == nil && dbRole.Valid && dbRole.String != "" {
		res.Role = dbRole.String
	}
	rows, err := pg.QueryContext(ctx, `
SELECT id, COALESCE(name,''), COALESCE(vulnclass,''), COALESCE(lifecycle_state,'draft'), COALESCE(worker,'')
FROM findings WHERE task_id=$1 ORDER BY id`, taskID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c delegateCandidate
		if err := rows.Scan(&c.FindingID, &c.Name, &c.Class, &c.State, &c.Worker); err != nil {
			rows.Close()
			return nil, err
		}
		res.Candidates = append(res.Candidates, c)
		if c.State == db.LifecycleDraft {
			res.OpenQuestions = append(res.OpenQuestions, fmt.Sprintf("finding #%d (%s) is still a draft", c.FindingID, c.Name))
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	// Evidence refs come from event rows and traffic bindings, not from the model.
	evRows, err := pg.QueryContext(ctx, `
SELECT fe.finding_id, fe.evidence::text
FROM finding_events fe JOIN findings f ON f.id=fe.finding_id
WHERE f.task_id=$1 AND fe.event_type='evidence' ORDER BY fe.id`, taskID)
	if err != nil {
		return nil, err
	}
	for evRows.Next() {
		var findingID int64
		var raw string
		if err := evRows.Scan(&findingID, &raw); err != nil {
			evRows.Close()
			return nil, err
		}
		// The production writer stores [{"kind","ref"}] (AttachFindingEvidence).
		// Parse that schema; also tolerate an empty/null array and the legacy
		// bare-string array so an old event row still contributes its ref.
		var refs []struct {
			Kind string `json:"kind"`
			Ref  string `json:"ref"`
		}
		if err := json.Unmarshal([]byte(raw), &refs); err == nil {
			for _, ref := range refs {
				if ref.Ref != "" {
					res.Evidence = append(res.Evidence, delegateEvidence{FindingID: findingID, Ref: ref.Ref})
				}
			}
		} else {
			var bare []string
			if json.Unmarshal([]byte(raw), &bare) == nil {
				for _, ref := range bare {
					if ref != "" {
						res.Evidence = append(res.Evidence, delegateEvidence{FindingID: findingID, Ref: ref})
					}
				}
			}
		}
	}
	if err := evRows.Err(); err != nil {
		evRows.Close()
		return nil, err
	}
	evRows.Close()

	sum, err := pg.CoverageSummary(taskID)
	if err != nil {
		return nil, err
	}
	res.CoverageSummary = sum
	return res, nil
}
