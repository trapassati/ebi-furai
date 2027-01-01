package backup

import (
	"bufio"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"time"

	"filippo.io/age"

	"github.com/trapassati/ebi-furai/internal/db"
)

// The copies elsewhere can be encrypted with a secret phrase. They are
// standard age files (https://age-encryption.org), so they can be opened
// without Ebi Furai too: age -d -o backup.db.gz backup.db.gz.age

const sealedSuffix = ".age"
const sealedMagic = "age-encryption.org/"

var (
	// ErrPhraseNeeded: the backup is encrypted and no phrase was given.
	ErrPhraseNeeded = errors.New("the backup is encrypted: enter its secret phrase")
	// ErrWrongPhrase: the phrase does not open the backup.
	ErrWrongPhrase = errors.New("the secret phrase does not open this backup")
	// ErrCopiesSealed: a restored database may come from before the copies
	// were encrypted. Going on would put readable copies next to them.
	ErrCopiesSealed = errors.New("the copies there are encrypted, but no secret phrase is set here: choose Encrypt the copies and enter it")
	// ErrCopiesOtherPhrase is the same, with a phrase that was changed later.
	ErrCopiesOtherPhrase = errors.New("the copies there use another secret phrase: choose Change the phrase and enter it")
)

// workFactor is the cost of trying a phrase: 2^17 takes 128 MB of memory
// for a moment, which a Raspberry Pi can spare.
var workFactor = 17

// maxWorkFactor is what the age command uses; a crafted file asking for
// more would take all the memory.
const maxWorkFactor = 18

// Crypt is how the copies elsewhere are encrypted.
type Crypt struct {
	Phrase   string              // empty: not encrypted
	Previous []string            // older phrases, while copies may still use them
	Since    time.Time           // when the above was last chosen
	Done     func(phrase string) // every copy now uses this phrase
}

// seal writes src encrypted to the file dst.
func seal(dst string, src io.Reader, phrase string) error {
	rcpt, err := age.NewScryptRecipient(phrase)
	if err != nil {
		return err
	}
	rcpt.SetWorkFactor(workFactor)
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	zw, err := age.Encrypt(out, rcpt)
	if err != nil {
		return err
	}
	if _, err := io.Copy(zw, src); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return out.Close()
}

// unseal opens an encrypted backup. ErrWrongPhrase when the phrase is not
// its own.
func unseal(src io.Reader, phrase string) (io.Reader, error) {
	id, err := age.NewScryptIdentity(phrase)
	if err != nil {
		return nil, ErrPhraseNeeded // only an empty phrase is refused
	}
	id.SetMaxWorkFactor(maxWorkFactor)
	from := &sourceReader{r: src}
	r, err := age.Decrypt(from, id)
	if from.err != nil {
		return nil, from.err
	}
	var noMatch *age.NoIdentityMatchError
	if errors.As(err, &noMatch) {
		return nil, ErrWrongPhrase
	}
	if err != nil {
		return nil, db.ErrDamaged
	}
	return &unsealed{r: r, from: from}, nil
}

// sourceReader remembers an error of the source (the network, the disk),
// to tell it from a damaged file.
type sourceReader struct {
	r   io.Reader
	err error
}

func (s *sourceReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && err != io.EOF {
		s.err = err
	}
	return n, err
}

type unsealed struct {
	r    io.Reader
	from *sourceReader
}

func (u *unsealed) Read(p []byte) (int, error) {
	n, err := u.r.Read(p)
	if err != nil && err != io.EOF {
		if u.from.err != nil {
			return n, u.from.err
		}
		return n, db.ErrDamaged
	}
	return n, err
}

// Open returns the content of a backup that may be encrypted; one that is
// not is returned as it is, whatever the phrase.
func Open(src io.Reader, phrase string) (io.Reader, error) {
	br := bufio.NewReader(src)
	if magic, _ := br.Peek(len(sealedMagic)); string(magic) != sealedMagic {
		return br, nil
	}
	return unseal(br, phrase)
}

// checkedGzip copies a gzip file through fn while making sure it is whole:
// db.ErrDamaged when it is not.
func checkedGzip(src io.Reader, fn func(io.Reader) error) error {
	from := &sourceReader{r: src}
	pr, pw := io.Pipe()
	checked := make(chan error, 1)
	go func() {
		zr, err := gzip.NewReader(pr)
		if err == nil {
			_, err = io.Copy(io.Discard, zr)
		}
		io.Copy(io.Discard, pr) // never block the writer
		checked <- err
	}()
	err := fn(io.TeeReader(from, pw))
	pw.Close()
	bad := <-checked
	switch {
	case from.err != nil:
		return from.err
	case err != nil:
		return err
	case bad != nil:
		return db.ErrDamaged
	}
	return nil
}
