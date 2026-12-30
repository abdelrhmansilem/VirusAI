package agent

import (
	"context"
	"strings"
	"testing"
)

// The role-less hole in the tool layer (a run with no role header keeps its
// tools) would be a real risk if a graph-spawned node could carry no role: that
// node would be a hunter the manifest cannot classify. It cannot, and this is
// the invariant: every node the graph spawns carries its role key and the role
// snapshot it was spawned with, and a spawn with no role is refused outright.
func TestSpawnedNodesCarryRole(t *testing.T) {
	c, rootID := graphCoordinator(t)
	ctx := context.Background()

	for _, role := range []string{"recon", "webapp", "api", "mobile", "cloud", "critic", "validator", "reporter"} {
		child, err := graphSpawn(t, c, rootID, "job-"+role, role, []string{"s"})
		if err != nil {
			t.Fatalf("spawn %s: %v", role, err)
		}
		node, err := c.DB.GetAgentNode(child.ID)
		if err != nil {
			t.Fatalf("read back %s: %v", role, err)
		}
		if strings.TrimSpace(node.RoleKey) != role {
			t.Fatalf("spawned node for %s carries role %q", role, node.RoleKey)
		}
		if len(node.RoleSnapshot) == 0 {
			t.Fatalf("spawned node for %s carries no role snapshot", role)
		}
	}

	// No role at all is refused: there is no such thing as a role-less hunter in
	// the graph, so the tool layer's legacy path cannot be reached from a spawn.
	if _, err := c.Spawn(ctx, SpawnInput{ParentID: rootID, Name: "no-role", Task: "job"}); err == nil {
		t.Fatal("a spawn with no role was accepted")
	}
	// An unknown role is refused too, rather than falling back to a default.
	if _, err := c.Spawn(ctx, SpawnInput{ParentID: rootID, Name: "bogus", Task: "job", Role: "not-a-role"}); err == nil {
		t.Fatal("a spawn with an unknown role was accepted")
	}
}
