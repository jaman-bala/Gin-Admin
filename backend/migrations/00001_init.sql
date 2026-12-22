-- +goose Up

-- Trigram operator classes back ILIKE '%...%' search on the admin user list.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Time-ordered UUIDv7 primary keys: new rows land at the end of the B-tree
-- index instead of random pages (better locality than v4). Built only on the
-- built-in gen_random_uuid(), so no extension is required.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION uuid_generate_v7() RETURNS uuid AS $$
DECLARE
  unix_ts_ms bytea;
  uuid_bytes bytea;
BEGIN
  unix_ts_ms = substring(int8send(floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint) from 3);
  uuid_bytes = uuid_send(gen_random_uuid());
  uuid_bytes = overlay(uuid_bytes placing unix_ts_ms from 1 for 6);
  uuid_bytes = set_byte(uuid_bytes, 6, (b'0111' || get_byte(uuid_bytes, 6)::bit(4))::bit(8)::int);
  return encode(uuid_bytes, 'hex')::uuid;
END
$$ LANGUAGE PLPGSQL VOLATILE;
-- +goose StatementEnd

-- Name and photo columns are NOT NULL: the Go entity scans them into plain
-- strings, and a NULL would make the scan fail.
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    first_name VARCHAR(255) NOT NULL DEFAULT '',
    last_name VARCHAR(255) NOT NULL DEFAULT '',
    middle_name VARCHAR(255) NOT NULL DEFAULT '',
    phone VARCHAR(255) NOT NULL,
    password VARCHAR(255) NOT NULL,
    role VARCHAR(50) NOT NULL DEFAULT 'user',
    photo TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP WITH TIME ZONE,
    telegram TEXT NOT NULL DEFAULT '',
    -- Optimistic locking: bumped on every UPDATE and checked in the WHERE
    -- clause, so a write against a stale version fails instead of silently
    -- overwriting a concurrent admin's change.
    version INTEGER NOT NULL DEFAULT 1
);

-- Allow re-registering a phone that belongs to a soft-deleted account:
-- uniqueness applies to live rows only (hence no table-level UNIQUE).
CREATE UNIQUE INDEX ux_users_phone_active ON users (phone) WHERE deleted_at IS NULL;

-- The default admin user listing does
-- `WHERE deleted_at IS NULL ORDER BY created_at DESC`.
CREATE INDEX ix_users_live_created_at ON users (created_at DESC) WHERE deleted_at IS NULL;

-- Trigram indexes to back ILIKE '%...%' search on the admin user list.
CREATE INDEX ix_users_first_name_trgm ON users USING gin (first_name gin_trgm_ops);
CREATE INDEX ix_users_last_name_trgm  ON users USING gin (last_name gin_trgm_ops);
CREATE INDEX ix_users_phone_trgm      ON users USING gin (phone gin_trgm_ops);

-- user_id is NULL for anonymous requests (login/refresh/logout).
CREATE TABLE audit_logs (
    id SERIAL PRIMARY KEY,
    user_id UUID,
    action VARCHAR(255) NOT NULL,
    entity VARCHAR(255) NOT NULL,
    entity_id UUID,
    client_ip VARCHAR(255) DEFAULT '',
    user_agent VARCHAR(255) DEFAULT '',
    data TEXT DEFAULT '',
    status INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Referential integrity for user_id; ON DELETE SET NULL keeps audit
    -- history intact even if a user row is ever hard-deleted (the app itself
    -- only soft-deletes via users.deleted_at).
    CONSTRAINT fk_audit_logs_user_id
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE SET NULL
);

-- Audit log access patterns: newest-first listing and entity/user filters.
CREATE INDEX ix_audit_logs_created_at ON audit_logs (created_at DESC);
CREATE INDEX ix_audit_logs_entity_id  ON audit_logs (entity_id);
CREATE INDEX ix_audit_logs_user_id    ON audit_logs (user_id);

-- +goose Down
-- pg_trgm is left installed: other objects in the database may use it.
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS users;

-- +goose StatementBegin
DROP FUNCTION IF EXISTS uuid_generate_v7();
-- +goose StatementEnd
