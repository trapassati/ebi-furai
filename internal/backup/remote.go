package backup

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/trapassati/ebi-furai/internal/db"
)

// Remote is a folder elsewhere (a WebDAV server) where copies of the
// backups are kept, with the same rotation as here, encrypted or not.
type Remote interface {
	Upload(ctx context.Context, name, file string) error
	Download(ctx context.Context, name string) (io.ReadCloser, error)
	List(ctx context.Context) ([]string, error)
	Delete(ctx context.Context, name string) error
	URL() string
}

// RemoteStatus is how the copies elsewhere are doing.
type RemoteStatus struct {
	Syncing   bool      `json:"syncing"`
	LastOK    time.Time `json:"last_ok,omitzero"`
	LastError string    `json:"last_error,omitempty"`
	ErrorAt   time.Time `json:"error_at,omitzero"`
	Count     int       `json:"count"`
	Newest    string    `json:"newest,omitempty"`
}

type remoteState struct {
	provider func() (Remote, error) // nil Remote = not configured
	crypt    func() (Crypt, error)  // nil = never encrypted
	mu       sync.Mutex             // one sync at a time
	smu      sync.Mutex             // guards status and dirty
	status   RemoteStatus
	dirty    bool
}

// SetRemote tells the manager where to copy the backups. The function is
// asked at every sync, so a change of settings applies at once; it returns
// a nil Remote when copies elsewhere are off.
func (m *Manager) SetRemote(provider func() (Remote, error)) {
	m.remote.provider = provider
	m.remote.smu.Lock()
	m.remote.dirty = true
	m.remote.smu.Unlock()
}

// SetCrypt tells the manager how to encrypt the copies elsewhere, asked at
// every sync like the folder.
func (m *Manager) SetCrypt(provider func() (Crypt, error)) { m.remote.crypt = provider }

// RemoteStatus returns the state of the copies elsewhere.
func (m *Manager) RemoteStatus() RemoteStatus {
	m.remote.smu.Lock()
	defer m.remote.smu.Unlock()
	return m.remote.status
}

// ResetRemote forgets the status (settings changed or removed) and marks a
// sync as needed.
func (m *Manager) ResetRemote() {
	m.remote.smu.Lock()
	m.remote.status = RemoteStatus{}
	m.remote.dirty = true
	m.remote.smu.Unlock()
}

func (m *Manager) setStatus(fn func(*RemoteStatus)) {
	m.remote.smu.Lock()
	fn(&m.remote.status)
	m.remote.smu.Unlock()
}

// syncSoon runs a sync in the background (after a new backup).
func (m *Manager) syncSoon() {
	if m.remote.provider == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		if err := m.Sync(ctx); err != nil {
			slog.Warn("backup copy elsewhere failed", "err", err)
		}
	}()
}

// syncDue reports whether the hourly check should sync: something changed,
// or the last attempt failed.
func (m *Manager) syncDue() bool {
	m.remote.smu.Lock()
	defer m.remote.smu.Unlock()
	return m.remote.dirty || m.remote.status.LastError != ""
}

// Sync uploads the backups the remote folder does not have yet (newest
// first), then removes there the ones the rotation no longer keeps, and
// leftovers of broken uploads.
func (m *Manager) Sync(ctx context.Context) error {
	if m.remote.provider == nil {
		return nil
	}
	// The settings are read once it is this sync's turn: one that waited
	// must not go on with the settings of before.
	m.remote.mu.Lock()
	defer m.remote.mu.Unlock()
	rm, err := m.remote.provider()
	var c Crypt
	if err == nil && rm != nil && m.remote.crypt != nil {
		c, err = m.remote.crypt()
	}
	if err != nil || rm == nil {
		if err != nil {
			m.setStatus(func(st *RemoteStatus) { st.LastError, st.ErrorAt = err.Error(), time.Now() })
		}
		return err
	}
	m.setStatus(func(st *RemoteStatus) { st.Syncing = true })
	m.remote.smu.Lock()
	m.remote.dirty = false
	m.remote.smu.Unlock()
	err = m.sync(ctx, rm, c)
	m.setStatus(func(st *RemoteStatus) {
		st.Syncing = false
		if err != nil {
			st.LastError, st.ErrorAt = err.Error(), time.Now()
		} else {
			st.LastError, st.ErrorAt, st.LastOK = "", time.Time{}, time.Now()
		}
	})
	return err
}

// remoteFiles is what the folder has: the backups by name (without ".age"),
// readable or encrypted, and leftovers of broken uploads.
type remoteFiles struct {
	plain, sealed map[string]bool
	broken        []string
}

