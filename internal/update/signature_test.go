package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The signatures are made by ssh-keygen, as in the release workflow.
func TestVerify(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("ssh-keygen", args...).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	sign := func(key, use string, extra ...string) []byte {
		t.Helper()
		file := filepath.Join(dir, "sums")
		os.Remove(file + ".sig")
		os.WriteFile(file, []byte("abc  file\n"), 0o600)
		run(append(append([]string{"-q", "-Y", "sign", "-f", filepath.Join(dir, key), "-n", use}, extra...), file)...)
		return read("sums.sig")
	}
	for _, k := range []string{"old", "new", "other"} {
		run("-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, k))
	}
	keys, err := parseKeys(append(append([]byte("# keys\n\n"), read("old.pub")...), read("new.pub")...))
	if err != nil || len(keys) != 2 {
		t.Fatal(keys, err)
	}
	msg := []byte("abc  file\n")
	good := sign("old", signatureUse)
	for name, sig := range map[string][]byte{
		"first key": good, "second key": sign("new", signatureUse), "sha256": sign("new", signatureUse, "-O", "hashalg=sha256"),
	} {
		if err := verify(keys, msg, sig); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if verify(keys, []byte("abd  file\n"), good) == nil {
		t.Error("a changed file passes")
	}
	if verify(nil, msg, good) == nil {
		t.Error("passes without keys")
	}
	for name, sig := range map[string][]byte{
		"unknown key": sign("other", signatureUse), "another use": sign("old", "git"),
		"empty": nil, "text": []byte("signed, trust me"), "cut": good[:len(good)/2],
		"no content": []byte("-----BEGIN SSH SIGNATURE-----\nU1NIU0lH\n-----END SSH SIGNATURE-----\n"),
	} {
		if verify(keys, msg, sig) == nil {
			t.Errorf("%s: passes", name)
		}
	}
}

func TestReleaseKeys(t *testing.T) {
	if keys, err := ReleaseKeys(); err != nil || len(keys) == 0 {
		t.Fatal(keys, err)
	}
}
