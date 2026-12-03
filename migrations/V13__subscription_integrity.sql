-- 1. Event ordering. Gateways deliver webhooks at least once and in no
--    particular order. The creation time of the last event applied lets
--    an older event be recognized and skipped (an old "active" must not
--    undo a later cancellation).
ALTER TABLE subscriptions ADD COLUMN last_event_at TIMESTAMPTZ;
COMMENT ON COLUMN subscriptions.last_event_at IS 'Data de criacao (no gateway) do ultimo evento aplicado';

-- 2. One live subscription and one pending checkout per user. The
--    application checks both before creating a checkout; these indexes
--    close the race between two concurrent requests.
--
--    Older duplicate checkouts are closed first, keeping the newest.
UPDATE subscriptions s
SET status = 'expired', updated_at = NOW()
WHERE s.status = 'incomplete'
  AND EXISTS (
      SELECT 1 FROM subscriptions newer
      WHERE newer.user_id = s.user_id
        AND newer.status = 'incomplete'
        AND (newer.created_at, newer.id) > (s.created_at, s.id)
  );

CREATE UNIQUE INDEX uq_subscriptions_user_pending
    ON subscriptions(user_id)
    WHERE status = 'incomplete';

-- If a user already holds two live subscriptions this index fails: the
-- duplicates must be resolved by hand (cancel one at the gateway too).
CREATE UNIQUE INDEX uq_subscriptions_user_live
    ON subscriptions(user_id)
    WHERE status IN ('active', 'trialing', 'past_due');