func listRemote(ctx context.Context, rm Remote) (remoteFiles, error) {
	f := remoteFiles{plain: map[string]bool{}, sealed: map[string]bool{}}
	names, err := rm.List(ctx)
	if err != nil {
		return f, err
	}
	for _, n := range names {
		base, sealed := strings.CutSuffix(n, sealedSuffix)
		switch {
		case nameRE.MatchString(base) && sealed:
			f.sealed[base] = true
		case nameRE.MatchString(n):
			f.plain[n] = true
		case strings.HasPrefix(n, prefix) && (strings.HasSuffix(n, ".db.gz.part") || strings.HasSuffix(n, ".db.gz"+sealedSuffix+".part")):
			f.broken = append(f.broken, n)
		}
		// anything else is not ours: never touched
	}
	return f, nil
}

// infos lists the backups there, newest first, each once.
func (m *Manager) infos(f remoteFiles) []Info {
	all := maps.Clone(f.plain)
	maps.Copy(all, f.sealed)
	list := []Info{}
	for n := range all {
		if t, err := time.ParseInLocation(layout, n[len(prefix):len(prefix)+len(layout)], m.loc); err == nil {
			list = append(list, Info{Name: n, Time: t})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Time.After(list[j].Time) })
	return list
}

func (m *Manager) sync(ctx context.Context, rm Remote, c Crypt) error {
	there, err := listRemote(ctx, rm)
	if err != nil {
		return err
	}
	local, err := m.List()
	if err != nil {
		return err
	}
	if err := m.checkPhrase(ctx, rm, there, local, c); err != nil {
		return err
	}
	here := map[string]bool{}
	fresh := map[string]bool{} // encrypted in this sync
	for _, b := range local {  // newest first
		here[b.Name] = true
		if there.sealed[b.Name] || (c.Phrase == "" && there.plain[b.Name]) {
			continue
		}
		if err := m.upload(ctx, rm, b.Name, c.Phrase); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue // deleted here meanwhile
			}
			return err
		}
		if c.Phrase == "" {
			there.plain[b.Name] = true
		} else {
			there.sealed[b.Name], fresh[b.Name] = true, true
		}
		slog.Info("backup copied elsewhere", "name", b.Name, "to", rm.URL(), "encrypted", c.Phrase != "")
	}
	for _, n := range there.broken {
		rm.Delete(ctx, n)
	}
	// The rotation, over what is there now.
	remote := m.infos(there)
	keep := Keep(remote, m.keepDaily, m.keepWeekly, m.loc)
	var failed error
	if c.Phrase != "" {
		failed = m.encryptOlder(ctx, rm, there, keep, here, fresh, c)
	}
	kept := 0
	for _, b := range remote {
		if keep[b.Name] {
			kept++
			continue
		}
		if there.plain[b.Name] {
			if err := rm.Delete(ctx, b.Name); err != nil {
				return err
			}
		}
		if there.sealed[b.Name] {
			if err := rm.Delete(ctx, b.Name+sealedSuffix); err != nil {
				return err
			}
		}
		slog.Info("backup copy removed elsewhere", "name", b.Name)
	}
	m.setStatus(func(st *RemoteStatus) {
		st.Count = kept
		st.Newest = ""
		if len(remote) > 0 {
			st.Newest = remote[0].Name
		}
	})
	if failed == nil && c.Phrase != "" && len(c.Previous) > 0 && c.Done != nil {
		c.Done(c.Phrase)
	}
	return failed
}

// checkPhrase stops a sync whose settings are older than the copies there,
// as after restoring a backup made before the phrase was set or changed.
func (m *Manager) checkPhrase(ctx context.Context, rm Remote, there remoteFiles, local []Info, c Crypt) error {
	newest := ""
	for _, b := range m.infos(there) {
		if there.sealed[b.Name] {
			if b.Time.After(c.Since) {
				newest = b.Name
			}
			break
		}
	}
	if newest == "" {
		return nil
	}
	if c.Phrase == "" {
		return ErrCopiesSealed
	}
	// Opening one takes a moment: only when there is something to send.
	if !slices.ContainsFunc(local, func(b Info) bool { return !there.sealed[b.Name] }) {
		return nil
	}
	err := opens(ctx, rm, newest, c.Phrase)
	for _, old := range c.Previous {
		if !errors.Is(err, ErrWrongPhrase) {
			break
		}
		err = opens(ctx, rm, newest, old) // about to be encrypted again
	}
	if errors.Is(err, ErrWrongPhrase) {
		return ErrCopiesOtherPhrase
	}
	if errors.Is(err, db.ErrDamaged) {
		return nil // says nothing about the phrase
	}
	return err
}

