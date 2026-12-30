package db

// Phase 024 T033: replay_stable is a claim about a replay, and a replay means
// two things: the same request reproduced the signature, and a control baseline
// shows what the same request without the payload does.
//
// One without the other is not a replay. A reproduction with no control cannot
// tell a real difference from a target that answers the same way to everything;
// a control with no reproduction shows nothing happened. So the write path
// refuses replay_stable unless the review's evidence carries both, and says which
// one is missing.
//
// The tool layer refuses earlier with the same distinction; this is the check
// that holds for any caller that reaches the writer directly.

import (
	"encoding/json"
	"fmt"
)

// evidenceKindPresent reports whether an evidence JSON array carries a ref of
// this kind. A malformed array counts as absent: the caller's payload is not
// evidence, and guessing at it would be worse than refusing.
func evidenceKindPresent(evidenceJSON, kind string) bool {
	var refs []struct {
		Kind string `json:"kind"`
		Ref  string `json:"ref"`
	}
	if err := json.Unmarshal([]byte(evidenceJSON), &refs); err != nil {
		return false
	}
	for _, r := range refs {
		if r.Kind == kind && r.Ref != "" {
			return true
		}
	}
	return false
}

// replayAllowsStable reports whether the evidence supports a replay_stable
// claim, with a reason that names the missing half.
func replayAllowsStable(evidenceJSON string) (bool, string) {
	if !evidenceKindPresent(evidenceJSON, "replay") {
		return false, "replay_stable needs the exact replay: the review carries no replay evidence"
	}
	if !evidenceKindPresent(evidenceJSON, "control") {
		return false, fmt.Sprintf("replay_stable needs the control baseline: the review carries no control evidence, so a repeated signature cannot be told apart from a target that answers everything the same way")
	}
	return true, ""
}
