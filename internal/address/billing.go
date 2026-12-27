package address

import (
	"encoding/json"
	"errors"

	"github.com/yeshan333/ios-location-mygo/internal/keychain"
)

var errStorage = errors.New("billing address unavailable")

// ReadBilling distinguishes an absent entry from one that must not be overwritten.
func ReadBilling(store keychain.Store) (Fields, bool, error) {
	if store == nil {
		return Fields{}, false, errStorage
	}
	data, err := store.Get(keychain.Billing)
	if errors.Is(err, keychain.ErrNotFound) {
		return Fields{}, false, nil
	}
	var fields Fields
	if err != nil || json.Unmarshal(data, &fields) != nil || fields.Full() == "" {
		return Fields{}, false, errStorage
	}
	fields.SetCountryCode()
	return fields, true, nil
}

// SaveBilling persists the six editable fields only. Coordinates, query
// history and geocoder metadata are not part of the storage contract.
func SaveBilling(store keychain.Store, fields Fields) error {
	if store == nil || fields.Full() == "" {
		return errStorage
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return store.Set(keychain.Billing, data)
}

func RemoveBilling(store keychain.Store) error {
	if store == nil {
		return errStorage
	}
	err := store.Delete(keychain.Billing)
	if errors.Is(err, keychain.ErrNotFound) {
		return nil
	}
	return err
}
