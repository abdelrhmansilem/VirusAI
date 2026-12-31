package intercept

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// Block codes of the gate decision. Like the codes of a target request they
// are carried in the model-facing text of the blocked call. None of them opens
// an approval request.
const (
	// TargetResolveFailed: a name did not resolve, so there is no address to
	// compare with a pin or to show to a human.
	TargetResolveFailed = "TARGET_RESOLVE_FAILED"
	// TargetRuleBlocked: an asset block rule matches a target.
	TargetRuleBlocked = "TARGET_RULE_BLOCKED"
	// TargetTooMany: the call names more unpinned targets than one call may request.
	TargetTooMany = "TARGET_TOO_MANY"
	// TargetOutOfScope: the task declares no scope at all, so nothing is in
	// scope and no approval could ever cover the target. No request is opened.
	TargetOutOfScope = "TARGET_OUT_OF_SCOPE"
	// TargetMutatingNotAllowed is a mutating verb on an engagement that did not
	// opt into mutating probes, or opted into other methods (024 T051).
	TargetMutatingNotAllowed = "TARGET_MUTATING_NOT_ALLOWED"
	// TargetMutatingStaged is a mutating verb on an engagement that opted in: the
	// request was recorded instead of sent (024 T051b).
	TargetMutatingStaged = "TARGET_MUTATING_STAGED"
	// TargetCachedOnly is any outbound target on an engagement in misconfig mode,
	// which reads cached evidence only (024 T052).
	TargetCachedOnly = "TARGET_CACHED_ONLY"
)

// maxUnpinnedTargets is how many distinct targets without a covering pin one
// call may request approval for. Each approval is one click on one host.
const maxUnpinnedTargets = 5

// literalResolver is the resolver recorded for an IP literal or a CIDR: the
// address is what was written, nothing was resolved.
const literalResolver = "literal"

// targetStore is what the gate reads and writes. The database implements it.
type targetStore interface {
	// BlockRules returns the asset block rules that apply to the scope: the
	// global ones and, for a task, its own. Allow rules play no role in the gate.
	BlockRules(scope db.TargetScopeRef) ([]db.AssetInterceptRule, error)
	// ActivePins returns the active pins that may cover (host, port) in scope,
	// the pin on the exact port first.
	ActivePins(scope db.TargetScopeRef, host string, port int) ([]*db.TargetPin, error)
	// ScopeAllowsHost reports whether the engagement's own scope admits this host,
	// the same fail-closed source the proxy scope gate reads. The gate asks it
	// before any lookup: a host the engagement does not admit must not cost a DNS
	// query, and the run must not learn whether that name resolves.
	ScopeAllowsHost(scope db.TargetScopeRef, host string) (bool, error)
	// ScopeEmpty reports that the scope declares nothing at all: a task with no
	// scope rows and no scope inherited from a source task. The proxy scope gate
	// admits no host for it, so no approval on it could ever be honoured.
	ScopeEmpty(scope db.TargetScopeRef) (bool, error)
	// StageProbe records a mutating request instead of sending it, and
	// TakeReleasedProbe consumes a released one so it is sent exactly once
	// (024 T051b).
	StageProbe(scope db.TargetScopeRef, p db.StagedProbe) (int64, error)
	TakeReleasedProbe(scope db.TargetScopeRef, method, url string) (bool, error)
	// HuntingPolicy returns the engagement's hunting mode and how much evidence it
	// already captured (024 T052).
	HuntingPolicy(scope db.TargetScopeRef) (mode string, cached int, err error)
	// MutatingPolicy returns whether the engagement opted into mutating probes and
	// which methods the opt-in covers (024 T051). Both are needed: the flag alone
	// allows nothing.
	MutatingPolicy(scope db.TargetScopeRef) (allow bool, methods []string, err error)
	// ExactEndpoints returns the engagement's exact-endpoint rules as written.
	// No rules means it did not opt in, and the profile layer is not asked.
	ExactEndpoints(scope db.TargetScopeRef) ([]string, error)
	// Exemptions returns the stored exemption list and its digest.
	Exemptions() ([]db.TargetExemption, string, error)
	// LogDecision records an outcome no human took.
	LogDecision(db.TargetDecision) error
}

