package identities

import (
	"strings"
	"testing"
)

func TestExtraction(t *testing.T) {
	t.Run("OrderNumberVsCode", func(t *testing.T) {
		r := Extract(ExtractInput{Text: "order 12345678 shipped. Code: 4821"})
		if r.OTP != "4821" || r.OTPConfidence != "high" {
			t.Fatalf("got otp=%q confidence=%q candidates=%+v", r.OTP, r.OTPConfidence, r.Score.Candidates)
		}
	})

	t.Run("YearAndPrice", func(t *testing.T) {
		r := Extract(ExtractInput{Text: "2024 invoice $1299. Code 55-1234"})
		if r.OTP != "1234" {
			t.Fatalf("got otp=%q candidates=%+v", r.OTP, r.Score.Candidates)
		}
		for _, c := range r.Score.Candidates {
			if c.ValueSHA8 == sha8("2024") && c.Score > 10 {
				t.Fatalf("year not demoted: %+v", c)
			}
			if c.ValueSHA8 == sha8("1299") && c.Score > 10 {
				t.Fatalf("price not demoted: %+v", c)
			}
		}
	})

	t.Run("DedupBodyAndHTML", func(t *testing.T) {
		r := Extract(ExtractInput{Text: "Your verification code is 4821", HTML: "Your verification code is 4821"})
		if r.OTP != "4821" || len(r.Score.Candidates) != 1 {
			t.Fatalf("otp=%q candidates=%+v", r.OTP, r.Score.Candidates)
		}
	})

	t.Run("SplitAcrossTags", func(t *testing.T) {
		r := Extract(ExtractInput{HTML: RenderText("<b>48</b>21")})
		if r.OTP != "4821" {
			t.Fatalf("got otp=%q", r.OTP)
		}
	})

	t.Run("NoCandidates", func(t *testing.T) {
		r := Extract(ExtractInput{})
		if r.OTP != "" || r.OTPConfidence != "none" || len(r.Score.Candidates) != 0 {
			t.Fatalf("empty input: %+v", r)
		}
	})

	t.Run("RankLinks_UnsubscribeDemoted", func(t *testing.T) {
		r := Extract(ExtractInput{
			Text: "Confirm https://target.example/verify?token=abcdefghijklmnop or https://target.example/unsubscribe?token=abcdefghijklmnop",
			From: "noreply@target.example",
		})
		if !strings.Contains(r.Link, "/verify") {
			t.Fatalf("top link = %q links=%+v", r.Link, r.Score.Links)
		}
	})

	t.Run("RankLinks_ForeignHostDemoted", func(t *testing.T) {
		r := Extract(ExtractInput{
			Text: "https://mail.target.com/verify?code=abc123 https://target.com.evil.tld/verify?code=abc123",
			From: "noreply@target.com",
		})
		if !strings.Contains(r.Link, "mail.target.com") {
			t.Fatalf("top link = %q links=%+v", r.Link, r.Score.Links)
		}
	})
}
