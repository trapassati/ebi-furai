package update

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"

	"golang.org/x/crypto/ssh"
)

//go:embed release-keys.txt
var releaseKeys []byte

// signatureUse is the "namespace" of ssh-keygen -Y sign: a signature made
// with the same key for something else is not one of a release.
const signatureUse = "ebi-furai-release"

var errNotSigned = errors.New("the signature is not one of the Ebi Furai releases")

// VerifyRelease tells whether signature (made by ssh-keygen -Y sign, see
// .github/workflows/release.yml) is one of message by a key of the releases.
func VerifyRelease(message, signature []byte) error {
	keys, err := parseKeys(releaseKeys)
	if err != nil {
		return err
	}
	return verify(keys, message, signature)
}

// ReleaseKeys returns the fingerprints of the keys of the releases.
func ReleaseKeys() ([]string, error) {
	keys, err := parseKeys(releaseKeys)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = ssh.FingerprintSHA256(k)
	}
	return out, nil
}

// parseKeys reads one key per line, skipping empty lines and comments.
func parseKeys(text []byte) ([]ssh.PublicKey, error) {
	var keys []ssh.PublicKey
	for line := range bytes.Lines(text) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		k, _, _, _, err := ssh.ParseAuthorizedKey(line)
		if err != nil {
			return nil, fmt.Errorf("release key: %w", err)
		}
		if k.Type() != ssh.KeyAlgoED25519 {
			return nil, fmt.Errorf("release key: %s instead of %s", k.Type(), ssh.KeyAlgoED25519)
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// verify checks a signature in the format of OpenSSH (PROTOCOL.sshsig).
func verify(keys []ssh.PublicKey, message, signature []byte) error {
	const magic = "SSHSIG"
	block, _ := pem.Decode(signature)
	if block == nil || block.Type != "SSH SIGNATURE" {
		return errNotSigned
	}
	blob, ok := bytes.CutPrefix(block.Bytes, []byte(magic))
	if !ok {
		return errNotSigned
	}
	var s struct {
		Version   uint32
		PublicKey string
		Namespace string
		Reserved  string
		HashAlg   string
		Signature string
	}
	if err := ssh.Unmarshal(blob, &s); err != nil || s.Version != 1 || s.Namespace != signatureUse {
		return errNotSigned
	}
	var hash []byte
	switch s.HashAlg {
	case "sha512":
		h := sha512.Sum512(message)
		hash = h[:]
	case "sha256":
		h := sha256.Sum256(message)
		hash = h[:]
	default:
		return errNotSigned
	}
	var sig ssh.Signature
	if err := ssh.Unmarshal([]byte(s.Signature), &sig); err != nil {
		return errNotSigned
	}
	signed := append([]byte(magic), ssh.Marshal(struct{ Namespace, Reserved, HashAlg, Hash string }{
		s.Namespace, s.Reserved, s.HashAlg, string(hash),
	})...)
	for _, k := range keys {
		if string(k.Marshal()) == s.PublicKey && k.Verify(signed, &sig) == nil {
			return nil
		}
	}
	return errNotSigned
}
