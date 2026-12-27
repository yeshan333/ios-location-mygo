package testutil

import (
	"errors"

	"github.com/yeshan333/ios-location-mygo/internal/keychain"
)

// Keychain is an in-memory store for tests. Read and write access can
// fail independently, as when an app cannot unlock an existing record.
type Keychain struct {
	Entries             map[string]string
	DenyRead, DenyWrite bool
}

func (s *Keychain) Get(account string) ([]byte, error) {
	if s.DenyRead {
		return nil, errors.New("read denied")
	}
	value, ok := s.Entries[account]
	if !ok {
		return nil, keychain.ErrNotFound
	}
	return []byte(value), nil
}

func (s *Keychain) Set(account string, data []byte) error {
	if s.DenyWrite {
		return errors.New("write denied")
	}
	if s.Entries == nil {
		s.Entries = make(map[string]string)
	}
	s.Entries[account] = string(data)
	return nil
}

func (s *Keychain) Delete(account string) error {
	if s.DenyWrite {
		return errors.New("delete denied")
	}
	if _, ok := s.Entries[account]; !ok {
		return keychain.ErrNotFound
	}
	delete(s.Entries, account)
	return nil
}
