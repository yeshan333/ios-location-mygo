package main

import (
	"errors"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
)

const (
	mapTilerAccount = "maptiler-api-key"
	mapTilerAPI     = "https://api.maptiler.com"
)

type credentialStore interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
	Delete(string) error
}

func (n *mapNetwork) mapTilerKey() string {
	if v := n.key.Load(); v != nil {
		return *v
	}
	return ""
}

func (n *mapNetwork) loadMapKey() error {
	data, err := n.secrets.Get(mapTilerAccount)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		n.key.Store(nil)
		return nil
	}
	if err != nil {
		return errKeychain
	}
	key := string(data)
	n.key.Store(&key)
	return nil
}

// Changes are visible to workers only after the OS has committed the edit.
// An empty draft is never sent here unless the user explicitly chose Remove.
func (n *mapNetwork) saveMapKey(input string, remove bool) error {
	if remove {
		if err := n.secrets.Delete(mapTilerAccount); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
			return errKeychain
		}
		n.key.Store(nil)
		return nil
	}
	key := strings.TrimSpace(input)
	if key == "" || len(key) > mygo.MaxSecretSize || strings.ContainsAny(key, "?&#/:") ||
		strings.IndexFunc(key, unicode.IsSpace) >= 0 || strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return errInvalidKey
	}
	if n.secrets.Set(mapTilerAccount, []byte(key)) != nil {
		return errKeychain
	}
	n.key.Store(&key)
	return nil
}
