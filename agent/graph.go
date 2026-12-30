package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// Phase 018: native agent-squad runtime — the coordinator over the persisted
// agent graph (db/agent_graph.go). Ported from Strix v1.7.1
// strix/core/agents.py:25-684 (Apache-2.0); see NOTICE for attribution.
// Statuses, active/terminal sets and the structured completion contract follow
// 018 FR-002..FR-018; scope subset checks follow 016 FR-004 semantics.

// Agent lifecycle statuses (018 FR-002 — exact set).
const (
	AgentStatusRunning      = "running"
	AgentStatusWaiting      = "waiting"
	AgentStatusBudgetPaused = "budget_paused"
	AgentStatusCompleted    = "completed"
	AgentStatusStopped      = "stopped"
	AgentStatusCrashed      = "crashed"
	AgentStatusFailed       = "failed"
)

// IsAgentStatusActive reports whether the node still counts toward the
// run-completion condition (018 FR-018).
func IsAgentStatusActive(status string) bool {
	switch status {
	case AgentStatusRunning, AgentStatusWaiting, AgentStatusBudgetPaused:
		return true
	}
	return false
}

// IsAgentStatusTerminal reports whether the node is finished for good.
func IsAgentStatusTerminal(status string) bool {
	switch status {
	case AgentStatusCompleted, AgentStatusStopped, AgentStatusCrashed, AgentStatusFailed:
		return true
	}
	return false
}

// Spawn limits (018 FR-003) and wait limits (FR-008/FR-014).
const (
	MaxAgentDepth      = 3
	MaxAgentSkills     = 5
	PreferredSkillsMin = 1
	PreferredSkillsMax = 3
	DefaultWaitSeconds = 300
	MaxWaitSeconds     = 900
	MaxIdleRechecks    = 3
)

// Message types and priorities (018 FR-006).
var (
	agentMessageTypes    = map[string]bool{"query": true, "instruction": true, "information": true, "completion": true}
	agentMessagePrioriti = map[string]bool{"low": true, "normal": true, "high": true, "urgent": true}
)

// ErrRefusal is a structured spawn/delivery refusal; Reason is the stable
// machine reason the tools surface.
type ErrRefusal struct {
	Reason  string
	Details string
}

func (e *ErrRefusal) Error() string {
	if e.Details == "" {
		return e.Reason
	}
	return e.Reason + ": " + e.Details
}

// SpawnInput is the validated input of Coordinator.Spawn.
type SpawnInput struct {
	ParentID       string
	Name           string
	Task           string
	Role           string
	Skills         []string
	InheritContext bool
	Scope          json.RawMessage // {kind,value} rows or omit to inherit the full parent scope
}

// ChildDescriptor is the structured create_agent result (018 US1): what the
// manager needs to reason about coverage without parsing prose.
type ChildDescriptor struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Role     string   `json:"role"`
	Skills   []string `json:"skills"`
	ParentID string   `json:"parent_id"`
	Depth    int      `json:"depth"`
	TaskID   int64    `json:"task_id"`
	Status   string   `json:"status"`
}

// Coordinator owns one task's agent graph: persistence, mailboxes, waits and
// the crash-safety snapshot. Runtime hooks (spawnProcess, onInterrupt) are
// injected by the engine wiring; tests inject fakes.
type Coordinator struct {
	DB     *db.DB
	TaskID int64
	// ctx cancels blocked waits on engine shutdown; nil = never cancel (tests).
	ctx context.Context

	mu         sync.Mutex
	interrupts map[string]*interruptSlot                                     // node id -> turn/wait wake channel (T022)
	stalled    map[string]bool                                               // node id -> stall notice already sent this idle period (FR-014)
	spawnHook  func(parent db.AgentNode, child *db.AgentNode) (int64, error) // returns child task id
	parkHook   func(nodeID string) error
	resumeHook func(nodeID string) error
	stopHook   func(nodeID string, graceful bool) error
}

// NewCoordinator builds a coordinator over an open DB for one task.
func NewCoordinator(database *db.DB, taskID int64) *Coordinator {
	return &Coordinator{DB: database, TaskID: taskID}
}

// SetCancelContext wires engine shutdown into blocked waits.
func (c *Coordinator) SetCancelContext(ctx context.Context) { c.ctx = ctx }

// interruptSlot is the per-node wake channel. A running turn and a blocked wait
// share one slot (refcounted), so a delivery during wait_for_agents is not lost
// when the wait returns and the turn keeps running (T022).
type interruptSlot struct {
	ch   chan struct{}
	refs int
}

// acquireInterrupt registers one consumer on the node's wake channel.
func (c *Coordinator) acquireInterrupt(nodeID string) chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.interrupts == nil {
		c.interrupts = map[string]*interruptSlot{}
	}
	s := c.interrupts[nodeID]
	if s == nil {
		s = &interruptSlot{ch: make(chan struct{}, 1)}
		c.interrupts[nodeID] = s
	}
	s.refs++
	return s.ch
}

// releaseInterrupt drops one consumer; the channel is removed with the last one.
func (c *Coordinator) releaseInterrupt(nodeID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.interrupts[nodeID]
	if s == nil {
		return
	}
	s.refs--
	if s.refs <= 0 {
		delete(c.interrupts, nodeID)
	}
}

