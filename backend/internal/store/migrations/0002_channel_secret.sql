-- Notification channels gained encrypted per-channel config and a single
-- encrypted secret field (webhook URL, bot token, or SMTP password).
ALTER TABLE notification_channels ADD COLUMN IF NOT EXISTS config jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE notification_channels ADD COLUMN IF NOT EXISTS secret text;