type dbTargetStore struct{ d *db.DB }

func (s dbTargetStore) BlockRules(scope db.TargetScopeRef) ([]db.AssetInterceptRule, error) {
	rules, err := s.d.ListAssetInterceptRules()
	if err != nil || scope.TaskID == 0 {
		return rules, err
	}
	block, _, err := s.d.Assets().TaskInterceptRulesSplit(scope.TaskID)
	if err != nil {
		return nil, err
	}
	return append(rules, block...), nil
}

// StageProbe records a mutating request for the engagement it belongs to.
func (s dbTargetStore) StageProbe(scope db.TargetScopeRef, p db.StagedProbe) (int64, error) {
	p.TaskID = scope.TaskID
	return s.d.StageProbe(context.Background(), p)
}

// TakeReleasedProbe spends a released request of this engagement, if one matches.
func (s dbTargetStore) TakeReleasedProbe(scope db.TargetScopeRef, method, url string) (bool, error) {
	return s.d.TakeReleasedProbe(context.Background(), scope.TaskID, method, url)
}

// HuntingPolicy reads the engagement's mode and its cached evidence count.
func (s dbTargetStore) HuntingPolicy(scope db.TargetScopeRef) (string, int, error) {
	if scope.TaskID == 0 {
		return db.HuntingLive, 0, nil
	}
	mode, err := s.d.HuntingMode(context.Background(), scope.TaskID)
	if err != nil {
		return "", 0, err
	}
	if mode != db.HuntingMisconfigCached {
		return mode, 0, nil
	}
	cached, err := s.d.CachedEvidenceCount(context.Background(), scope.TaskID)
	if err != nil {
		return "", 0, err
	}
	return mode, cached, nil
}

// MutatingPolicy reads the engagement's opt-in. A conversation has no mutating
// policy yet: it is per engagement (FR-011), and an engagement is a task.
func (s dbTargetStore) MutatingPolicy(scope db.TargetScopeRef) (bool, []string, error) {
	if scope.TaskID == 0 {
		return false, nil, nil
	}
	return s.d.MutatingProbes(context.Background(), scope.TaskID)
}

// ExactEndpoints reads the engagement's exact-endpoint rules. A conversation has
// no profile yet: the layer is per engagement (FR-010).
func (s dbTargetStore) ExactEndpoints(scope db.TargetScopeRef) ([]string, error) {
	if scope.TaskID == 0 {
		return nil, nil
	}
	return s.d.ExactEndpoints(context.Background(), scope.TaskID)
}

// ScopeAllowsHost answers the engagement's own scope for one host. A conversation
// scope (no task) has no task scope to consult, so it is not this gate's to
// refuse; a task scope with nothing declared admits nothing.
func (s dbTargetStore) ScopeAllowsHost(scope db.TargetScopeRef, host string) (bool, error) {
	if scope.TaskID <= 0 || s.d == nil || s.d.Assets() == nil {
		return true, nil
	}
	return s.d.Assets().ScopeAllowsHost(scope.TaskID, host)
}

func (s dbTargetStore) ActivePins(scope db.TargetScopeRef, host string, port int) ([]*db.TargetPin, error) {
	// The pin an approval writes is the target gate's own authorization, but a
	// human click must not widen the task scope: the host has to be admitted by
	// the same fail-closed source the proxy scope gate reads
	// (db.AssetStore.ScopeAllowsHost), or the AI gate would let through a target
	// the proxy refuses to carry. The check is unconditional, so an empty scope
	// (zero rows, and no scope inherited from a source task) admits nothing and
	// no pin crosses it: nothing is in scope, so nothing may be reached. A read
	// error denies too, like the proxy gate.
	if scope.TaskID > 0 && s.d != nil && s.d.Assets() != nil {
		allowed, err := s.d.Assets().ScopeAllowsHost(scope.TaskID, host)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, nil
		}
	}
	return s.d.ActiveTargetPins(scope, host, port)
}

func (s dbTargetStore) ScopeEmpty(scope db.TargetScopeRef) (bool, error) {
	// A conversation scope declares no task scope at all: nothing to be empty.
	if scope.TaskID <= 0 || s.d == nil || s.d.Assets() == nil {
		return false, nil
	}
	return s.d.Assets().TaskHasNoScope(scope.TaskID)
}

