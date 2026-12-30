package auth

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestLimiter() (*LoginLimiter, *time.Time) {
	now := time.Unix(1_800_000_000, 0)
	l := &LoginLimiter{hits: map[string][]time.Time{}}
	l.now = func() time.Time { return now }
	return l, &now
}

func TestLimiterWindow(t *testing.T) {
	l, now := newTestLimiter()
	lim := ByIP("web", "192.168.1.5")
	for i := range 10 {
		if a, _ := l.Try(lim); a == nil {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	a, wait := l.Try(lim)
	if a != nil || wait != limitWindow {
		t.Fatalf("11th attempt: %v, wait %v", a, wait)
	}
	*now = now.Add(limitWindow)
	if a, _ := l.Try(lim); a == nil {
		t.Fatal("still refused after the window")
	}
}

func TestLimiterRelease(t *testing.T) {
	l, _ := newTestLimiter()
	for range 100 {
		a, _ := l.Try(ByUser("Ann"), ByIP("web", "192.0.2.1"))
		if a == nil {
			t.Fatal("successful attempts were counted")
		}
		a.Release()
	}
	if len(l.hits) != 0 {
		t.Fatalf("left behind: %v", l.hits)
	}
}

// Requests sent all together must not get past the limit.
func TestLimiterTogether(t *testing.T) {
	l, _ := newTestLimiter()
	var passed atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			if a, _ := l.Try(ByIP("web", "192.0.2.1")); a != nil {
				passed.Add(1)
			}
		})
	}
	wg.Wait()
	if passed.Load() != 10 {
		t.Fatalf("%d attempts passed, want 10", passed.Load())
	}
}

func TestLimiterDaily(t *testing.T) {
	try := func(ip string) (passed int, wait time.Duration) {
		l, now := newTestLimiter()
		for range 10 {
			for range 10 {
				a, w := l.Try(ByIP("web", ip))
				if a != nil {
					passed++
				} else {
					wait = w
				}
			}
			*now = now.Add(limitWindow)
		}
		return passed, wait
	}
	if n, wait := try("203.0.113.9"); n != 50 || wait < 12*time.Hour {
		t.Errorf("public address: %d attempts, wait %v", n, wait)
	}
	if n, _ := try("172.17.0.1"); n != 100 {
		t.Errorf("private address: %d attempts, want no daily limit", n)
	}
}

func TestLimitKeys(t *testing.T) {
	if a, b := ByIP("web", "2001:db8:1:2::1"), ByIP("web", "2001:db8:1:2:ffff::9"); a.Key != b.Key {
		t.Errorf("same /64, different keys: %q %q", a.Key, b.Key)
	}
	if a, b := ByIP("web", "2001:db8:1:2::1"), ByIP("web", "2001:db8:1:3::1"); a.Key == b.Key {
		t.Errorf("different /64, same key: %q", a.Key)
	}
	if a, b := ByIP("web", "::ffff:192.0.2.1"), ByIP("web", "192.0.2.1"); a.Key != b.Key {
		t.Errorf("mapped IPv4: %q %q", a.Key, b.Key)
	}
	if ByUser("Ann").Key != ByUser("ann").Key {
		t.Error("the case of the username matters")
	}
}
