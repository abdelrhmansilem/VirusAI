package db

import (
	"testing"
	"time"
)

// 024 T041b: the gate asks the narrowest live question - is this worker's claim
// on its intent still the live one - and puts the intent back in the pool only
// when nobody else has taken it.

// PG: a fresh claim is live; once the heartbeat lapses past the TTL it is not,
// even though the token still matches.
func TestClaimTokenLiveFollowsTheHeartbeat(t *testing.T) {
	d, store, _ := openClaimInstances(t)
	id := addClaimIntent(t, store)
	token := claimIntentToken(t, store, id, "worker-a")

	live, err := store.ClaimTokenLive(id, token)
	if err != nil || !live {
		t.Fatalf("fresh claim: live=%v err=%v, want live", live, err)
	}

	ageClaimHeartbeat(t, d, id, IntentClaimTTL+5*time.Second)
	live, err = store.ClaimTokenLive(id, token)
	if err != nil {
		t.Fatalf("aged claim: %v", err)
	}
	if live {
		t.Fatal("a claim whose heartbeat lapsed still reads live")
	}

	if _, err := store.ClaimTokenLive(id, ""); err == nil {
		t.Fatal("an empty token was accepted as a claim to check")
	}
	live, err = store.ClaimTokenLive(id, "not-the-token")
	if err != nil || live {
		t.Fatalf("a wrong token: live=%v err=%v, want not live and no error", live, err)
	}
}

// PG: a dead claim reopens the intent, so the work goes back to the pool.
func TestReopenDeadClaimRequeuesTheIntent(t *testing.T) {
	d, store, _ := openClaimInstances(t)
	id := addClaimIntent(t, store)
	token := claimIntentToken(t, store, id, "worker-a")
	ageClaimHeartbeat(t, d, id, IntentClaimTTL+5*time.Second)

	reopened, err := store.ReopenDeadClaim(id, token)
	if err != nil || !reopened {
		t.Fatalf("reopen = %v %v, want true", reopened, err)
	}
	row := readClaimRow(t, d, id)
	if row.state != "open" || row.token.Valid {
		t.Fatalf("intent after reopen: state=%q token=%v, want open with no token", row.state, row.token)
	}
	// A second reopen is a no-op: the intent is not running any more.
	reopened, err = store.ReopenDeadClaim(id, token)
	if err != nil || reopened {
		t.Fatalf("second reopen = %v %v, want false", reopened, err)
	}
}

// PG: a worker that was overtaken does not pull the intent out from under the
// worker that overtook it - the same rule as the task-level fence.
func TestReopenDeadClaimLeavesATakenOverIntentAlone(t *testing.T) {
	d, store, _ := openClaimInstances(t)
	id := addClaimIntent(t, store)
	oldToken := claimIntentToken(t, store, id, "worker-a")
	ageClaimHeartbeat(t, d, id, IntentClaimTTL+5*time.Second)

	// The takeover: the intent goes back to open and the new worker claims it.
	if n, err := store.ResetRunningIntents(); err != nil || n != 1 {
		t.Fatalf("reset = %d %v, want 1", n, err)
	}
	newToken := claimIntentToken(t, store, id, "worker-b")
	if newToken == oldToken {
		t.Fatal("the new claim reused the old token")
	}

	reopened, err := store.ReopenDeadClaim(id, oldToken)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened {
		t.Fatal("the overtaken worker reopened an intent another worker holds")
	}
	row := readClaimRow(t, d, id)
	if row.state != "running" || row.token.String != newToken {
		t.Fatalf("the new claim was disturbed: state=%q token=%q", row.state, row.token.String)
	}
	live, err := store.ClaimTokenLive(id, newToken)
	if err != nil || !live {
		t.Fatalf("the new claim is not live: %v %v", live, err)
	}
}