func (s dbTargetStore) Exemptions() ([]db.TargetExemption, string, error) {
	list, raw, err := s.d.TargetExemptions()
	if raw == "" {
		raw = "[]"
	}
	return list, digestInput([]byte(raw)), err
}

func (s dbTargetStore) LogDecision(r db.TargetDecision) error {
	_, err := s.d.LogTargetDecision(r)
	return err
}

// CheckTargets decides, for one tool call of a gated scope, whether every
// network target the call declares may be reached: extraction, asset block
// rules, exemptions, resolution and the pin lookup. It creates no approval
// request and never waits.
//
// A block is reported in the result (Code, Reason and the target that caused
// it) and logged as a decided row. Otherwise the returned requests are the
// targets no pin covers, each with the addresses a human has to read; the
// caller passes them to RequestTargets and checks again after the decisions.
// No request and no code means the call may run.
//
// With the gate off the call returns at once: nothing is extracted, resolved,
// read or written.
func (i *Interceptor) CheckTargets(ctx context.Context, scope TargetScope, toolName string, input []byte) ([]TargetRequest, TargetResult) {
	if scope.Enabled == nil || !scope.Enabled() {
		return nil, TargetResult{}
	}
	declared := extractDeclared(toolName, input)
	if len(declared.targets) == 0 {
		return nil, TargetResult{}
	}
	c := &targetCheck{i: i, ctx: ctx, scope: scope, tool: toolName, input: input, urls: declared.urls}
	return c.run(declared.targets)
}

// targetCheck is one run of the gate decision.
type targetCheck struct {
	i     *Interceptor
	ctx   context.Context
	scope TargetScope
	ref   db.TargetScopeRef
	tool  string
	input []byte
	urls  []string // the URLs the call declares, as written, for the URL block rules
	// redirectFrom is the origin (host:port) of a redirect hop; empty for a call.
	redirectFrom string
	// fresh makes every lookup skip the cache: the decision of a connection
	// (dialTarget) compares the answer it is about to dial.
	fresh bool
	// checked is what the run decided about each target, read by dialTarget.
	checked []*checkedTarget
	// scopeEmpty caches the empty-scope answer of one run: nil until read.
	scopeEmptyAnswer *bool
}

// What let a target pass, recorded in checkedTarget.cover.
const (
	coverDerived  = "derived"   // an exemption derived from the configuration
	coverStored   = "stored"    // a stored exemption that holds
	coverPin      = "pin"       // a pin that holds every resolved address
	coverNameOnly = "name_only" // a pin that is name-only for this call
)

// checkedTarget is one target of the call and what the gate learned about it.
type checkedTarget struct {
	Target
	ips        []string // resolved addresses; the literal itself for an IP or a CIDR
	resolver   string
	resolvedAt time.Time
	err        error // the name did not resolve
	exemptVoid bool
	cover      string // what let the target pass; empty when nothing did
}

func (t Target) String() string {
	return targetName(TargetRequest{Host: t.Host, Port: t.Port})
}

func (t *checkedTarget) audit(outcome string) db.InterceptTarget {
	return db.InterceptTarget{Host: t.Host, Port: t.Port, Kind: t.Kind, ResolvedIPs: t.ips,
		Resolver: t.resolver, ResolvedAt: t.resolvedAt, Outcome: outcome, ExemptVoid: t.exemptVoid}
}

