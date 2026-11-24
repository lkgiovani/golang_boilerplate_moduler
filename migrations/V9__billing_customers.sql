-- The gateway customer of a user is billing data: it belongs to the plans
-- module, not to the users table. One customer per (user, gateway).

CREATE TABLE billing_customers (
    id                  BIGSERIAL PRIMARY KEY,
    user_id             BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    gateway_name        VARCHAR(32)  NOT NULL,
    gateway_customer_id VARCHAR(255) NOT NULL,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_billing_customers_user_gateway UNIQUE (user_id, gateway_name),
    CONSTRAINT uq_billing_customers_gateway_ref  UNIQUE (gateway_name, gateway_customer_id)
);

INSERT INTO billing_customers (user_id, gateway_name, gateway_customer_id)
SELECT id, gateway_name, gateway_customer_id
FROM users
WHERE gateway_customer_id IS NOT NULL AND gateway_name IS NOT NULL;

ALTER TABLE users DROP COLUMN gateway_customer_id;
ALTER TABLE users DROP COLUMN gateway_name;

COMMENT ON TABLE billing_customers IS 'Customer de cada usuario em cada gateway de pagamento (reutilizado entre checkouts)';
