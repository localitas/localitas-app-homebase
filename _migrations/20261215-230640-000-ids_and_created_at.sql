-- Every record has its own internal ID and the moment it was made. A state
-- log entry keeps its ID and was made when it was recorded. HomeKit store
-- entries and plugin credentials stay keyed by key and plugin and gain a
-- ULID beside it; a store entry, which kept no time, was made at the
-- migration. SQLite cannot add a column with a non-constant default, so
-- each table is rebuilt (https://sqlite.org/lang_altertable.html#otheralter)
-- with its indexes.

CREATE TABLE IF NOT EXISTS device_state_log_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    cluster TEXT NOT NULL,
    attribute TEXT NOT NULL,
    value TEXT NOT NULL,
    recorded_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

INSERT INTO device_state_log_new (id, device_id, cluster, attribute, value, recorded_at, created_at)
SELECT id, device_id, cluster, attribute, value, recorded_at, recorded_at
FROM device_state_log;

DROP TABLE device_state_log;

ALTER TABLE device_state_log_new RENAME TO device_state_log;

CREATE INDEX IF NOT EXISTS idx_device_state_log_device ON device_state_log(device_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS hap_store_new (
    id TEXT NOT NULL UNIQUE DEFAULT (gen_ulid()),
    key TEXT PRIMARY KEY,
    value BLOB NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

INSERT INTO hap_store_new (id, key, value, created_at)
SELECT gen_ulid(), key, value, unixepoch()
FROM hap_store;

DROP TABLE hap_store;

ALTER TABLE hap_store_new RENAME TO hap_store;

CREATE TABLE IF NOT EXISTS plugin_credentials_new (
    id TEXT NOT NULL UNIQUE DEFAULT (gen_ulid()),
    plugin_name TEXT PRIMARY KEY,
    vault_public_id TEXT NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL
);

INSERT INTO plugin_credentials_new (id, plugin_name, vault_public_id, created_at, updated_at)
SELECT gen_ulid(), plugin_name, vault_public_id, created_at, updated_at
FROM plugin_credentials;

DROP TABLE plugin_credentials;

ALTER TABLE plugin_credentials_new RENAME TO plugin_credentials;
