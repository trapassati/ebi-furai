package content

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Some feeds (HDblog, for example) escape the HTML of their articles twice:
// "&lt;strong&gt;" reaches the reader as literal text.

// UnescapeTags turns the markup left as literal text in raw back into HTML.
// The result is not safe: it must go through Sanitize. HTML without such
// markup comes back unchanged.
func UnescapeTags(raw string) string {
	if !strings.Contains(raw, "&lt;") {
		return raw
	}
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(raw), body)
	if err != nil {
		return raw
	}
	for _, n := range nodes {
		body.AppendChild(n)
	}
	var texts []*html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		switch n.DataAtom {
		case atom.Code, atom.Pre, atom.Kbd, atom.Samp, atom.Script, atom.Style, atom.Textarea:
			return // markup shown on purpose, or not text
		}
		if n.Type == html.TextNode && escapedMarkup(n.Data) {
			texts = append(texts, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(body)
	if len(texts) == 0 {
		return raw
	}
	for _, t := range texts {
		parsed, err := html.ParseFragment(strings.NewReader(t.Data), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil {
			continue
		}
		for _, n := range parsed {
			t.Parent.InsertBefore(n, t)
		}
		t.Parent.RemoveChild(t)
	}
	var buf bytes.Buffer
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&buf, c); err != nil {
			return raw
		}
	}
	return buf.String()
}

// SanitizeStored prepares the feed text of articles stored before UnescapeTags
// was applied to new ones.
func SanitizeStored(stored string, base *url.URL) string {
	fixed := UnescapeTags(stored)
	if fixed == stored {
		return stored
	}
	return Sanitize(fixed, base)
}

// escapedMarkup reports whether a text holds real markup: a tag that opens
// and closes around something, or a picture with its address. A text that
// only names a tag ("the <strong> tag") does not.
func escapedMarkup(text string) bool {
	open := map[string]int{} // tag -> where its content starts
	for _, m := range escapedTag.FindAllStringIndex(text, -1) {
		tag := text[m[0]:m[1]]
		name := strings.ToLower(strings.Trim(tag, "</>"))
		if i := strings.IndexAny(name, " \t\r\n/"); i >= 0 {
			name = name[:i]
		}
		if name == "img" && strings.Contains(strings.ToLower(tag), "src=") {
			return true
		}
		if !strings.HasPrefix(tag, "</") {
			open[name] = m[1]
			continue
		}
		if start, ok := open[name]; ok && strings.TrimSpace(text[start:m[0]]) != "" {
			return true
		}
	}
	return false
}