// signalInterrupt wakes the node's turn or wait without blocking.
func (c *Coordinator) signalInterrupt(nodeID string) {
	c.mu.Lock()
	s := c.interrupts[nodeID]
	c.mu.Unlock()
	if s == nil {
		return
	}
	select {
	case s.ch <- struct{}{}:
	default:
	}
}

// BeginTurn arms the node's interrupt channel for one running turn and returns
// the release func the caller defers (T022). Send stays the only producer.
// The release func also drops the node's wait claim: FR-008 allows one blocking
// wait per turn, so the claim must end with the turn rather than with the
// delivery. A claim that outlived its turn refused the next turn's wait; a
// claim cleared by a delivery let one turn block twice.
func (c *Coordinator) BeginTurn(nodeID string) func() {
	// A claim still standing when a turn begins belongs to an earlier turn: the
	// turn that took it either finished without releasing it or died holding it.
	// Turns for one node are serialized by the task's own single-runner
	// guarantee, so clearing it here cannot cancel a live turn's guard - it only
	// stops a crashed turn from refusing the next turn's wait for the full TTL.
	c.releaseWaitClaim(nodeID)
	c.acquireInterrupt(nodeID)
	var once sync.Once
	return func() {
		once.Do(func() {
			c.releaseInterrupt(nodeID)
			c.releaseWaitClaim(nodeID)
		})
	}
}

// TurnInterrupt drains the messages a delivery left for a running turn. It is
// called at a tool-call boundary, i.e. after the previous tool result is saved
// (T022). It reports whether a message was waiting.
func (c *Coordinator) TurnInterrupt(nodeID string) (string, bool) {
	c.mu.Lock()
	s := c.interrupts[nodeID]
	c.mu.Unlock()
	if s == nil {
		return "", false
	}
	select {
	case <-s.ch:
	default:
		return "", false
	}
	msgs, err := c.ConsumePending(nodeID)
	if err != nil || len(msgs) == 0 {
		return "", false
	}
	c.clearStall(nodeID) // a delivery ends the idle period; the turn's wait claim stays
	return formatAgentMessages(msgs), true
}

// formatAgentMessages renders a mailbox drain for the model.
func formatAgentMessages(msgs []*db.AgentMessage) string {
	var b strings.Builder
	for _, m := range msgs {
		fmt.Fprintf(&b, "[from %s · %s · %s] %s\n", m.Sender, m.Type, m.Priority, m.Body)
	}
	return strings.TrimRight(b.String(), "\n")
}

// Park marks the node budget_paused and invokes the runtime park hook (T-024).
func (c *Coordinator) Park(nodeID, reason string) error {
	if _, err := c.SetStatus(nodeID, AgentStatusBudgetPaused, reason); err != nil {
		return err
	}
	if c.parkHook != nil {
		return c.parkHook(nodeID)
	}
	return nil
}

// Resume returns a budget_paused node to waiting and invokes the runtime resume
// hook (T-024). Any other status is left alone.
func (c *Coordinator) Resume(nodeID string) error {
	n, err := c.DB.GetAgentNode(nodeID)
	if err != nil {
		return err
	}
	if n.Status != AgentStatusBudgetPaused {
		return nil
	}
	if c.resumeHook != nil {
		if err := c.resumeHook(nodeID); err != nil {
			return err
		}
	}
	_, err = c.SetStatus(nodeID, AgentStatusWaiting, "budget")
	return err
}

// markStalled records the one stall notice of an idle period; first=true only
// for the caller that has to send it.
func (c *Coordinator) markStalled(nodeID string) (first bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stalled == nil {
		c.stalled = map[string]bool{}
	}
	if c.stalled[nodeID] {
		return false
	}
	c.stalled[nodeID] = true
	return true
}

// clearStalled forgets the stall notice after a delivery.
func (c *Coordinator) clearStalled(nodeID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.stalled, nodeID)
}

// SetSpawnHook installs the runtime callback that starts a child's worker loop
// (018 T-021) and returns the created child task id. Nil = graph-only (tests).
func (c *Coordinator) SetSpawnHook(f func(parent db.AgentNode, child *db.AgentNode) (int64, error)) {
	c.spawnHook = f
}

// SetParkResumeHooks install the budget park/resume runtime callbacks (T-024).
func (c *Coordinator) SetParkResumeHooks(park, resume func(nodeID string) error) {
	c.parkHook = park
	c.resumeHook = resume
}

// SetStopHook installs the graceful-stop runtime callback (FR-012).
func (c *Coordinator) SetStopHook(f func(nodeID string, graceful bool) error) {
	c.stopHook = f
}

// NewNodeID returns an 8-hex-char node id (018 US1: 8-character id). Exported
// for the server wiring, which creates the lazily-ensured root vertex.
func NewNodeID() string { return newAgentID() }

// newAgentID returns an 8-hex-char node id (018 US1: 8-character id).
func newAgentID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		// Deterministic fallback: crypto/rand is unavailable only on broken
		// systems; a timestamp-derived id keeps the run alive.
		return fmt.Sprintf("%08x", time.Now().UnixNano()&0xffffffff)
	}
	return hex.EncodeToString(b)
}

