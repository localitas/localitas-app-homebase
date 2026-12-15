package homebase

import (
	"slices"
	"testing"
	"time"
)

const idsCreatedAtMigration = "20261215-230640-000"

// State log entries, HomeKit store entries and plugin credentials stored
// before the migration keep everything they had; each gets an ID and the
// moment it was made: its own time where it has one, else the migration's.
func TestIDsCreatedAtMigration_KeepsRowsAndStampsThem(t *testing.T) {
	db := openCoreSQLite(t)
	migrateBetween(t, db, "", idsCreatedAtMigration)
	for _, q := range []string{
		`INSERT INTO devices (id, node_id, name, created_at, updated_at) VALUES ('dev-1', 1, 'Lamp', 1, 1)`,
		`INSERT INTO device_state_log (device_id, cluster, attribute, value, recorded_at) VALUES ('dev-1', 'OnOff', 'on', 'true', 1700000001)`,
		`INSERT INTO hap_store (key, value) VALUES ('ios-1.pairing', x'0102')`,
		`INSERT INTO plugin_credentials (plugin_name, vault_public_id, created_at, updated_at) VALUES ('ring', 'vault-1', 1700000002, 1700000003)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	data := map[string]string{
		"device_state_log":   `SELECT id, device_id, cluster, attribute, value, recorded_at FROM device_state_log ORDER BY id`,
		"hap_store":          `SELECT key, hex(value) FROM hap_store ORDER BY key`,
		"plugin_credentials": `SELECT plugin_name, vault_public_id, created_at, updated_at FROM plugin_credentials ORDER BY plugin_name`,
	}
	before := map[string][]string{}
	for table, q := range data {
		before[table] = rowsOf(t, db, q)
	}

	start := time.Now().UTC().Unix()
	migrateBetween(t, db, idsCreatedAtMigration, "")
	end := time.Now().UTC().Unix()

	for table, q := range data {
		if after := rowsOf(t, db, q); !slices.Equal(before[table], after) {
			t.Errorf("%s changed: %v, were %v", table, after, before[table])
		}
	}
	if got := rowsOf(t, db, `SELECT id, created_at FROM device_state_log`); !slices.Equal(got, []string{"1|1700000001"}) {
		t.Fatalf("state log after the migration: %v", got)
	}
	pairing := stamps(t, db, "hap_store", "key")["ios-1.pairing"]
	requireULID(t, "hap_store ios-1.pairing", pairing.id)
	if pairing.createdAt < start || pairing.createdAt > end {
		t.Fatalf("a HomeKit entry with no time of its own made at %d, want the migration's %d..%d", pairing.createdAt, start, end)
	}
	requireStamps(t, db, "plugin_credentials", "plugin_name", map[string]int64{"ring": 1700000002})

	before2 := time.Now().UTC().Unix()
	if _, err := db.Exec(`INSERT INTO device_state_log (device_id, cluster, attribute, value, recorded_at) VALUES ('dev-1', 'OnOff', 'on', 'false', 1)`); err != nil {
		t.Fatal(err)
	}
	var made int64
	if err := db.QueryRow(`SELECT created_at FROM device_state_log WHERE id = 2`).Scan(&made); err != nil || made < before2 || made > time.Now().UTC().Unix() {
		t.Fatalf("a state log entry logged after the migration made at %d %v", made, err)
	}
	requireNewRowStamped(t, db, "hap_store", "key", "keypair", `INSERT INTO hap_store (key, value) VALUES ('keypair', x'03')`)
	requireNewRowStamped(t, db, "plugin_credentials", "plugin_name", "hue", `INSERT INTO plugin_credentials (plugin_name, vault_public_id, updated_at) VALUES ('hue', 'vault-2', 1)`)
}
