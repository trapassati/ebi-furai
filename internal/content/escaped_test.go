package content

import (
	"strings"
	"testing"
)

func TestUnescapeTags(t *testing.T) {
	// As HDblog sends it: a real wrapper, everything inside escaped.
	raw := `<div class="textblock">C&#039;&egrave; un &lt;strong&gt;BYD Ti7&lt;/strong&gt; a 1 &amp;lt; 2.&lt;h2&gt;Titolo&lt;/h2&gt;` +
		`&lt;a href=&quot;https://example.test/x&quot;&gt;link&lt;/a&gt;` +
		`&lt;img src=&quot;https://example.test/p.jpg&quot; onerror=&quot;alert(1)&quot; /&gt;&lt;script&gt;alert(2)&lt;/script&gt;</div>`
	got := Sanitize(UnescapeTags(raw), nil)
	for _, want := range []string{"<strong>BYD Ti7</strong> a 1 &lt; 2.", "<h2>Titolo</h2>", `href="https://example.test/x"`, `<img src="https://example.test/p.jpg"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "alert") || strings.Contains(got, "&lt;strong") {
		t.Errorf("unsafe or still escaped: %q", got)
	}
	// An article already stored gives the same result.
	if stored := SanitizeStored(Sanitize(raw, nil), nil); stored != got {
		t.Errorf("stored %q, want %q", stored, got)
	}
	// Text that shows or names tags is left alone.
	for _, same := range []string{
		`<p>The &lt;strong&gt; tag and the &lt;em&gt; tag</p>`,
		`<p>Write <code>&lt;b&gt;bold&lt;/b&gt;</code></p>`,
		`<pre>&lt;p&gt;text&lt;/p&gt;</pre>`,
		`<p>1 &lt; 2 and 3 &gt; 2</p>`,
	} {
		if got := UnescapeTags(same); got != same {
			t.Errorf("UnescapeTags(%q) = %q", same, got)
		}
	}
}