// RoleOf returns the caller's role from the run context (016 header).
func roleSnapshotFor(role string) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"role": role})
}

// Spawn validates and creates one child node (018 FR-003/FR-004).
func (c *Coordinator) Spawn(ctx context.Context, in SpawnInput) (*ChildDescriptor, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Task = strings.TrimSpace(in.Task)
	in.Role = strings.TrimSpace(in.Role)
	if in.Name == "" || in.Task == "" {
		return nil, &ErrRefusal{Reason: "invalid_spawn", Details: "name and task are required"}
	}
	if in.ParentID == "" {
		return nil, &ErrRefusal{Reason: "invalid_spawn", Details: "parent id is required"}
	}
	parent, err := c.DB.GetAgentNode(in.ParentID)
	if err != nil {
		return nil, &ErrRefusal{Reason: "parent_not_found", Details: err.Error()}
	}
	// A coordinator owns exactly one task's graph: a node from another task as
	// parent would be checked against that task's scope, so the spawning task's
	// own scope would never be the thing enforced.
	if parent.TaskID != c.TaskID {
		return nil, &ErrRefusal{Reason: "cross_task_parent",
			Details: fmt.Sprintf("parent belongs to task %d, this graph is task %d", parent.TaskID, c.TaskID)}
	}

	role, err := c.DB.GetRole(ctx, in.Role)
	if err != nil || role == nil {
		return nil, &ErrRefusal{Reason: "unknown_role", Details: in.Role}
	}
	if !role.Active {
		return nil, &ErrRefusal{Reason: "role_inactive", Details: in.Role}
	}

	depth := c.depthOf(parent)
	if depth >= MaxAgentDepth {
		return nil, &ErrRefusal{Reason: "max_depth", Details: fmt.Sprintf("limit is %d", MaxAgentDepth)}
	}
	if len(in.Skills) > MaxAgentSkills {
		return nil, &ErrRefusal{Reason: "skill_cap", Details: fmt.Sprintf("maximum is %d, requested %d", MaxAgentSkills, len(in.Skills))}
	}

	nodes, err := c.DB.ListByTask(c.TaskID)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n.Task == in.Task {
			return nil, &ErrRefusal{Reason: "duplicate_task", Details: n.ID}
		}
	}

	// Scope subset (FR-004). The parent's effective scope is its own declared
	// rows, or — when it declares none — the run's task_scope rows: "no scope on
	// the node" means "inherit the run's", never "admits anything". A child that
	// inherits is stored with the RESOLVED rows, so a {} node can never become an
	// unconstrained parent one hop down.
	parentRows, err := c.effectiveScope(parent)
	if err != nil {
		return nil, err
	}
	childRows, err := scopeRows(in.Scope)
	if err != nil {
		return nil, &ErrRefusal{Reason: "invalid_scope", Details: err.Error()}
	}
	scope := in.Scope
	if len(childRows) == 0 {
		scope = mustJSON(parentRows)
	} else {
		if len(parentRows) == 0 {
			return nil, &ErrRefusal{Reason: "no_parent_scope",
				Details: "this run declares no scope, so a child cannot be granted one"}
		}
		if err := scopeIsSubset(in.Scope, mustJSON(parentRows)); err != nil {
			return nil, &ErrRefusal{Reason: "scope_widening", Details: err.Error()}
		}
	}

	snapshot, err := roleSnapshotFor(role.Name)
	if err != nil {
		return nil, err
	}
	child := &db.AgentNode{
		ID:           newAgentID(),
		TaskID:       c.TaskID,
		ParentID:     &parent.ID,
		Name:         in.Name,
		RoleKey:      role.Name,
		RoleSnapshot: snapshot,
		Status:       AgentStatusRunning,
		Task:         in.Task,
		Skills:       mustJSON(in.Skills),
		Scope:        scope,
	}
	if err := c.DB.InsertNode(child); err != nil {
		return nil, err
	}

	// Runtime hook: start the child's worker loop (T-021). Graph-only mode
	// (no hook) keeps the node and lets tests drive lifecycle by hand.
	if c.spawnHook != nil {
		childTaskID, err := c.spawnHook(*parent, child)
		if err != nil {
			_, _ = c.DB.UpdateStatus(child.ID, AgentStatusFailed, "")
			return nil, err
		}
		child.ChildTaskID = &childTaskID
		if _, err := c.DB.Exec(`UPDATE agent_nodes SET child_task_id=$2 WHERE id=$1`, child.ID, childTaskID); err != nil {
			return nil, err
		}
	}

	if err := c.saveSnapshot(); err != nil {
		return nil, err
	}
	skills := []string{}
	_ = json.Unmarshal(child.Skills, &skills)
	return &ChildDescriptor{
		ID:       child.ID,
		Name:     child.Name,
		Role:     child.RoleKey,
		Skills:   skills,
		ParentID: parent.ID,
		Depth:    depth + 1,
		TaskID:   c.TaskID,
		Status:   child.Status,
	}, nil
}

// depthOf counts ancestors up to the root.
func (c *Coordinator) depthOf(n *db.AgentNode) int {
	depth := 0
	cur := n
	for cur != nil && cur.ParentID != nil && depth < MaxAgentDepth+2 {
		parent, err := c.DB.GetAgentNode(*cur.ParentID)
		if err != nil {
			break
		}
		cur = parent
		depth++
	}
	return depth
}

