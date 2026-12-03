package secretstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// fileStore encrypts each secret with AES-256-GCM under a random key kept
// in <dir>/key (0600; the folder 0700). It keeps a secret out of backups,
// diagnostics and casual reading of the profile folder; it does not
// protect against someone who can read files as the same user.
type fileStore struct {
	dir  string
	note string
}

// NewFileStore is the encrypted file store in dir.
func NewFileStore(dir string) Store { return &fileStore{dir: dir} }

func (f *fileStore) Info() Info { return Info{Kind: KindFile, Note: f.note} }

func (f *fileStore) path(name string) string { return filepath.Join(f.dir, name+".secret") }

func (f *fileStore) ready() error {
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(f.dir, 0o700)
}

// key reads the store's key, making one when create is set.
func (f *fileStore) key(create bool) ([]byte, error) {
	p := filepath.Join(f.dir, "key")
	b, err := os.ReadFile(p)
	if err == nil {
		if len(b) != 32 {
			return nil, errors.New("secret key file is damaged")
		}
		return b, nil
	}
	if !os.IsNotExist(err) || !create {
		return nil, err
	}
	if err := f.ready(); err != nil {
		return nil, err
	}
	b = make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	if err := writeFile(p, b); err != nil {
		return nil, err
	}
	return b, nil
}

func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (f *fileStore) Set(name, value string) error {
	if err := check(name, value); err != nil {
		return err
	}
	key, err := f.key(true)
	if err != nil {
		return fmt.Errorf("secret store: %w", err)
	}
	aead, err := gcm(key)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	// The name is bound to the ciphertext: a file renamed to another
	// secret's name does not open.
	out := aead.Seal(nonce, nonce, []byte(value), []byte(name))
	return writeFile(f.path(name), out)
}

func (f *fileStore) Get(name string) (string, bool, error) {
	if err := check(name, ""); err != nil {
		return "", false, err
	}
	b, err := os.ReadFile(f.path(name))
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	key, err := f.key(false)
	if err != nil {
		return "", false, errors.New("secret store: the key is missing; set the secret again")
	}
	aead, err := gcm(key)
	if err != nil {
		return "", false, err
	}
	if len(b) < aead.NonceSize() {
		return "", false, errors.New("secret store: a secret file is damaged; set it again")
	}
	plain, err := aead.Open(nil, b[:aead.NonceSize()], b[aead.NonceSize():], []byte(name))
	if err != nil {
		return "", false, errors.New("secret store: a secret file is damaged; set it again")
	}
	return string(plain), true, nil
}

func (f *fileStore) Delete(name string) error {
	if err := check(name, ""); err != nil {
		return err
	}
	if err := os.Remove(f.path(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// writeFile writes b with mode 0600 through a temporary file, so a crash
// never leaves half a secret.
func writeFile(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
