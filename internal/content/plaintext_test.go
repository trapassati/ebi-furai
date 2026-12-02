package content

import "testing"

func TestStripEscapedTags(t *testing.T) {
	cases := map[string]string{
		PlainText("<p>La <strong>Peugeot 208</strong> si prepara</p>"):      "La Peugeot 208 si prepara",
		PlainText("La &lt;strong&gt;Peugeot 208&lt;/strong&gt; si prepara"): "La Peugeot 208 si prepara",
		PlainText("1 &lt; 2 e 3 &gt; 2"):                                    "1 < 2 e 3 > 2",
		PlainText("Il tag &lt;video&gt; di HTML5"):                          "Il tag <video> di HTML5",
		"Tom &amp; Jerry, 1 < 2":                                            "Tom &amp; Jerry, 1 < 2",
	}
	for in, want := range cases {
		if got := StripEscapedTags(in); got != want {
			t.Errorf("StripEscapedTags(%q) = %q, want %q", in, got, want)
		}
	}
}
