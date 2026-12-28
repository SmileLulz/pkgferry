//go:build android

package securestore

import "errors"

// ErrUnsupported is returned on Android, which has no credential manager
// that a command-line program can use. There is no plaintext fallback.
var ErrUnsupported = errors.New("secure credential storage is not supported on Android")

type Keyring struct{}

func NewKeyring() *Keyring {
	return &Keyring{}
}

func (k *Keyring) Set(id, secret string) error {
	return ErrUnsupported
}

func (k *Keyring) Get(id string) (string, error) {
	return "", ErrUnsupported
}

func (k *Keyring) Delete(id string) error {
	return ErrUnsupported
}
