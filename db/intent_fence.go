package db

// Phase 024 T041b: the gate a worker's tool call passes before it runs.
//
// The intent claim lease already exists (unclaim_token + last_heartbeat_at, TTL
// IntentClaimTTL, heartbeat every IntentClaimHeartbeatInterval) and the intent
// state writes are already fenced on the token. What was missing is the tool
// call: a worker whose claim was taken over could still reach a target, and only
// find out at its next state write. FR-008 says a dead fence invalidates
// in-flight work, and "the write is refused afterwards" is not the same as "the
// work does not happen".
//
// These two functions are what the engine's pre-tool gate asks:
//
//   - ClaimTokenLive: is this worker's claim still the live one?
//   - ReopenDeadClaim: put the intent back in the pool, but only when nobody
//     else has taken it. The rule is the same as the task-level one: a worker
//     that was overtaken is fenced out, and the work belongs to whoever
//     overtook it.

import (
	"fmt"
	"strings"
)

// ClaimTokenLive reports whether token is still the live claim on the intent: the
// intent is running under it and its heartbeat is inside IntentClaimTTL. An
// expired heartbeat reads dead even when the token still matches, because a
// worker that stopped heartbeating has lost its claim whether or not anybody has
// taken it yet.
func (s *ExplorationStore) ClaimTokenLive(intentID int64, token string) (bool, error) {
	token = strings.TrimSpace(token)
	if intentID <= 0 || token == "" {
		return false, fmt.Errorf("claim check: intent %d has no claim token to check", intentID)
	}
	var live bool
	err := s.db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM exploration_nodes
		 WHERE id=$1 AND exploration_id=$2 AND kind='intent'
		   AND state='running' AND unclaim_token=$3
		   AND last_heartbeat_at IS NOT NULL
		   AND last_heartbeat_at >= now() - $4 * INTERVAL '1 second')`,
		intentID, s.expID, token, IntentClaimTTL.Seconds()).Scan(&live)
	if err != nil {
		return false, fmt.Errorf("claim check intent %d: %w", intentID, err)
	}
	return live, nil
}

// ReopenDeadClaim puts the intent back in the pool after its claim died, and
// reports whether it did.
//
// It refuses in the one case that matters: the intent is running under a
// different token. That worker owns the work now, and reopening the intent
// underneath it would hand the same work to two workers. A token that matches but
// whose heartbeat is still fresh is not dead either, so it is left running.
func (s *ExplorationStore) ReopenDeadClaim(intentID int64, token string) (bool, error) {
	token = strings.TrimSpace(token)
	if intentID <= 0 {
		return false, fmt.Errorf("reopen: intent id must be positive")
	}
	if token == "" {
		return false, fmt.Errorf("reopen: a claim token is required, or there is nothing to prove died")
	}
	res, err := s.db.Exec(`UPDATE exploration_nodes
SET state='open', completed_at=NULL, blocked_reason=NULL, unclaim_token=NULL
WHERE id=$1 AND exploration_id=$2 AND kind='intent' AND state='running'
  AND (unclaim_token IS NULL OR unclaim_token=$3)
  AND (last_heartbeat_at IS NULL OR last_heartbeat_at < now() - $4 * INTERVAL '1 second')`,
		intentID, s.expID, token, IntentClaimTTL.Seconds())
	if err != nil {
		return false, fmt.Errorf("reopen intent %d: %w", intentID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("reopen intent %d: %w", intentID, err)
	}
	return n > 0, nil
}