// scopeRow is one {kind,value} pair of a node's scope JSON.
type scopeRow struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func scopeRows(raw json.RawMessage) ([]scopeRow, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	// {} and [] are the "no explicit scope" shapes: the node inherits the run's
	// task_scope rows (see effectiveScope), never an open-ended anything.
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "{}" || trimmed == "null" {
		return nil, nil
	}
	var rows []scopeRow
	if err := json.Unmarshal(raw, &rows); err == nil {
		return rows, nil
	}
	// A bare array of host strings is admitted for tool ergonomics.
	var hosts []string
	if err := json.Unmarshal(raw, &hosts); err == nil {
		out := make([]scopeRow, 0, len(hosts))
		for _, h := range hosts {
			out = append(out, scopeRow{Kind: "host", Value: h})
		}
		return out, nil
	}
	return nil, fmt.Errorf("scope must be an array of {kind,value} rows or hosts")
}

// effectiveScope is the scope a node's children are checked against: the node's
// own declared rows, or the run's task_scope rows when it declares none. An
// empty result means the run declares no scope at all, which admits nothing.
func (c *Coordinator) effectiveScope(n *db.AgentNode) ([]scopeRow, error) {
	rows, err := scopeRows(n.Scope)
	if err != nil {
		return nil, &ErrRefusal{Reason: "invalid_scope", Details: err.Error()}
	}
	if len(rows) > 0 {
		return rows, nil
	}
	return c.taskScopeRows()
}

// taskScopeRows reads the run's host-bearing task_scope rows as graph scope
// rows: the operator's declaration is the root of every subset check.
func (c *Coordinator) taskScopeRows() ([]scopeRow, error) {
	if c.DB == nil || c.TaskID <= 0 {
		return nil, nil
	}
	ts, err := c.DB.Assets().ListTaskScope(c.TaskID)
	if err != nil {
		return nil, err
	}
	out := make([]scopeRow, 0, len(ts))
	for _, r := range ts {
		switch strings.ToLower(strings.TrimSpace(r.Kind)) {
		case "root_domain", "subdomain":
			if v := strings.TrimSpace(r.Domain); v != "" {
				out = append(out, scopeRow{Kind: strings.ToLower(r.Kind), Value: v})
			}
		case "ip", "cidr":
			if v := strings.TrimSpace(r.Net); v != "" {
				out = append(out, scopeRow{Kind: strings.ToLower(r.Kind), Value: v})
			}
		case "company":
			// A company row is the operator choosing a company; the hosts it
			// covers are that company's own declared scope, which is operator
			// data as well. Resolve them HERE, at spawn time, and hand the child
			// the resolved host rows: the child keeps that snapshot, so a host
			// added to the company later cannot widen a run already spawned.
			// A company that declares no hosts contributes nothing - a run
			// scoped to it can spawn nothing, which is the honest answer.
			rows, err := c.companyScopeRows(r)
			if err != nil {
				return nil, err
			}
			out = append(out, rows...)
		case "icp", "keyword":
			// An ICP registration or a keyword is the operator naming a group,
			// not a host: the hosts it covers are the declared scope of the
			// companies that sit under it. Resolve them here, at spawn time, so a
			// run scoped only by an ICP or a keyword can spawn at all - it used to
			// inherit zero host rows and refuse every spawn with no_parent_scope.
			// Same snapshot rule as the company case: a host added later cannot
			// widen a child that was already spawned.
			rows, err := c.icpKeywordScopeRows(strings.ToLower(r.Kind), r.Value)
			if err != nil {
				return nil, err
			}
			out = append(out, rows...)
		}
	}
	return out, nil
}

// companyScopeRows resolves one company row into the host rules that company
// declares. Company scope spells a domain rule "domain"; the graph speaks
// root_domain/subdomain/ip/cidr, so the rule is mapped, never re-invented.
func (c *Coordinator) companyScopeRows(r db.TaskScope) ([]scopeRow, error) {
	id := int64(0)
	if r.CompanyID != nil {
		id = *r.CompanyID
	} else if name := strings.TrimSpace(r.CompanyName); name != "" {
		comp, err := c.DB.Companies().GetCompanyByName(name)
		if err != nil {
			return nil, err
		}
		if comp == nil {
			return nil, nil
		}
		id = comp.ID
	}
	if id <= 0 {
		return nil, nil
	}
	return c.companyScopeRowsByID(id)
}

// companyScopeRowsByID is companyScopeRows once the company is known.
func (c *Coordinator) companyScopeRowsByID(id int64) ([]scopeRow, error) {
	if id <= 0 {
		return nil, nil
	}
	rules, err := c.DB.Companies().GetScope(id)
	if err != nil {
		return nil, err
	}
	out := make([]scopeRow, 0, len(rules))
	for _, rule := range rules {
		value := strings.TrimSpace(rule.Domain)
		if value == "" {
			value = strings.TrimSpace(rule.Value)
		}
		switch strings.ToLower(strings.TrimSpace(rule.Kind)) {
		case "domain", "root_domain":
			if value != "" {
				out = append(out, scopeRow{Kind: "root_domain", Value: value})
			}
		case "subdomain":
			if value != "" {
				out = append(out, scopeRow{Kind: "subdomain", Value: value})
			}
		case "ip", "cidr":
			if netValue := strings.TrimSpace(rule.Net); netValue != "" {
				out = append(out, scopeRow{Kind: strings.ToLower(rule.Kind), Value: netValue})
			} else if value != "" {
				out = append(out, scopeRow{Kind: strings.ToLower(rule.Kind), Value: value})
			}
		}
	}
	return out, nil
}

