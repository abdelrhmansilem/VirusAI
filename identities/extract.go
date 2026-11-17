package identities

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ScoreDoc is the JSON stored in identity_messages.score_json. Candidate values
// are hashed: the seal on the otp column must not be defeated by the audit trail.
type OTPCandidate struct {
	ValueSHA8 string   `json:"value_sha8"`
	Score     int      `json:"score"`
	Reasons   []string `json:"reasons"`
}

type LinkCandidate struct {
	URL     string   `json:"url"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

type ScoreDoc struct {
	Candidates []OTPCandidate  `json:"candidates,omitempty"`
	Links      []LinkCandidate `json:"links,omitempty"`
}

type ExtractInput struct {
	Text    string // plain part of the message
	HTML    string // rendered text from the HTML part
	RawHTML string // raw HTML, for link discovery
	From    string // sender address, for host scoring
}

type ExtractionResult struct {
	OTP           string
	OTPConfidence string
	Link          string
	Score         ScoreDoc
	Rendered      string
}

var (
	splitDigitsRe  = regexp.MustCompile(`([0-9]{3})[- ]([0-9]{3})`)
	urlRe          = regexp.MustCompile(`https?://[^\s"'<>)\]},]+`)
	monthRe        = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec|january|february|march|april|june|july|august|september|october|november|december)\b`)
	dateShapeRe    = regexp.MustCompile(`\b[0-9]{1,2}/[0-9]{1,2}\b`)
	otpKeywordRe   = regexp.MustCompile(`(?i)(code|otp|passcode|verification|verify|one-time|pin|token|security code)`)
	negKeywordRe   = regexp.MustCompile(`(?i)(order|invoice|tracking|reference|ticket|#)`)
	optOutRe       = regexp.MustCompile(`(?i)(unsubscribe|preferences|opt-?out|manage|privacy|terms|help|account)`)
	positiveLinkRe = regexp.MustCompile(`(?i)(verify|confirm|activate|validate|reset|token|code|magic|auth|login|signup|register|callback)`)
)

var (
	otpKeywords  = []string{"code", "otp", "passcode", "verification", "verify", "one-time", "pin", "token", "security code"}
	negKeywords  = []string{"order", "invoice", "tracking", "reference", "ticket", "#"}
	queryKeys    = map[string]bool{"token": true, "code": true, "key": true, "t": true, "id": true, "hash": true, "sig": true, "nonce": true}
	trackerHosts = []string{".sendgrid.net", ".mailchimp.com", "mandrillapp.com", ".list-manage.com", ".sparkpostmail.com"}
)

type digitRun struct {
	value      string
	start, end int
}

func normalizeDigits(s string) string { return splitDigitsRe.ReplaceAllString(s, "$1$2") }

func digitRuns(s string) []digitRun {
	var out []digitRun
	for i := 0; i < len(s); {
		if s[i] < '0' || s[i] > '9' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if n := j - i; n >= 4 && n <= 8 {
			out = append(out, digitRun{value: s[i:j], start: i, end: j})
		}
		i = j
	}
	return out
}

func sha8(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:4])
}

