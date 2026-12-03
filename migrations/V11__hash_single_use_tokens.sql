-- Email confirmation and password reset tokens are stored as the hex
-- SHA-256 digest of the raw token, like refresh tokens already are. Whoever
-- reads the database (a backup, a replica, a trace) must not get usable
-- tokens. Pending tokens keep working: their digest is computed here.

ALTER TABLE email_verification_tokens ADD COLUMN token_hash CHAR(64);
UPDATE email_verification_tokens SET token_hash = encode(sha256(convert_to(token, 'UTF8')), 'hex');
ALTER TABLE email_verification_tokens ALTER COLUMN token_hash SET NOT NULL;
ALTER TABLE email_verification_tokens ADD CONSTRAINT uq_email_verification_tokens_token_hash UNIQUE (token_hash);
-- Dropping the column also drops its UNIQUE constraint and idx_email_verification_tokens_token.
ALTER TABLE email_verification_tokens DROP COLUMN token;

ALTER TABLE password_reset_tokens ADD COLUMN token_hash CHAR(64);
UPDATE password_reset_tokens SET token_hash = encode(sha256(convert_to(token, 'UTF8')), 'hex');
ALTER TABLE password_reset_tokens ALTER COLUMN token_hash SET NOT NULL;
ALTER TABLE password_reset_tokens ADD CONSTRAINT uq_password_reset_tokens_token_hash UNIQUE (token_hash);
ALTER TABLE password_reset_tokens DROP COLUMN token;

-- Pending tokens of a user are looked up to be invalidated together.
CREATE INDEX idx_password_reset_tokens_user_pending ON password_reset_tokens(user_id) WHERE used = FALSE;
CREATE INDEX idx_email_verification_tokens_user_pending ON email_verification_tokens(user_id) WHERE used = FALSE;

COMMENT ON COLUMN email_verification_tokens.token_hash IS 'SHA-256 (hex) do token enviado por email; o token bruto nunca e gravado';
COMMENT ON COLUMN password_reset_tokens.token_hash IS 'SHA-256 (hex) do token enviado por email; o token bruto nunca e gravado';