// icpKeywordScopeRows resolves an ICP registration or a keyword row into the
// host rules of the companies that declare it. A value no company declares
// contributes nothing: the operator has named a group that owns no hosts, and a
// run scoped to it can spawn nothing - the honest answer, not an inferred host.
func (c *Coordinator) icpKeywordScopeRows(kind, value string) ([]scopeRow, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if kind == "icp" {
		value = db.NormalizeICP(value)
	}
	ids, err := c.DB.Companies().CompaniesDeclaringScope(kind, value)
	if err != nil {
		return nil, err
	}
	var out []scopeRow
	for _, id := range ids {
		rows, err := c.companyScopeRowsByID(id)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

// scopeIsSubset proves child ⊆ parent row-by-row (018 FR-004, 016 semantics:
// same kind and value, or a host value admitted by the parent's cidr/ip rows).
func scopeIsSubset(child, parent json.RawMessage) error {
	cRows, err := scopeRows(child)
	if err != nil {
		return err
	}
	pRows, err := scopeRows(parent)
	if err != nil {
		return err
	}
	if len(pRows) == 0 {
		// nil/"{}" = the parent carries the run's full scope: any narrower
		// subset is admissible. An explicit empty array would refuse all rows,
		// but an empty scope is stored as {} by InsertNode, so empty rows here
		// always mean inherit.
		return nil
	}
	for _, cr := range cRows {
		// A wildcard is not a host: admitting "*.example.com" as a subdomain row
		// would hand the child every subdomain, which is a widening in disguise.
		if strings.Contains(cr.Value, "*") {
			return fmt.Errorf("%s %q is a wildcard, not a host or network", cr.Kind, cr.Value)
		}
		ok := false
		for _, pr := range pRows {
			switch {
			case strings.EqualFold(cr.Kind, pr.Kind) && strings.EqualFold(cr.Value, pr.Value):
				ok = true
			// Domain containment: a subdomain (or deeper root_domain spelling)
			// under a root_domain parent row is strictly narrower.
			case (pr.Kind == "root_domain" && cr.Kind == "subdomain") &&
				domainContained(cr.Value, pr.Value):
				ok = true
			case pr.Kind == "root_domain" && cr.Kind == "root_domain" &&
				domainContained(cr.Value, pr.Value):
				ok = true
			// A host child value is narrower than a cidr/ip parent row.
			case (pr.Kind == "cidr" || pr.Kind == "ip") &&
				(cr.Kind == "host" || cr.Kind == "" || cr.Kind == "ip" || cr.Kind == "cidr") &&
				valueInNet(cr.Value, pr.Value):
				ok = true
			}
			if ok {
				break
			}
		}
		if !ok {
			return fmt.Errorf("%s %q is not inside the parent scope", cr.Kind, cr.Value)
		}
	}
	return nil
}

// domainContained reports whether value is the parent domain itself or a
// subdomain of it (case-insensitive, dot-boundary respected).
func domainContained(value, parent string) bool {
	value = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	parent = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(parent), "."))
	if value == "" || parent == "" {
		return false
	}
	return value == parent || strings.HasSuffix(value, "."+parent)
}

// valueInNet reports whether host is contained in the parent net value, using
// real prefix arithmetic: an address inside the network, or a network whose
// whole range sits inside it.
func valueInNet(host, netValue string) bool {
	host = strings.TrimSpace(host)
	netValue = strings.TrimSpace(netValue)
	if strings.EqualFold(host, netValue) {
		return true
	}
	// Real containment: a host inside the network, or a narrower network fully
	// inside it. The old base-address prefix check admitted exactly one address
	// per network and refused every other one.
	_, parentNet, err := net.ParseCIDR(netValue)
	if err != nil {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return parentNet.Contains(ip)
	}
	if _, childNet, err := net.ParseCIDR(host); err == nil {
		first, last := childNet.IP, lastAddr(childNet)
		return parentNet.Contains(first) && (last == nil || parentNet.Contains(last))
	}
	return false
}

// lastAddr returns the highest address in n, or nil when IP and mask lengths differ.
func lastAddr(n *net.IPNet) net.IP {
	if len(n.IP) != len(n.Mask) {
		return nil
	}
	ip := make(net.IP, len(n.IP))
	copy(ip, n.IP)
	for i := range ip {
		ip[i] |= ^n.Mask[i]
	}
	return ip
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`[]`)
	}
	return b
}

// SetStatus moves a node (coordinator-owned transitions) and refreshes the
// snapshot. Refuses moves out of terminal states.
func (c *Coordinator) SetStatus(nodeID, status, waitKind string) (*db.AgentNode, error) {
	cur, err := c.DB.GetAgentNode(nodeID)
	if err != nil {
		return nil, err
	}
	if IsAgentStatusTerminal(cur.Status) {
		return nil, &ErrRefusal{Reason: "terminal", Details: cur.Status}
	}
	n, err := c.DB.UpdateStatus(nodeID, status, waitKind)
	if err != nil {
		return nil, err
	}
	if err := c.saveSnapshot(); err != nil {
		return nil, err
	}
	return n, nil
}