func (c *targetCheck) run(targets []Target) ([]TargetRequest, TargetResult) {
	i := c.i
	var err error
	if c.ref, err = c.scope.ref(); err != nil {
		return nil, TargetResult{Code: TargetGateUnavailable, Host: targets[0].Host, Port: targets[0].Port, Reason: err.Error()}
	}
	first := &checkedTarget{Target: targets[0]}
	// 024 T052 / FR-012: a misconfig-mode engagement reads cached evidence only, so
	// any declared target is refused here - before the block rules, the pins, DNS
	// and TLS. The refusal carries the cached-evidence count, because "no cached
	// evidence" is a different answer from "we looked and found nothing".
	if mode, cached, perr := i.targets.HuntingPolicy(c.ref); perr != nil {
		return c.block(TargetGateUnavailable, "gate_unavailable", first, "the hunting mode could not be read: "+perr.Error())
	} else if mode == db.HuntingMisconfigCached {
		reason := fmt.Sprintf("%s is in misconfig mode, which reads cached evidence only and makes no outbound request. This engagement has %d cached evidence item(s); analyse those instead of probing.", c.scope.scopeName(), cached)
		if cached == 0 {
			reason = fmt.Sprintf("%s is in misconfig mode, which reads cached evidence only and makes no outbound request. It has no cached evidence, so there is nothing to analyse: no cached evidence.", c.scope.scopeName())
		}
		return c.block(TargetCachedOnly, "cached_only", first, reason)
	}
	ex, err := i.loadExemptions()
	if err != nil {
		return c.block(TargetGateUnavailable, "gate_unavailable", first, "the exemption list could not be read: "+err.Error())
	}

	// Then the engagement's own scope, per target, before anything that costs a
	// lookup. A host the scope does not admit is refused here, so no DNS query for
	// it ever leaves the process and the run cannot learn whether the name resolves.
	//
	// Two things authorize a lookup without the scope admitting the host, and both
	// are keyed on the host alone, so asking them costs nothing: an exemption (the
	// operator listed this host for exactly this) and an approved pin for this
	// host:port (a human approved reaching it). Everything else waits for the scope.
	for _, t := range targets {
		key := db.TargetKey(t.Host, t.Port)
		if ex.derived[key] || ex.stored[key] {
			continue
		}
		allowed, aerr := i.targets.ScopeAllowsHost(c.ref, t.Host)
		if aerr != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", first, "the task scope could not be read: "+aerr.Error())
		}
		if allowed {
			continue
		}
		// Not admitted by the scope: an approved pin for this host:port is still an
		// authorization to reach it, and it is keyed on the host, so asking costs no
		// lookup. A global scope has no pins to ask about.
		if c.ref.TaskID > 0 {
			pins, perr := i.targets.ActivePins(c.ref, t.Host, t.Port)
			if perr != nil {
				return c.block(TargetGateUnavailable, "gate_unavailable", first, "the pins could not be read: "+perr.Error())
			}
			if len(pins) > 0 {
				continue
			}
		}
		// A scope that declares nothing is worth saying in its own words: the fix is
		// to declare a scope, not to approve this host.
		empty, eerr := c.scopeEmpty()
		if eerr != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", first, "the task scope could not be read: "+eerr.Error())
		}
		if empty {
			return c.block(TargetOutOfScope, "out_of_scope", &checkedTarget{Target: t}, fmt.Sprintf(
				"%s: %s declares no scope, so nothing is in scope and no approval can cover this target. Declare it in the task scope first (add_task_scope), then approve it.",
				t, c.scope.scopeName()))
		}
		return c.block(TargetOutOfScope, "out_of_scope", &checkedTarget{Target: t}, fmt.Sprintf(
			"%s is not in the task scope: %s does not admit this host, so no request to it is made and its name is not resolved.",
			t, c.scope.scopeName()))
	}

	// The order of the layers is the cheapest refusal first: the engagement's own
	// scope (empty, then per host), its exact-endpoint profile, the mutating opt-in
	// (which may stage), the block rules, resolution, then the pins. A mutating
	// request to an endpoint off the profile is refused here, as a scope refusal,
	// instead of being staged: a staged probe that can never be released teaches an
	// operator to ignore the staged list.
	if rules, err := i.targets.ExactEndpoints(c.ref); err != nil {
		return c.block(TargetGateUnavailable, "gate_unavailable", first, "the exact-endpoint scope could not be read: "+err.Error())
	} else if len(rules) > 0 {
		profile, perr := ParseExactScope(rules)
		if perr != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", first, "the exact-endpoint scope did not load: "+perr.Error())
		}
		for _, u := range c.urls {
			ok, why := profile.Allows(u)
			if ok {
				continue
			}
			ct := first
			if t, ok := NormalizeTarget(u); ok {
				ct = &checkedTarget{Target: t}
			}
			return c.block(TargetOutOfScope, "out_of_scope", ct, fmt.Sprintf(
				"%s is not one of this engagement's exact endpoints: %s. The engagement is scoped to specific endpoints, so a request to another path, query or port on the same host is out of scope.", u, why))
		}
	}
	// 024 T051 / FR-011: a mutating verb is refused here, before any lookup, DNS or
	// TLS work - the request never gets far enough to reach a target. Both halves of
	// the opt-in must be present: the flag and the method.
	if method := declaredMethod(c.tool, c.input); IsMutatingMethod(method) {
		allow, methods, perr := i.targets.MutatingPolicy(c.ref)
		if perr != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", first, "the mutating-probe policy could not be read: "+perr.Error())
		}
		covered := false
		for _, m := range methods {
			if strings.EqualFold(strings.TrimSpace(m), method) {
				covered = true
			}
		}
		if !allow || !covered {
			reason := fmt.Sprintf("%s is a mutating method and %s did not opt into it: set allow_mutating_probes and name %s in mutating_probe_methods before sending it", method, c.scope.scopeName(), method)
			if allow && !covered {
				reason = fmt.Sprintf("%s is a mutating method and %s allowed only %s; add %s to mutating_probe_methods before sending it", method, c.scope.scopeName(), strings.Join(methods, ", "), method)
				if len(methods) == 0 {
					reason = fmt.Sprintf("%s is a mutating method and %s opted in without naming any method; add %s to mutating_probe_methods before sending it", method, c.scope.scopeName(), method)
				}
			}
			return c.block(TargetMutatingNotAllowed, "mutating_not_allowed", first, reason)
		}
		// 024 T051b / FR-011: an opted-in mutating request is staged, not sent. A
		// released request that matches this one exactly is spent here, so it runs
		// once; anything else is recorded and the run moves on. The run never waits
		// for a person - that is what staging buys over an approval.
		url := ""
		if len(c.urls) > 0 {
			url = c.urls[0]
		}
		spent, serr := i.targets.TakeReleasedProbe(c.ref, method, url)
		if serr != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", first, "the staged-probe list could not be read: "+serr.Error())
		}
		if !spent {
			id, perr := i.targets.StageProbe(c.ref, db.StagedProbe{
				Method:  method,
				URL:     url,
				Host:    first.Host,
				Port:    first.Port,
				Tool:    c.tool,
				Request: append([]byte(nil), c.input...),
				Reason:  fmt.Sprintf("%s %s on an engagement that opted into mutating probes; staged for an operator to release", method, url),
			})
			if perr != nil {
				return c.block(TargetGateUnavailable, "gate_unavailable", first, "the request could not be staged: "+perr.Error())
			}
			return c.block(TargetMutatingStaged, "mutating_staged", first, fmt.Sprintf(
				"%s %s was recorded as staged probe #%d and was not sent. The engagement opted into mutating probes, and a mutating request is staged: an operator releases it (virusai staged-probes -task %d -release %d), and nothing releases it automatically.",
				method, url, id, c.ref.TaskID, id))
		}
	}
	rules, err := i.targets.BlockRules(c.ref)
	if err != nil {
		return c.block(TargetGateUnavailable, "gate_unavailable", first, "the asset rules could not be read: "+err.Error())
	}
	// Block rules come first, and an exempt or pinned host that matches one is
	// blocked. They are matched on what the call declares before anything is
	// resolved: a hit there costs no lookup, for any target of the call.
	//
	// URL rules (exact_url, fuzzy_url) are matched once per decision, on the
	// URLs as the call writes them. That is a known limit: exact_url compares
	// the string as written, so another case, encoding (%2F), a trailing slash,
	// an added query or /./ does not match, and fuzzy_url is evaded by encoding
	// the substring; a command can also build its URL at run time. To keep an
	// agent away from a host, a domain, IP or CIDR rule is the one to write.
	if rule, u, hit := db.MatchAssetInterceptRules(rules, nil, nil, c.urls); hit {
		ct := &checkedTarget{Target: targets[0]}
		if t, ok := NormalizeTarget(u); ok {
			ct.Target = t
		}
		return c.block(TargetRuleBlocked, "rule_blocked", ct, fmt.Sprintf("%s is blocked by an asset rule. %s", u, rule.Reason()))
	}
	// 024 T050b: the exact-endpoint profile is an additional layer inside this
	// gate, asked once the host question has been answered for the URLs the call
	// declares. A profile that does not load blocks the call: a scope that quietly
	// drops the rule it could not read is wider than the one the owner wrote.
	// Then the declared form of every target: the name as written, the IP
	// literal, the range.
	checked := make([]*checkedTarget, len(targets))
	c.checked = checked
	for n, t := range targets {
		ct := &checkedTarget{Target: t}
		checked[n] = ct
		if t.Kind != TargetDomain {
			ct.ips, ct.resolver, ct.resolvedAt = []string{t.Host}, literalResolver, time.Now().UTC()
		}
		if rule, hit := blockRule(rules, ct); hit {
			return c.block(TargetRuleBlocked, "rule_blocked", ct, fmt.Sprintf("%s is blocked by an asset rule. %s", t, rule.Reason()))
		}
	}
	// Only then are the names resolved, and the rules matched on the addresses.
	// A name the configuration exempts is never resolved.
	for _, ct := range checked {
		if ct.Kind != TargetDomain || ex.derived[db.TargetKey(ct.Host, ct.Port)] {
			continue
		}
		c.resolve(ct, c.fresh)
		if rule, hit := blockRule(rules, ct); hit {
			return c.block(TargetRuleBlocked, "rule_blocked", ct, fmt.Sprintf("%s is blocked by an asset rule. %s", ct.Target, rule.Reason()))
		}
	}

	i.mu.RLock()
	proxied := i.upstreamProxy
	i.mu.RUnlock()
	// Behind the upstream proxy the proxy chooses the address it connects to, so
	// every pin is name-only for this call, whatever the pin row says: the proxy
	// can be turned on after a pin was approved.
	nameOnly := proxied != nil && proxied()

	var unpinned []TargetRequest
	var uses []func()
	for _, ct := range checked {
		key := db.TargetKey(ct.Host, ct.Port)
		if ex.derived[key] {
			ct.cover = coverDerived
			uses = append(uses, func() { c.exemptUsed(ct, ex.digest) })
			continue
		}
		if ex.stored[key] {
			if exemptionHolds(ct) {
				ct.cover = coverStored
				uses = append(uses, func() { c.exemptUsed(ct, ex.digest) })
				continue
			}
			// A void exemption is not a block: the target goes on like any other.
			ct.exemptVoid = true
		}
		if ct.err != nil {
			return c.block(TargetResolveFailed, "resolve_failed", ct, c.resolveFailure(ct))
		}
		pins, err := i.targets.ActivePins(c.ref, ct.Host, ct.Port)
		if err != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", ct, "the pins could not be read: "+err.Error())
		}
		pin := coveringPin(pins, ct.ips, nameOnly)
		if pin == nil && ct.Kind == TargetDomain && !c.fresh {
			// A request is about to be raised: the addresses a human reads and
			// pins are resolved now, never taken from the cache. A fresh run
			// already has them.
			if c.resolve(ct, true); ct.err != nil {
				return c.block(TargetResolveFailed, "resolve_failed", ct, c.resolveFailure(ct))
			}
			if rule, hit := blockRule(rules, ct); hit {
				return c.block(TargetRuleBlocked, "rule_blocked", ct, fmt.Sprintf("%s is blocked by an asset rule. %s", ct.Target, rule.Reason()))
			}
			pin = coveringPin(pins, ct.ips, nameOnly)
		}
		if pin != nil {
			ct.cover = coverPin
			if nameOnly || pin.NameOnlyEffective {
				ct.cover = coverNameOnly
			}
			uses = append(uses, func() { c.pinUsed(ct, pin, nameOnly) })
			continue
		}
		// No pin covers the target and a request is about to be raised. On a task
		// that declares no scope at all nothing is in scope, so no approval could
		// ever cover the target (ActivePins admits nothing there, and the proxy
		// gate carries nothing there): refuse in plain words instead of opening a
		// request that can never be honoured. An exemption is asked before this,
		// and an exempt target is not refused here.
		empty, err := c.scopeEmpty()
		if err != nil {
			return c.block(TargetGateUnavailable, "gate_unavailable", ct, "the task scope could not be read: "+err.Error())
		}
		if empty {
			return c.block(TargetOutOfScope, "out_of_scope", ct, fmt.Sprintf(
				"%s: %s declares no scope, so nothing is in scope and no approval can cover this target. Declare it in the task scope first (add_task_scope), then approve it.",
				ct.Target, c.scope.scopeName()))
		}
		req := TargetRequest{Host: ct.Host, Port: ct.Port, Kind: ct.Kind, ResolvedIPs: ct.ips,
			Resolver: ct.resolver, ResolvedAt: ct.resolvedAt, Reason: "no_pin", ExemptVoid: ct.exemptVoid}
		if len(pins) > 0 {
			// The request is raised on the key of the pin that exists (the one on
			// the exact port when both exist), so that an approval extends that pin.
			req.Port, req.Reason, req.Pin = pins[0].Port, "new_ip", pins[0]
		}
		if !hasRequest(unpinned, req) {
			unpinned = append(unpinned, req)
		}
	}
	if len(unpinned) > maxUnpinnedTargets {
		names := make([]string, len(unpinned))
		audit := make([]db.InterceptTarget, len(unpinned))
		for n, r := range unpinned {
			names[n] = targetName(r)
			audit[n] = db.InterceptTarget{Host: r.Host, Port: r.Port, Kind: r.Kind, ResolvedIPs: r.ResolvedIPs,
				Resolver: r.Resolver, ResolvedAt: r.ResolvedAt, Reason: r.Reason, Outcome: "too_many"}
		}
		reason := fmt.Sprintf("this call names %d targets that are not approved (%s); at most %d are requested per call",
			len(unpinned), strings.Join(names, ", "), maxUnpinnedTargets)
		c.log("denied", TargetTooMany+": "+reason, "", audit...)
		return nil, TargetResult{Code: TargetTooMany, Host: unpinned[0].Host, Port: unpinned[0].Port, Reason: reason}
	}
	if len(unpinned) == 0 {
		// The call passes: record what let it pass, once per process.
		for _, use := range uses {
			use()
		}
	}
	return unpinned, TargetResult{}
}

