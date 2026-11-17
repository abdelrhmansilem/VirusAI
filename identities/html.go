package identities

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

var (
	htmlSkipTags  = map[string]bool{"script": true, "style": true, "head": true, "noscript": true, "svg": true}
	htmlBlockTags = map[string]bool{
		"p": true, "div": true, "li": true, "tr": true, "br": true, "hr": true,
		"ul": true, "ol": true, "table": true, "td": true, "th": true,
		"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
		"blockquote": true, "pre": true, "section": true, "article": true,
	}
)

func normalizeRenderedText(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = norm.NFKC.String(s)
	return strings.Join(strings.Fields(s), " ")
}

// RenderText walks an HTML document into plain text. Inline siblings join with
// no separator (so <b>48</b>21 -> 4821); block siblings get one space. Script,
// style, head and noscript subtrees are skipped. Text is NFKC-normalised and
// non-breaking spaces are folded to plain spaces.
func RenderText(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return normalizeRenderedText(src)
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && htmlSkipTags[n.Data] {
			return
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && htmlSkipTags[c.Data] {
				if b.Len() > 0 {
					b.WriteByte(' ')
				}
				continue
			}
			if c.Type == html.ElementNode && htmlBlockTags[c.Data] && b.Len() > 0 {
				out := b.String()
				if !strings.HasSuffix(out, " ") && !strings.HasSuffix(out, "\n") {
					b.WriteByte(' ')
				}
			}
			walk(c)
		}
	}
	walk(doc)
	return normalizeRenderedText(b.String())
}
