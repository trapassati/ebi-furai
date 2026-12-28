package content

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Many news sites declare the text of the article in the page's structured
// data (JSON-LD, "articleBody"). On very short articles readability can pick
// the wrong block, such as the footer: the declared text tells when it did,
// and where in the page the article really is.

const (
	minDeclared   = 100 // letters and digits: less is not enough to judge
	declaredProbe = 60  // letters and digits compared at each point
)

// shortcode matches the tags of the site's own editor, left in the declared
// text: [gallery id="3"], [/caption]. Plain brackets ("[sic]") are text.
var shortcode = regexp.MustCompile(`\[(?:/[a-zA-Z][\w-]*|[a-zA-Z][\w-]*(?:\s+[\w-]+=(?:"[^"]*"|'[^']*'|[^\s\]]+))+\s*/?)\]`)

// declaredArticle returns the element of the page that holds the declared
// text, sanitized, or "" when nothing is declared, when extracted already has
// it, or when the page does not show it (a paywall: it stays closed).
func declaredArticle(page []byte, extracted string, base *url.URL) string {
	if !bytes.Contains(page, []byte("articleBody")) {
		return ""
	}
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return ""
	}
	text := PlainText(html.UnescapeString(declaredBody(doc)))
	body := []rune(squash(shortcode.ReplaceAllString(text, " ")))
	if len(body) < minDeclared {
		return ""
	}
	start := string(body[:declaredProbe])
	middle := string(body[(len(body)-declaredProbe)/2:][:declaredProbe])
	end := string(body[len(body)-declaredProbe:])
	got := squash(PlainText(extracted))
	// Some sites (HDmotori) declare the summary as the text of the article:
	// it must not take the place of a longer text.
	if len([]rune(got)) > len(body) && isSummary(doc, string(body)) {
		return ""
	}
	if strings.Contains(got, start) || strings.Contains(got, middle) || strings.Contains(got, end) {
		return ""
	}
	// The smallest element with both the beginning and the end.
	holds := func(n *html.Node) bool {
		var b strings.Builder
		visibleText(n, &b)
		s := squash(b.String())
		i := strings.Index(s, start)
		return i >= 0 && strings.Contains(s[i:], end)
	}
	if !holds(doc) {
		return ""
	}
	node := doc
	for next := node; next != nil; {
		node, next = next, nil
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && holds(c) {
				next = c
				break
			}
		}
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, node); err != nil {
		return ""
	}
	return Sanitize(buf.String(), base)
}

// isSummary reports whether body, already squashed, is what the page gives as
// its description.
func isSummary(doc *html.Node, body string) bool {
	for n := range doc.Descendants() {
		if n.DataAtom != atom.Meta {
			continue
		}
		switch strings.ToLower(attr(n, "name") + attr(n, "property")) {
		case "description", "og:description", "twitter:description":
			if strings.Contains(squash(PlainText(attr(n, "content"))), body) {
				return true
			}
		}
	}
	return false
}

// declaredBody returns the longest articleBody of the JSON-LD blocks.
func declaredBody(doc *html.Node) string {
	best := ""
	var look func(v any)
	look = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				look(x)
			}
		case map[string]any:
			if s, ok := v["articleBody"].(string); ok && len(s) > len(best) {
				best = s
			}
			for _, x := range v {
				look(x)
			}
		}
	}
	for n := range doc.Descendants() {
		if n.DataAtom != atom.Script || n.FirstChild == nil {
			continue
		}
		for _, a := range n.Attr {
			if a.Key == "type" && strings.EqualFold(strings.TrimSpace(a.Val), "application/ld+json") {
				var v any
				if json.Unmarshal([]byte(n.FirstChild.Data), &v) == nil {
					look(v)
				}
			}
		}
	}
	return best
}

// visibleText collects the text of n, without what a page does not show as
// text (scripts, form fields).
func visibleText(n *html.Node, b *strings.Builder) {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Textarea, atom.Template, atom.Noscript, atom.Head:
		return
	}
	if n.Type == html.TextNode {
		b.WriteString(n.Data)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		visibleText(c, b)
	}
}

// squash keeps only letters and digits, in lower case: spaces, punctuation
// and quotes often differ between the declared text and the page.
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
