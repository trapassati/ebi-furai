package auth

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	limitWindow = 15 * time.Minute
	limitDay    = 24 * time.Hour
)

// Limit is one counter an attempt is held to: at most Max failures in 15
// minutes and, if Daily is not zero, at most Daily in 24 hours.
type Limit struct {
	Key   string
	Max   int
	Daily int
}

// ByIP limits the attempts of one address. IPv6 addresses count as their
// /64, which is what a single customer gets. An address on the internet that
// insists is kept out for the day; not a private one, which may be a proxy
// everybody comes through.
func ByIP(scope, ip string) Limit {
	l := Limit{Key: scope + "-ip:" + Network(ip), Max: 10}
	if a, err := netip.ParseAddr(ip); err == nil {
		if a = a.Unmap(); a.IsGlobalUnicast() && !a.IsPrivate() {
			l.Daily = 50
		}
	}
	return l
}

// Network is what counts as one address: the address itself, or the /64 of
// an IPv6 one.
func Network(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap().WithZone("")
	if a.Is6() {
		if p, err := a.Prefix(64); err == nil {
			return p.String()
		}
	}
	return a.String()
}

// ByUser limits the attempts on one account, from any address.
func ByUser(name string) Limit {
	name = strings.ToLower(name)
	if len(name) > 64 { // longer than any username
		name = name[:64]
	}
	return Limit{Key: "user:" + name, Max: 20}
}

// LoginLimiter counts failed attempts in a sliding window. It lives in
// memory: the app runs as a single process.
type LoginLimiter struct {
	mu   sync.Mutex
	now  func() time.Time
	hits map[string][]time.Time
}

func NewLoginLimiter() *LoginLimiter {
	l := &LoginLimiter{now: time.Now, hits: map[string][]time.Time{}}
	go l.janitor()
	return l
}

// Attempt is an attempt under way. It counts as failed from the start, so
// that many requests sent together cannot all pass before the first failure
// is recorded; Release takes it back when it was not a failure.
type Attempt struct {
	l    *LoginLimiter
	at   time.Time
	keys []string
}

// Try starts an attempt. When one of the limits is reached it returns nil
// and how long to wait.
func (l *LoginLimiter) Try(limits ...Limit) (*Attempt, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if wait := l.wait(now, limits); wait > 0 {
		return nil, wait
	}
	a := &Attempt{l: l, at: now}
	for _, lim := range limits {
		l.hits[lim.Key] = append(l.hits[lim.Key], now)
		a.keys = append(a.keys, lim.Key)
	}
	return a, 0
}

// Wait tells how long another attempt would have to wait, without starting it.
func (l *LoginLimiter) Wait(limits ...Limit) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.wait(l.now(), limits)
}

func (l *LoginLimiter) wait(now time.Time, limits []Limit) time.Duration {
	var wait time.Duration
	for _, lim := range limits {
		list := l.prune(lim.Key, now)
		if n := len(list) - lim.Max; n >= 0 {
			wait = max(wait, list[n].Add(limitWindow).Sub(now))
		}
		if n := len(list) - lim.Daily; lim.Daily > 0 && n >= 0 {
			wait = max(wait, list[n].Add(limitDay).Sub(now))
		}
	}
	return wait
}

// Release takes the attempt back: it succeeded, or could not be judged.
func (a *Attempt) Release() {
	a.l.mu.Lock()
	defer a.l.mu.Unlock()
	for _, k := range a.keys {
		list := a.l.hits[k]
		for i, t := range list {
			if t.Equal(a.at) {
				list = append(list[:i:i], list[i+1:]...)
				break
			}
		}
		if len(list) == 0 {
			delete(a.l.hits, k)
		} else {
			a.l.hits[k] = list
		}
	}
	a.keys = nil
}

// prune forgets the failures older than a day.
func (l *LoginLimiter) prune(key string, now time.Time) []time.Time {
	list := l.hits[key]
	cut := 0
	for cut < len(list) && now.Sub(list[cut]) >= limitDay {
		cut++
	}
	if cut > 0 {
		if list = list[cut:]; len(list) == 0 {
			delete(l.hits, key)
		} else {
			l.hits[key] = list
		}
	}
	return list
}

func (l *LoginLimiter) janitor() {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for range t.C {
		l.mu.Lock()
		now := l.now()
		for k := range l.hits {
			l.prune(k, now)
		}
		l.mu.Unlock()
	}
}