// GraphView is the structured graph the tool and the HTTP endpoint share
// (018 FR-009): an indented tree plus per-status counts.
type GraphView struct {
	TaskID int64           `json:"task_id"`
	Tree   []*GraphNodeRow `json:"tree"`
	Counts map[string]int  `json:"counts"`
	Total  int             `json:"total"`
	Active int             `json:"active"`
}

// GraphNodeRow is one line of the tree, depth-preordered.
type GraphNodeRow struct {
	ID       string          `json:"id"`
	ParentID *string         `json:"parent_id,omitempty"`
	Name     string          `json:"name"`
	Role     string          `json:"role"`
	Status   string          `json:"status"`
	Task     string          `json:"task"`
	Skills   []string        `json:"skills"`
	Depth    int             `json:"depth"`
	Self     bool            `json:"self"`
	Children []*GraphNodeRow `json:"children,omitempty"`
}

// Graph builds the tree for the given caller id (marked Self).
func (c *Coordinator) Graph(callerID string) (*GraphView, error) {
	nodes, err := c.DB.ListByTask(c.TaskID)
	if err != nil {
		return nil, err
	}
	byID := map[string]*GraphNodeRow{}
	var roots []*GraphNodeRow
	for _, n := range nodes {
		skills := []string{}
		_ = json.Unmarshal(n.Skills, &skills)
		byID[n.ID] = &GraphNodeRow{
			ID: n.ID, ParentID: n.ParentID, Name: n.Name, Role: n.RoleKey,
			Status: n.Status, Task: n.Task, Skills: skills,
		}
	}
	for _, n := range nodes {
		row := byID[n.ID]
		if n.ParentID != nil {
			if p, ok := byID[*n.ParentID]; ok {
				p.Children = append(p.Children, row)
				continue
			}
		}
		roots = append(roots, row)
	}
	var tree []*GraphNodeRow
	var walk func(rows []*GraphNodeRow, depth int)
	walk = func(rows []*GraphNodeRow, depth int) {
		for _, r := range rows {
			r.Depth = depth
			r.Self = r.ID == callerID
			tree = append(tree, r)
			if len(r.Children) > 0 {
				walk(r.Children, depth+1)
			}
		}
	}
	walk(roots, 0)

	counts := map[string]int{}
	active := 0
	for _, n := range nodes {
		counts[n.Status]++
		if IsAgentStatusActive(n.Status) {
			active++
		}
	}
	return &GraphView{TaskID: c.TaskID, Tree: tree, Counts: counts, Total: len(nodes), Active: active}, nil
}

// Reachability lists nodeID's descendants (depth-last), for stop cascades.
func (c *Coordinator) Reachability(nodeID string) ([]string, error) {
	nodes, err := c.DB.ListByTask(c.TaskID)
	if err != nil {
		return nil, err
	}
	children := map[string][]string{}
	for _, n := range nodes {
		if n.ParentID != nil {
			children[*n.ParentID] = append(children[*n.ParentID], n.ID)
		}
	}
	var out []string
	var walk func(id string)
	walk = func(id string) {
		for _, ch := range children[id] {
			out = append(out, ch)
			walk(ch)
		}
	}
	walk(nodeID)
	return out, nil
}

// Send delivers one message to a recipient mailbox (018 FR-006/FR-007).
// Running targets get an interrupt signal; parked targets are woken; terminal
// targets refuse with not_delivered in headless mode (headless=true).
func (c *Coordinator) Send(sender, recipient, msgType, priority, body string, headless bool) (*db.AgentMessage, string, error) {
	if recipient == sender {
		return nil, "refused_self", &ErrRefusal{Reason: "send_to_self", Details: "use a private note or a lifecycle tool"}
	}
	if !agentMessageTypes[msgType] {
		return nil, "invalid_type", &ErrRefusal{Reason: "invalid_type", Details: msgType}
	}
	if !agentMessagePrioriti[priority] {
		return nil, "invalid_priority", &ErrRefusal{Reason: "invalid_priority", Details: priority}
	}
	node, err := c.DB.GetAgentNode(recipient)
	if err != nil {
		return nil, "no_target", err
	}
	if IsAgentStatusTerminal(node.Status) {
		if headless {
			return nil, "not_delivered", &ErrRefusal{Reason: "not_delivered", Details: "target status: " + node.Status}
		}
	}
	var senderName string
	if sender != "" {
		if s, err := c.DB.GetAgentNode(sender); err == nil {
			senderName = s.Name
		}
	}
	msg, err := c.DB.InsertMessage(&db.AgentMessage{
		TaskID:    c.TaskID,
		Sender:    sender,
		Recipient: recipient,
		Type:      msgType,
		Priority:  priority,
		Body:      body,
	})
	if err != nil {
		return nil, "error", err
	}
	switch {
	case node.Status == AgentStatusBudgetPaused:
		_ = c.Resume(recipient) // an explicit delivery is a resume (T-024)
	case IsAgentStatusTerminal(node.Status):
		// interactive mode: parked as mailbox for the operator view; nothing to wake
	default:
		c.signalInterrupt(recipient)
	}
	if senderName != "" {
		_ = senderName // reserved for attribution display; ids stay the contract
	}
	if err := c.saveSnapshot(); err != nil {
		return nil, "error", err
	}
	return msg, "delivered", nil
}

