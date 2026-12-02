package content

import "testing"

func TestPlainText(t *testing.T) {
	cases := map[string]string{
		"<p>La <strong>Peugeot 208</strong> si prepara</p>":      "La Peugeot 208 si prepara",
		"La &lt;strong&gt;Peugeot 208&lt;/strong&gt; si prepara": "La Peugeot 208 si prepara",
		"1 &lt; 2 e 3 &gt; 2":           "1 < 2 e 3 > 2",
		"Il tag &lt;video&gt; di HTML5": "Il tag <video> di HTML5",
	}
	for in, want := range cases {
		if got := PlainText(in); got != want {
			t.Errorf("PlainText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStripEscapedTags(t *testing.T) {
	if got := StripEscapedTags("La <strong>terza</strong> serie"); got != "La terza serie" {
		t.Errorf("got %q", got)
	}
	if got := StripEscapedTags("Tom &amp; Jerry, 1 < 2"); got != "Tom &amp; Jerry, 1 < 2" {
		t.Errorf("plain text must stay as it is, got %q", got)
	}
}
