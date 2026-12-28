package agent

import (
	"encoding/json"

	"github.com/abdelrhmansilem/virusai/db"
)

// graphSnapshot is the persisted crash-safety shape (018 FR-015): parent
// edges, statuses, wait kinds and pending mailboxes. In-flight turns are
// never restored — only parked (budget_paused) agents resume, which mirrors
// the spec's "restore parked agents only" contract.
type graphSnapshot struct {
	Nodes   []*db.AgentNode              `json:"nodes"`
	Pending map[string][]db.AgentMessage `json:"pending"`
}

// RestoreGraph re-applies a task's saved snapshot: parked agents return to
// waiting with their mailboxes intact; already-active rows are left alone.
// Returns how many parked agents it restored.
func RestoreGraph(d *db.DB, taskID int64) (int, error) {
	raw, err := d.LoadSnapshot(taskID)
	if err != nil || raw == nil {
		return 0, err
	}
	var snap graphSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return 0, err
	}
	restored := 0
	for _, n := range snap.Nodes {
		cur, err := d.GetAgentNode(n.ID)
		if err != nil {
			continue // node vanished since the snapshot — skip, never resurrect
		}
		if cur.Status != AgentStatusBudgetPaused {
			continue
		}
		if _, err := d.UpdateStatus(n.ID, AgentStatusWaiting, n.WaitKind); err == nil {
			restored++
		}
	}
	return restored, nil
}
