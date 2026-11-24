-- Ties a pending subscription to the gateway checkout session that created
-- it, so "checkout completed" activates exactly the subscription that was
-- paid for (a user may open more than one checkout).

ALTER TABLE subscriptions ADD COLUMN gateway_checkout_session_id VARCHAR(255);

CREATE INDEX idx_subscriptions_checkout_session
    ON subscriptions(gateway_name, gateway_checkout_session_id)
    WHERE gateway_checkout_session_id IS NOT NULL;

COMMENT ON COLUMN subscriptions.gateway_checkout_session_id IS 'Sessao de checkout do gateway que originou a assinatura';