// opens reports whether the phrase opens an encrypted copy (nil), reading
// only its beginning.
func opens(ctx context.Context, rm Remote, name, phrase string) error {
	body, err := rm.Download(ctx, name+sealedSuffix)
	if err != nil {
		return err
	}
	defer body.Close()
	_, err = unseal(body, phrase)
	return err
}

// encryptOlder takes care of the copies made before the phrase was set or
// changed: the readable ones are replaced with encrypted ones, the ones
// with an older phrase are encrypted again. A readable copy is deleted only
// once its encrypted one is in place and opens. A copy that cannot be
// converted (damaged, or with a phrase nobody gave) is left alone.
func (m *Manager) encryptOlder(ctx context.Context, rm Remote, there remoteFiles, keep, here, fresh map[string]bool, c Crypt) error {
	var failed error
	note := func(name string, err error) {
		slog.Warn("backup copy not encrypted", "name", name, "err", err)
		if !errors.Is(err, db.ErrDamaged) && !errors.Is(err, ErrWrongPhrase) && failed == nil {
			failed = err
		}
	}
	for _, b := range m.infos(there) {
		if !keep[b.Name] || fresh[b.Name] {
			continue
		}
		var err error
		switch {
		case !there.sealed[b.Name]: // only there, readable
			err = m.convert(ctx, rm, b.Name, nil, c.Phrase)
		case len(c.Previous) > 0:
			if err = opens(ctx, rm, b.Name, c.Phrase); !errors.Is(err, ErrWrongPhrase) {
				break // already done by a sync that was interrupted
			}
			if here[b.Name] {
				err = m.upload(ctx, rm, b.Name, c.Phrase)
			} else {
				err = m.convert(ctx, rm, b.Name, c.Previous, c.Phrase)
			}
		default:
			continue
		}
		if err != nil {
			note(b.Name, err)
			continue
		}
		there.sealed[b.Name] = true
	}
	for name := range there.plain {
		if !keep[name] || !there.sealed[name] {
			continue // the rotation removes it, or there is no other copy
		}
		if err := opens(ctx, rm, name, c.Phrase); err != nil {
			note(name, err)
			continue
		}
		if err := rm.Delete(ctx, name); err != nil {
			note(name, err)
			continue
		}
		slog.Info("readable backup copy replaced with an encrypted one", "name", name)
	}
	return failed
}

// upload sends a backup of this server, encrypted when there is a phrase.
func (m *Manager) upload(ctx context.Context, rm Remote, name, phrase string) error {
	file := filepath.Join(m.dir, name)
	if phrase == "" {
		return rm.Upload(ctx, name, file)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return m.sendSealed(ctx, rm, name, func(tmp string) error { return seal(tmp, f, phrase) })
}

// convert encrypts a copy that is only on the other server; previous are
// the phrases to open it with, none when it is readable.
func (m *Manager) convert(ctx context.Context, rm Remote, name string, previous []string, phrase string) error {
	if len(previous) == 0 {
		return m.convertWith(ctx, rm, name, "", phrase)
	}
	err := error(ErrWrongPhrase)
	for _, old := range previous {
		if err = m.convertWith(ctx, rm, name, old, phrase); !errors.Is(err, ErrWrongPhrase) {
			break
		}
	}
	return err
}

func (m *Manager) convertWith(ctx context.Context, rm Remote, name, old, phrase string) error {
	from := name
	if old != "" {
		from += sealedSuffix
	}
	body, err := rm.Download(ctx, from)
	if err != nil {
		return err
	}
	defer body.Close()
	var src io.Reader = body
	if old != "" {
		if src, err = unseal(body, old); err != nil {
			return err
		}
	}
	return m.sendSealed(ctx, rm, name, func(tmp string) error {
		return checkedGzip(src, func(r io.Reader) error { return seal(tmp, r, phrase) })
	})
}

// sendSealed uploads the encrypted file that write prepares next to the
// backups (the size must be known before sending).
func (m *Manager) sendSealed(ctx context.Context, rm Remote, name string, write func(tmp string) error) error {
	tmp := filepath.Join(m.dir, ".copy"+sealedSuffix)
	defer os.Remove(tmp)
	if err := write(tmp); err != nil {
		return err
	}
	return rm.Upload(ctx, name+sealedSuffix, tmp)
}

// Delete removes a backup from this server's folder (not its copy
// elsewhere).
func (m *Manager) Delete(name string) error {
	if !nameRE.MatchString(name) {
		return ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	err := os.Remove(filepath.Join(m.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	if err == nil {
		slog.Info("backup deleted", "name", name)
	}
	return err
}