// scopeEmpty reports whether the scope declares nothing, once per run.
func (c *targetCheck) scopeEmpty() (bool, error) {
	if c.scopeEmptyAnswer != nil {
		return *c.scopeEmptyAnswer, nil
	}
	empty, err := c.i.targets.ScopeEmpty(c.ref)
	if err != nil {
		return false, err
	}
	c.scopeEmptyAnswer = &empty
	return empty, nil
}

// resolve fills the addresses of a name. fresh skips the cache.
func (c *targetCheck) resolve(ct *checkedTarget, fresh bool) {
	ct.resolver = c.i.resolve.name()
	res, err := c.i.resolve.lookup(c.ctx, ct.Host, fresh)
	ct.ips, ct.resolvedAt, ct.err = res.ips, res.at, err
}

func (c *targetCheck) resolveFailure(ct *checkedTarget) string {
	reason := fmt.Sprintf("the platform could not resolve %s (%v)", ct.Host, ct.err)
	if pins, err := c.i.targets.ActivePins(c.ref, ct.Host, ct.Port); err == nil && len(pins) > 0 {
		reason += fmt.Sprintf(", so it cannot compare the address with the approved pin (v%d: %s)",
			pins[0].Version, strings.Join(pins[0].PinnedIPs, ", "))
	}
	return reason
}

