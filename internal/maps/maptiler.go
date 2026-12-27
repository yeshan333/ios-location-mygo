package maps

import (
	"errors"
	"strings"
	"unicode"

	"github.com/yeshan333/ios-location-mygo/internal/keychain"
)

const (
	mapTilerAPI = "https://api.maptiler.com"
)

func (n *Network) mapTilerKey() string {
	if v := n.key.Load(); v != nil {
		return *v
	}
	return ""
}

func (n *Network) LoadMapKey() error {
	if n.secrets == nil {
		return ErrKeychain
	}
	data, err := n.secrets.Get(keychain.MapTiler)
	if errors.Is(err, keychain.ErrNotFound) {
		n.key.Store(nil)
		return nil
	}
	if err != nil {
		return ErrKeychain
	}
	key := string(data)
	n.key.Store(&key)
	return nil
}

// Changes are visible to workers only after the OS has committed the edit.
// An empty draft is never sent here unless the user explicitly chose Remove.
func (n *Network) SaveMapKey(input string, remove bool) error {
	if n.secrets == nil {
		return ErrKeychain
	}
	if remove {
		if err := n.secrets.Delete(keychain.MapTiler); err != nil && !errors.Is(err, keychain.ErrNotFound) {
			return ErrKeychain
		}
		n.key.Store(nil)
		return nil
	}
	key := strings.TrimSpace(input)
	if key == "" || len(key) > keychain.MaxSize || strings.ContainsAny(key, "?&#/:") ||
		strings.IndexFunc(key, unicode.IsSpace) >= 0 || strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return errInvalidKey
	}
	if n.secrets.Set(keychain.MapTiler, []byte(key)) != nil {
		return ErrKeychain
	}
	n.key.Store(&key)
	return nil
}
