package intercept

import "testing"

// Identity tools carry no network target. Their parameters are never fed to the
// scope gate: provider hosts are compiled in and the verification link is
// followed only by the browser/WebFetch. This test keeps that invariant honest.
func TestIdentityToolsNoScopeTargets(t *testing.T) {
	for _, name := range []string{
		"identity_create", "identity_wait", "identity_messages", "identity_detail",
		"identity_release", "identity_bind_finding", "identity_providers",
	} {
		if !noTargetTools[name] {
			t.Errorf("tool %s not in noTargetTools", name)
		}
		input := []byte(`{"label":"https://evil.example/x","purpose":"http://target.test:8080"}`)
		if got := ExtractTargets(name, input); len(got) != 0 {
			t.Errorf("tool %s produced %d scope targets: %+v", name, len(got), got)
		}
	}
}
