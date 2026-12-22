-- +goose Up

-- Login by email or phone. Both columns stay NOT NULL with '' meaning "not
-- set": the Go entity scans them into plain strings, and a NULL would make
-- the scan fail. Existing rows get email = '' and keep their phone.
ALTER TABLE users ADD COLUMN email VARCHAR(254) NOT NULL DEFAULT '';
ALTER TABLE users ALTER COLUMN phone SET DEFAULT '';

-- Every account needs at least one identifier to log in with.
ALTER TABLE users ADD CONSTRAINT ck_users_contact_present CHECK (phone <> '' OR email <> '');

-- The application stores emails lower-cased; this stops any other writer
-- (a manual INSERT, a future script) from creating a case-variant duplicate
-- that the unique index below would not catch.
ALTER TABLE users ADD CONSTRAINT ck_users_email_lower CHECK (email = lower(email));

-- Uniqueness applies to live rows that actually have the identifier: many
-- accounts may have no phone (or no email), and a soft-deleted account's
-- phone or email may be reused.
DROP INDEX ux_users_phone_active;
CREATE UNIQUE INDEX ux_users_phone_active ON users (phone) WHERE deleted_at IS NULL AND phone <> '';
CREATE UNIQUE INDEX ux_users_email_active ON users (email) WHERE deleted_at IS NULL AND email <> '';

-- Backs email ILIKE '%...%' in the admin user list search (pg_trgm is
-- installed by 00001).
CREATE INDEX ix_users_email_trgm ON users USING gin (email gin_trgm_ops);

-- +goose Down
-- Restores the 00001 schema exactly. It may FAIL when email-only accounts
-- exist: two or more live rows with phone = '' violate the recreated phone
-- index (a single one passes, but that account can no longer log in, since
-- 00001 code logs in by phone only). Give such accounts a phone or delete
-- them by hand first; this migration deliberately does not delete data.
DROP INDEX IF EXISTS ix_users_email_trgm;
DROP INDEX IF EXISTS ux_users_email_active;
DROP INDEX IF EXISTS ux_users_phone_active;
CREATE UNIQUE INDEX ux_users_phone_active ON users (phone) WHERE deleted_at IS NULL;
ALTER TABLE users DROP CONSTRAINT IF EXISTS ck_users_email_lower;
ALTER TABLE users DROP CONSTRAINT IF EXISTS ck_users_contact_present;
ALTER TABLE users ALTER COLUMN phone DROP DEFAULT;
ALTER TABLE users DROP COLUMN IF EXISTS email;
