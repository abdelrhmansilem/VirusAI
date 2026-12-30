package server

// Phase 024 T030: the human decision on a finding's tier.
//
// This is the only route in the product that can set validation_tier to approved
// or rejected. Agents reach tiers through tools and through db.SetTier, which
// refuses those two values outright; the decision needs a request that carries an
// operator session, and the row it writes names the principal that made it rather
// than an actor string the caller supplied.
//
// The reason is required. A month from now the question is not "was this
// approved" but "who approved it, on what evidence, and why" — and a decision row
// with an empty reason answers none of that.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/golang-jwt/jwt/v5"
)

type tierDecisionRequest struct {
	Decision string   `json:"decision"` // approved | rejected
	Reason   string   `json:"reason"`
	Evidence []string `json:"evidence"`
}

// operatorPrincipal identifies the authenticated session behind a request: the
// token's subject, its session id when the token carries one, and the client the
// decision came from. It is what gets stored as the principal, so it must be
// derived from the token and never from the request body.
func (s *Server) operatorPrincipal(r *http.Request) string {
	tok := extractToken(r)
	if tok == "" {
		return ""
	}
	var claims jwt.RegisteredClaims
	parsed, err := jwt.ParseWithClaims(tok, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.getJWTKey(), nil
	})
	if err != nil || !parsed.Valid {
		return ""
	}
	session := claims.ID
	if session == "" && claims.IssuedAt != nil {
		session = fmt.Sprintf("iat-%d", claims.IssuedAt.Unix())
	}
	parts := []string{"subject=" + claims.Subject}
	if session != "" {
		parts = append(parts, "session="+session)
	}
	if host := r.RemoteAddr; host != "" {
		parts = append(parts, "from="+host)
	}
	return strings.Join(parts, ";")
}

// findingTierDecision serves POST /api/findings/{id}/tier.
func (s *Server) findingTierDecision(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	if s.m == nil || s.m.PG() == nil {
		writeErr(w, http.StatusServiceUnavailable, "the tier ladder needs a database")
		return
	}
	var req tierDecisionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	target := strings.TrimSpace(req.Decision)
	if target != db.TierApproved && target != db.TierRejected {
		writeErr(w, http.StatusBadRequest, `decision must be "approved" or "rejected"`)
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeErr(w, http.StatusBadRequest, "a decision needs a reason")
		return
	}
	principal := s.operatorPrincipal(r)
	if principal == "" {
		// Without a verified session there is nobody to attribute the decision to,
		// and an unattributable approval is worse than a refused one.
		writeErr(w, http.StatusUnauthorized, "the decision needs an authenticated operator session")
		return
	}
	evidence, err := json.Marshal(req.Evidence)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid evidence")
		return
	}
	allowed, reason, err := s.m.PG().DecideTier(r.Context(), id, "operator", "qa", principal, target, strings.TrimSpace(req.Reason), string(evidence))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !allowed {
		writeErr(w, http.StatusConflict, reason)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"finding_id": id,
		"tier":       target,
		"principal":  principal,
	})
}
