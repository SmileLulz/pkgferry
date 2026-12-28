//go:build !android

package securestore

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

const serviceName = "com.smilelulz.pkgferry"

type Keyring struct{}

func NewKeyring() *Keyring {
	return &Keyring{}
}

func credentialID(id string) string {
	return "secret:" + id
}

func (k *Keyring) Set(id, secret string) error {
	if id == "" || secret == "" {
		return fmt.Errorf("credential ID and secret are required")
	}

	if err := keyring.Set(
		serviceName,
		credentialID(id),
		secret,
	); err != nil {
		return fmt.Errorf("store credential in OS keyring: %w", err)
	}

	return nil
}

func (k *Keyring) Get(id string) (string, error) {
	secret, err := keyring.Get(
		serviceName,
		credentialID(id),
	)
	if err != nil {
		return "", fmt.Errorf("retrieve credential from OS keyring: %w", err)
	}

	return secret, nil
}

func (k *Keyring) Delete(id string) error {
	err := keyring.Delete(
		serviceName,
		credentialID(id),
	)

	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("delete credential from OS keyring: %w", err)
	}

	return nil
}