// block logs a blocked call as a decided row and returns the block.
func (c *targetCheck) block(code, outcome string, ct *checkedTarget, reason string) ([]TargetRequest, TargetResult) {
	c.log("denied", code+": "+reason, "", ct.audit(outcome))
	return nil, TargetResult{Code: code, Host: ct.Host, Port: ct.Port, Reason: reason}
}

// log writes one decided row of the gate. Best effort: a failed write never
// changes the outcome of the call.
func (c *targetCheck) log(status, reason, configDigest string, targets ...db.InterceptTarget) {
	action := "deny"
	if status == "allowed" {
		action = "allow"
	}
	audit := auditFor(c.ctx, Decision{Action: action, Message: reason, ConfigDigest: configDigest}, c.input, status)
	if status == "allowed" {
		// The row records that a pin or an exemption was used, not this one call.
		audit.ExecutionStatus = "unknown"
	}
	for n := range targets {
		targets[n].RedirectFrom = c.redirectFrom
	}
	audit.Targets = targets
	_, agentName := taskInfoFromCtx(c.ctx)
	_ = c.i.targets.LogDecision(db.TargetDecision{Scope: c.ref, AgentName: agentName, ToolName: c.tool,
		ToolInput: c.input, Status: status, Reason: reason, Audit: audit})
}

