package feeds

import (
	"net/url"
	"strings"
	"testing"

	"github.com/mmcdole/gofeed"
)

const podcastFeed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" xmlns:media="http://search.yahoo.com/mrss/">
<channel><title>Pod</title><link>https://pod.example/</link>
<item><title>One</title><guid>1</guid>
  <enclosure url="http://cdn.example/ep1.mp3" type="audio/mpeg" length="1"/>
  <itunes:duration>1:02:05</itunes:duration></item>
<item><title>Two</title><guid>2</guid>
  <enclosure url="https://cdn.example/cover.jpg" type="image/jpeg"/>
  <enclosure url="/files/ep2.m4a?x=1" type=""/>
  <itunes:duration>754</itunes:duration></item>
<item><title>Three</title><guid>3</guid>
  <media:content url="https://cdn.example/ep3.ogg" medium="audio"/></item>
<item><title>Video</title><guid>4</guid>
  <enclosure url="https://cdn.example/v.mp4" type="video/mp4"/></item>
</channel></rss>`

func TestAudioOf(t *testing.T) {
	f, err := gofeed.NewParser().Parse(strings.NewReader(podcastFeed))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://pod.example/")
	want := []struct {
		url, typ string
		secs     int
	}{
		{"https://cdn.example/ep1.mp3", "audio/mpeg", 3725}, // http asked over https
		{"https://pod.example/files/ep2.m4a?x=1", "", 754},  // no type: by extension
		{"https://cdn.example/ep3.ogg", "", 0},              // media:content
		{"", "", 0},                                         // a video is no episode
	}
	for i, w := range want {
		u, typ, secs := audioOf(f.Items[i], base)
		if u != w.url || typ != w.typ || secs != w.secs {
			t.Errorf("item %d: %q %q %d, want %q %q %d", i, u, typ, secs, w.url, w.typ, w.secs)
		}
	}
}

func TestParseDuration(t *testing.T) {
	for in, want := range map[string]int{"": 0, "90": 90, "01:30": 90, "1:00:00": 3600, "12:34.5": 754, "x": 0, "1:2:3:4": 0, "99999": 0} {
		if got := parseDuration(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}
