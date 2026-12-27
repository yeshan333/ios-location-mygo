// Package keychain defines the two persisted account names and the storage contract shared by their owners.
package keychain

import "github.com/egoist/mygo"

const (
	MapTiler = "maptiler-api-key"
	Billing  = "billing-address-v1"
	MaxSize  = mygo.MaxSecretSize
)

// ErrNotFound is the only lookup error callers can treat as an empty record.
var ErrNotFound = mygo.ErrSecretNotFound

// Store accepts app-scoped accounts. Implementations must not log values.
type Store interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
	Delete(string) error
}

// System keeps the original app-scoped service and MyGo's default access policy.
func System() Store { return systemStore{mygo.Secrets} }

type systemStore struct{ mygo.SecretsModule }

func (s systemStore) Set(account string, data []byte) error {
	return s.SecretsModule.Set(account, data)
}