// exemptUsed logs the first call of this process that passes through an
// exemption, per scope, host, port and list digest.
func (c *targetCheck) exemptUsed(ct *checkedTarget, digest string) {
	key := "exempt|" + c.scope.scopeName() + "|" + db.TargetKey(ct.Host, ct.Port) + "|" + digest
	if _, seen := c.i.firstUse.LoadOrStore(key, true); seen {
		return
	}
	c.log("allowed", fmt.Sprintf("Target %s is exempt from target approval for %s.", ct.Target, c.scope.scopeName()),
		digest, ct.audit("exempt"))
}

// pinUsed logs the first call of this process that a pin version covers.
// nameOnly is whether the upstream proxy made every pin name-only for the call:
// the row records the effective state, not only the pin's mark.
func (c *targetCheck) pinUsed(ct *checkedTarget, pin *db.TargetPin, nameOnly bool) {
	if _, seen := c.i.firstUse.LoadOrStore(fmt.Sprintf("pin|%d", pin.ID), true); seen {
		return
	}
	t := ct.audit("pin_match")
	t.PinID, t.PinVersion, t.PinnedIPs, t.NameOnlyEffective = pin.ID, pin.Version, pin.PinnedIPs, pin.NameOnlyEffective || nameOnly
	c.log("allowed", fmt.Sprintf("Target %s is covered by pin v%d of %s.", ct.Target, pin.Version, c.scope.scopeName()), "", t)
}

