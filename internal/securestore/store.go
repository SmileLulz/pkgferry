// Package securestore keeps secrets in the OS credential manager.
package securestore

type Store interface {
	Set(id, secret string) error
	Get(id string) (string, error)
	Delete(id string) error
}