// ConsumePending drains and marks-read a recipient's mailbox (FR-006).
func (c *Coordinator) ConsumePending(recipient string) ([]*db.AgentMessage, error) {
	msgs, err := c.DB.PendingFor(recipient)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		ids = append(ids, m.ID)
	}
	if err := c.DB.MarkRead(ids); err != nil {
		return nil, err
	}
	return msgs, nil
}

// WaitResult is the wait_for_agents outcome (FR-008).
type WaitResult struct {
	Status     string             `json:"status"` // delivered | timed_out | duplicate_wait | refused
	WaitedSecs int                `json:"waited_seconds"`
	Messages   []*db.AgentMessage `json:"messages,omitempty"`
	// Reason names why the wait did not block, in the agent's own terms. A bare
	// duplicate_wait told the agent nothing: it could not tell a second wait in
	// its own turn from a claim a dead turn left behind.
	Reason string `json:"reason,omitempty"`
	// ClaimAgeSeconds is how long the claim that refused this wait has been
	// held. Present on duplicate_wait when the claim has an age to report.
	ClaimAgeSeconds int `json:"claim_age_seconds,omitempty"`
}

// WaitForMessage blocks the caller once per turn until any message arrives or
// the timeout expires (default 300 s, hard ceiling, single-wait guard).
func (c *Coordinator) WaitForMessage(callerID string, timeoutSeconds int) (*WaitResult, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = DefaultWaitSeconds
	}
	if timeoutSeconds > MaxWaitSeconds {
		timeoutSeconds = MaxWaitSeconds
	}
	// The node must belong to this coordinator's task before anything is claimed
	// on it. A wait for a node outside the run is refused by name rather than
	// reported as a duplicate the agent could not explain.
	caller, err := c.DB.GetAgentNode(callerID)
	if err != nil {
		return nil, err
	}
	if c.TaskID != 0 && caller.TaskID != c.TaskID {
		return &WaitResult{
			Status: "refused",
			Reason: fmt.Sprintf("agent node %s belongs to task %d, not to this run's task %d", callerID, caller.TaskID, c.TaskID),
		}, fmt.Errorf("agent node %s belongs to task %d, not to this run's task %d", callerID, caller.TaskID, c.TaskID)
	}

	// Single-wait-per-turn (FR-008). The claim is the node row, so every caller
	// over this node agrees - including callers in another process - and it is
	// released at the turn boundary by BeginTurn, not by a delivery: a delivery
	// inside the turn must not open a second block in that same turn.
	claim, err := c.DB.ClaimWait(caller.TaskID, callerID)
	if err != nil {
		return nil, err
	}
	if !claim.Claimed {
		reason := "this node already holds a wait claim from an earlier turn of the same turn cycle"
		if claim.Age > 0 {
			reason = fmt.Sprintf("this node already holds a wait claim taken %s ago; a turn blocks at most once", claim.Age.Round(time.Second))
		}
		res := &WaitResult{Status: "duplicate_wait", Reason: reason}
		if claim.Age > 0 {
			res.ClaimAgeSeconds = int(claim.Age.Seconds())
		}
		return res, nil
	}
	if _, err := c.DB.UpdateStatus(callerID, AgentStatusWaiting, "agents"); err != nil {
		return nil, err
	}

	// Drain anything already queued first.
	if msgs, err := c.ConsumePending(callerID); err == nil && len(msgs) > 0 {
		// A message that was already waiting when the call started is a delivery
		// like any other, so the node must leave waiting here too. Leaving it
		// behind parked a node that had just received its instruction: it stayed
		// 'waiting' with an empty mailbox until the next turn happened to touch
		// it, which reads to the operator as a stuck agent.
		c.clearStall(callerID)
		_, _ = c.DB.UpdateStatus(callerID, AgentStatusRunning, "")
		return &WaitResult{Status: "delivered", Messages: msgs}, nil
	}

	ch := c.acquireInterrupt(callerID)
	defer c.releaseInterrupt(callerID)

	deadline := time.NewTimer(time.Duration(timeoutSeconds) * time.Second)
	defer deadline.Stop()
	select {
	case <-ch:
		msgs, err := c.ConsumePending(callerID)
		if err != nil {
			return nil, err
		}
		if len(msgs) == 0 {
			return &WaitResult{Status: "timed_out"}, nil
		}
		// Delivered: clear the wait guard and return to running.
		c.clearStall(callerID)
		_, _ = c.DB.UpdateStatus(callerID, AgentStatusRunning, "")
		return &WaitResult{Status: "delivered", Messages: msgs}, nil
	case <-deadline.C:
		// Idle recheck (FR-014): before parking the node, re-check the mailbox at
		// most MaxIdleRechecks times. A message that landed as the deadline fired
		// is delivered instead of lost; an empty mailbox surfaces one stall
		// notice to the parent. The count is fixed, so this cannot spin.
		for i := 0; i < MaxIdleRechecks; i++ {
			if msgs, err := c.ConsumePending(callerID); err == nil && len(msgs) > 0 {
				c.clearStall(callerID)
				_, _ = c.DB.UpdateStatus(callerID, AgentStatusRunning, "")
				return &WaitResult{Status: "delivered", WaitedSecs: timeoutSeconds, Messages: msgs}, nil
			}
		}
		if c.markStalled(callerID) {
			_ = c.StallNotice(callerID)
		}
		// The node honestly stays waiting; the next delivered message resumes it.
		return &WaitResult{Status: "timed_out", WaitedSecs: timeoutSeconds}, nil
	case <-c.ctxFor(callerID).Done():
		return nil, errors.New("coordinator canceled")
	}
}

