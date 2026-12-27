package address

import (
	"testing"

	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

func TestReadExistingBillingRecordAndDistinguishDeniedAccess(t *testing.T) {
	// Keep the account and serialized fields independent of production
	// constants so changes cannot silently abandon existing records.
	const record = `{"Street":"1 Example Ave","Unit":"Unit B","City":"Boston","State":"Massachusetts","Postal":"02108","Country":"United States"}`
	store := &testutil.Keychain{Entries: map[string]string{"billing-address-v1": record}}
	fields, found, err := ReadBilling(store)
	if err != nil || !found || fields.Full() != "1 Example Ave\nUnit B\nBoston, MA 02108\nUnited States" {
		t.Fatalf("legacy read: %+v, found=%v, err=%v", fields, found, err)
	}
	store.DenyRead = true
	if _, found, err := ReadBilling(store); err == nil || found {
		t.Fatal("access denied must not look like an empty keychain")
	}
	store.DenyRead = false
	store.DenyWrite = true
	if err := RemoveBilling(store); err == nil || store.Entries["billing-address-v1"] != record {
		t.Fatal("failed removal lost the saved entry")
	}
	store.DenyWrite = false
	if err := RemoveBilling(store); err != nil {
		t.Fatal(err)
	}
	if err := RemoveBilling(store); err != nil {
		t.Fatal("removing an absent record should be harmless", err)
	}
	if _, found, err := ReadBilling(store); err != nil || found {
		t.Fatalf("missing record: found=%v err=%v", found, err)
	}
}