func clampScore(n int) int {
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

func lowerWindow(s string, start, end, radius int) string {
	a := start - radius
	if a < 0 {
		a = 0
	}
	b := end + radius
	if b > len(s) {
		b = len(s)
	}
	return strings.ToLower(s[a:b])
}
func hasAny(lower string, words []string) bool {
	for _, w := range words {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

func lineSegment(s string, pos int) string {
	start := strings.LastIndexAny(s[:pos], "\n.!?;")
	if start < 0 {
		start = 0
	} else {
		start++
	}
	end := strings.IndexAny(s[pos:], "\n.!?;")
	if end < 0 {
		return s[start:]
	}
	return s[start : pos+end]
}

func urlSpans(s string) [][2]int {
	var out [][2]int
	for _, m := range urlRe.FindAllStringIndex(s, -1) {
		out = append(out, [2]int{m[0], m[1]})
	}
	return out
}

func nearestKeywordDist(re *regexp.Regexp, s string, pos int) int {
	best := 1 << 30
	for _, m := range re.FindAllStringIndex(s, -1) {
		d := 0
		if m[1] <= pos {
			d = pos - m[1]
		} else if m[0] >= pos {
			d = m[0] - pos
		}
		if d < best {
			best = d
		}
	}
	return best
}
func scoreOTP(s string, r digitRun, spans [][2]int) OTPCandidate {
	score := 0
	reasons := []string{}
	win := lowerWindow(s, r.start, r.end, 80)
	line := strings.ToLower(lineSegment(s, r.start))
	posDist := nearestKeywordDist(otpKeywordRe, s, r.start)
	negDist := nearestKeywordDist(negKeywordRe, s, r.start)
	keywordNear := posDist <= 80 && posDist <= negDist
	if keywordNear {
		score += 40
		reasons = append(reasons, "verification keyword within 80 chars")
	}
	if runs := digitRuns(line); len(runs) == 1 {
		score += 25
		reasons = append(reasons, "only digit run in line")
	}
	if strings.Contains(line, "your") && hasAny(line, otpKeywords) {
		score += 15
		reasons = append(reasons, "your + keyword")
	}
	if strings.Count(s, r.value) >= 2 {
		score += 10
		reasons = append(reasons, "repeated value")
	}
	if n, err := strconv.Atoi(r.value); err == nil && n >= 1900 && n <= 2035 &&
		(monthRe.MatchString(win) || dateShapeRe.MatchString(win)) {
		score -= 35
		reasons = append(reasons, "year-like near a date")
	}
	if negDist <= 40 && negDist < posDist {
		score -= 30
		reasons = append(reasons, "order/invoice context")
	}
	for _, sp := range spans {
		if r.start >= sp[0] && r.start < sp[1] {
			score -= 25
			reasons = append(reasons, "inside URL")
			break
		}
	}
	before := strings.ToLower(s[max(0, r.start-10):r.start])
	if strings.ContainsAny(before, "$£€") || strings.Contains(before, "usd") || strings.Contains(before, "eur") {
		score -= 40
		reasons = append(reasons, "currency before")
	}
	after := strings.ToLower(s[r.end:min(len(s), r.end+10)])
	if strings.ContainsAny(after, "%") || strings.Contains(after, "usd") || strings.Contains(after, "eur") || strings.Contains(after, "kg") {
		score -= 40
		reasons = append(reasons, "unit after")
	}
	ctx := lowerWindow(s, r.start, r.end, 12)
	if strings.ContainsAny(ctx, "+()") || len(r.value) == 10 || len(r.value) == 11 {
		score -= 20
		reasons = append(reasons, "phone-shaped context")
	}
	return OTPCandidate{ValueSHA8: sha8(r.value), Score: clampScore(score), Reasons: reasons}
}

func confidence(score int, present bool) string {
	if !present {
		return "none"
	}
	if score > 60 {
		return "high"
	}
	if score >= 30 {
		return "medium"
	}
	return "low"
}

func extractOTPs(texts []string) (string, string, []OTPCandidate) {
	byHash := map[string]OTPCandidate{}
	values := map[string]string{}
	for _, raw := range texts {
		s := normalizeDigits(raw)
		if s == "" {
			continue
		}
		spans := urlSpans(s)
		for _, r := range digitRuns(s) {
			cand := scoreOTP(s, r, spans)
			if prev, ok := byHash[cand.ValueSHA8]; !ok || cand.Score > prev.Score {
				byHash[cand.ValueSHA8] = cand
				values[cand.ValueSHA8] = r.value
			}
		}
	}
	out := make([]OTPCandidate, 0, len(byHash))
	for _, c := range byHash {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ValueSHA8 < out[j].ValueSHA8
	})
	if len(out) == 0 {
		return "", "none", out
	}
	return values[out[0].ValueSHA8], confidence(out[0].Score, true), out
}

var longTokenRe = regexp.MustCompile(`^[A-Za-z0-9+/=_-]+$`)

func registrable(host string) string {
	parts := strings.Split(strings.ToLower(strings.Trim(host, ".")), ".")
	if len(parts) <= 2 {
		return strings.Join(parts, ".")
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

func scoreLink(raw, from string) LinkCandidate {
	score := 0
	reasons := []string{}
	u, err := url.Parse(raw)
	if err != nil {
		return LinkCandidate{URL: raw, Score: 0, Reasons: []string{"unparseable"}}
	}
	pathQuery := strings.ToLower(u.Path + "?" + u.RawQuery)
	if positiveLinkRe.MatchString(pathQuery) {
		score += 50
		reasons = append(reasons, "verification path")
	}
	hasQueryKey := false
	for k := range u.Query() {
		if queryKeys[strings.ToLower(k)] {
			hasQueryKey = true
			break
		}
	}
	if hasQueryKey {
		score += 30
		reasons = append(reasons, "token-like query parameter")
	}
	sender := ""
	if at := strings.LastIndex(from, "@"); at >= 0 {
		sender = from[at+1:]
	}
	senderDom := registrable(sender)
	host := strings.ToLower(u.Hostname())
	if senderDom != "" && (host == senderDom || strings.HasSuffix(host, "."+senderDom)) {
		score += 25
		reasons = append(reasons, "sender domain")
	}
	hasLongToken := false
	for _, vals := range u.Query() {
		for _, v := range vals {
			if len(v) >= 16 && longTokenRe.MatchString(v) {
				hasLongToken = true
				break
			}
		}
	}
	if hasLongToken {
		score += 15
		reasons = append(reasons, "long opaque token")
	}
	if optOutRe.MatchString(strings.ToLower(u.Path)) {
		score -= 60
		reasons = append(reasons, "unsubscribe/manage path")
	}
	for _, tr := range trackerHosts {
		if host == strings.TrimPrefix(tr, ".") || strings.HasSuffix(host, tr) {
			score -= 40
			reasons = append(reasons, "ESP click tracker")
			break
		}
	}
	q := u.Query()
	if len(q) > 0 {
		onlyUtm := true
		for k := range q {
			if !strings.HasPrefix(strings.ToLower(k), "utm_") {
				onlyUtm = false
				break
			}
		}
		if onlyUtm {
			score -= 20
			reasons = append(reasons, "only utm parameters")
		}
	}
	return LinkCandidate{URL: raw, Score: clampScore(score), Reasons: reasons}
}

func rankLinks(sources []string, from string) (string, []LinkCandidate) {
	seen := map[string]bool{}
	var out []LinkCandidate
	for _, src := range sources {
		for _, m := range urlRe.FindAllString(src, -1) {
			link := strings.TrimRight(m, ".,;:")
			if link == "" || seen[link] {
				continue
			}
			seen[link] = true
			out = append(out, scoreLink(link, from))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].URL < out[j].URL
	})
	if len(out) > 3 {
		out = out[:3]
	}
	if len(out) == 0 {
		return "", out
	}
	return out[0].URL, out
}

// Extract runs both scoring passes over the plain and rendered parts. Values
// found in both parts are deduped with the highest single score kept.
func Extract(in ExtractInput) ExtractionResult {
	rendered := in.HTML
	if strings.TrimSpace(rendered) == "" {
		rendered = in.Text
	}
	otp, conf, candidates := extractOTPs([]string{in.Text, rendered})
	link, links := rankLinks([]string{rendered, in.RawHTML}, in.From)
	return ExtractionResult{
		OTP: otp, OTPConfidence: conf, Link: link, Rendered: rendered,
		Score: ScoreDoc{Candidates: candidates, Links: links},
	}
}