// clearStall ends the node's idle period: the next idle period gets its own
// stall notice. It deliberately leaves the turn's wait claim alone.
func (c *Coordinator) clearStall(nodeID string) {
	c.clearStalled(nodeID)
	_ = c.saveSnapshot()
}

// releaseWaitClaim frees the node's single-wait claim at the turn boundary. It
// is bound to this coordinator's task, so a node from another run is never
// touched.
func (c *Coordinator) releaseWaitClaim(nodeID string) {
	if c.DB == nil || c.TaskID == 0 {
		return
	}
	_ = c.DB.ReleaseWaitClaim(c.TaskID, nodeID)
}

// ctxFor returns the cancellation context (engine shutdown) or Background.
func (c *Coordinator) ctxFor(nodeID string) context.Context {
	if c.ctx != nil {
		return c.ctx
	}
	return context.Background()
}

// TerminalNotice posts the no-one-waits-forever notice to parentID when a
// child reached a terminal state without a completion report (018 FR-011).
func (c *Coordinator) TerminalNotice(node *db.AgentNode, reason string) error {
	if node.ParentID == nil {
		return nil
	}
	body := map[string]any{
		"node_id": node.ID, "name": node.Name, "status": node.Status, "reason": reason,
		"task": node.Task,
	}
	raw, _ := json.Marshal(body)
	_, _, err := c.Send("", *node.ParentID, "information", "high",
		"terminal notice: "+string(raw), false)
	return err
}

// StallNotice surfaces a waiting node that got no message through all idle
// rechecks to its parent (018 FR-014). One notice per idle period.
func (c *Coordinator) StallNotice(nodeID string) error {
	node, err := c.DB.GetAgentNode(nodeID)
	if err != nil || node.ParentID == nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"node_id": node.ID, "name": node.Name, "status": node.Status,
		"reason": fmt.Sprintf("stalled: no message after %d idle rechecks", MaxIdleRechecks),
		"task":   node.Task,
	})
	_, _, err = c.Send("", *node.ParentID, "information", "high", "stall notice: "+string(body), false)
	return err
}

// Stop marks one node stopped (graceful: current turn finishes first via the
// stop hook) and optionally cascades descendants leaves-first (018 FR-012).
func (c *Coordinator) Stop(callerID, targetID string, cascade bool, reason string) ([]string, error) {
	if targetID == callerID {
		return nil, &ErrRefusal{Reason: "stop_self", Details: "use agent_finish or the run controls"}
	}
	target, err := c.DB.GetAgentNode(targetID)
	if err != nil {
		return nil, err
	}
	if IsAgentStatusTerminal(target.Status) {
		return []string{}, nil
	}
	// Leaves first: collect descendants, reverse, stop each, then the target.
	var order []string
	if cascade {
		desc, err := c.Reachability(targetID)
		if err != nil {
			return nil, err
		}
		for i := len(desc) - 1; i >= 0; i-- {
			order = append(order, desc[i])
		}
	}
	order = append(order, targetID)
	stopped := []string{}
	for _, id := range order {
		n, err := c.DB.GetAgentNode(id)
		if err != nil || IsAgentStatusTerminal(n.Status) {
			continue
		}
		if c.stopHook != nil {
			_ = c.stopHook(id, true)
		}
		if _, err := c.DB.UpdateStatus(id, AgentStatusStopped, ""); err == nil {
			stopped = append(stopped, id)
			c.signalInterrupt(id) // wake a wait so the stop is not held by a blocked turn
			if id != targetID {
				_ = c.TerminalNotice(n, "cascade stop")
			}
		}
	}
	if err := c.saveSnapshot(); err != nil {
		return nil, err
	}
	return stopped, nil
}

// saveSnapshot persists the crash-safety snapshot (FR-015). Failures are
// logged-not-fatal: the DB rows are the source of truth; the snapshot only
// accelerates resume.
func (c *Coordinator) saveSnapshot() error {
	nodes, err := c.DB.ListByTask(c.TaskID)
	if err != nil {
		return err
	}
	msgs := map[string][]db.AgentMessage{}
	for _, n := range nodes {
		pending, _ := c.DB.PendingFor(n.ID)
		for _, m := range pending {
			msgs[n.ID] = append(msgs[n.ID], *m)
		}
	}
	raw, err := json.Marshal(map[string]any{"nodes": nodes, "pending": msgs})
	if err != nil {
		return err
	}
	return c.DB.SaveSnapshot(c.TaskID, raw)
}
