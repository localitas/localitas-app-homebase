package homebase

import (
	"context"
	"fmt"
	"testing"

	"github.com/oklog/ulid/v2"
)

// assertULIDsInCreationOrder fails unless every id is a ULID and the ids,
// listed in the order they were made, are strictly increasing: distinct, and
// sorting them gives creation order.
func assertULIDsInCreationOrder(t *testing.T, kind string, ids []string) {
	t.Helper()
	if len(ids) == 0 {
		t.Fatalf("no %s ids", kind)
	}
	for i, id := range ids {
		if _, err := ulid.ParseStrict(id); err != nil {
			t.Fatalf("%s id %q is not a ULID: %v", kind, id, err)
		}
		if i > 0 && ids[i-1] >= id {
			t.Fatalf("%s ids out of creation order or repeated: %q then %q", kind, ids[i-1], id)
		}
	}
}

// A device ID is a ULID.
func TestNewDeviceID_IsAULID(t *testing.T) {
	id := newDeviceID()
	if _, err := ulid.ParseStrict(id); err != nil {
		t.Errorf("device id %q is not a ULID: %v", id, err)
	}
}

// Device IDs made in a tight loop never repeat and sort in the order they
// were made.
func TestNewDeviceID_UniqueAndInCreationOrder(t *testing.T) {
	ids := make([]string, 10000)
	for i := range ids {
		ids[i] = newDeviceID()
	}
	assertULIDsInCreationOrder(t, "device", ids)
}

// Devices created back to back, directly or through a plugin, get distinct
// ULIDs that sort in the order they were created.
func TestStore_DeviceIDsAreULIDsInCreationOrder(t *testing.T) {
	store := NewStore(migratedDB(t))
	ctx := context.Background()

	var ids []string
	for i := range 50 {
		d, err := store.CreateDevice(ctx, uint64(1000000+i), fmt.Sprintf("Light %d", i), "light", "Kitchen", "Acme", "L1", []string{"OnOff"}, true)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	for i := range 50 {
		d, err := store.UpsertPluginDevice(ctx, "ring", fmt.Sprintf("cam-%d", i), fmt.Sprintf("Camera %d", i), "camera", "Ring", "Stick Up", true)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	assertULIDsInCreationOrder(t, "device", ids)
}

// Upserting a plugin device it already knows keeps its first ULID.
func TestUpsertPluginDevice_KeepsItsFirstULID(t *testing.T) {
	store := NewStore(migratedDB(t))
	ctx := context.Background()
	first, err := store.UpsertPluginDevice(ctx, "ring", "cam-1", "Front Door", "camera", "Ring", "Stick Up", true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.UpsertPluginDevice(ctx, "ring", "cam-1", "Front Door Cam", "camera", "Ring", "Stick Up", false)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID {
		t.Fatalf("device id changed on upsert: %s then %s", first.ID, again.ID)
	}
	assertULIDsInCreationOrder(t, "device", []string{first.ID})
}
