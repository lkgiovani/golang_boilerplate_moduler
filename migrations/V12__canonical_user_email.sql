-- Emails are stored in canonical form (trimmed, lower case) so that
-- "Ana@x.com" and "ana@x.com" are one account. The application normalizes
-- every write and lookup; the index below makes the database refuse a
-- second spelling of an existing address even from a direct insert.
--
-- If two accounts already differ only by case, this migration fails on the
-- UPDATE (users.email is UNIQUE). Merge or rename them by hand, then rerun.

UPDATE users SET email = lower(btrim(email)) WHERE email <> lower(btrim(email));

CREATE UNIQUE INDEX uq_users_email_canonical ON users (lower(email));
ALTER TABLE users ADD CONSTRAINT chk_users_email_canonical CHECK (email = lower(btrim(email)));