// blockRule matches the asset block rules against a target: its name, and its
// addresses. A range is matched as written and by its network address. URL
// rules are not matched here: run matches them once, on the declared URLs.
func blockRule(rules []db.AssetInterceptRule, ct *checkedTarget) (db.AssetInterceptRule, bool) {
	var domains []string
	ips := ct.ips
	switch ct.Kind {
	case TargetDomain:
		domains = []string{ct.Host}
	case TargetCIDR:
		if p, err := netip.ParsePrefix(ct.Host); err == nil {
			ips = []string{ct.Host, p.Addr().String()}
		}
	}
	rule, _, hit := db.MatchAssetInterceptRules(rules, domains, ips, nil)
	return rule, hit
}

// exemptionHolds reports whether the stored exemption on a target applies. On a
// name it is void when the name does not resolve or one of its addresses is
// private, loopback or otherwise local. An IP literal is not resolved; it holds
// unless it is an address that can never be exempt.
func exemptionHolds(ct *checkedTarget) bool {
	if ct.Kind == TargetIP {
		return ValidateExemptionHost(ct.Host) == nil
	}
	if ct.Kind != TargetDomain || ct.err != nil || len(ct.ips) == 0 {
		return false
	}
	for _, ip := range ct.ips {
		if voidsExemption(ip) {
			return false
		}
	}
	return true
}

// coveringPin returns the pin that covers the resolved addresses: the first
// candidate that is name-only, or that holds every address. The address sets
// of two pins are never merged.
func coveringPin(pins []*db.TargetPin, resolved []string, nameOnly bool) *db.TargetPin {
	for _, p := range pins {
		if nameOnly || p.NameOnlyEffective || subset(resolved, p.PinnedIPs) {
			return p
		}
	}
	return nil
}

func hasRequest(list []TargetRequest, r TargetRequest) bool {
	for _, x := range list {
		if x.Host == r.Host && x.Port == r.Port {
			return true
		}
	}
	return false
}
