-- Time zones are stored by IANA name, so daylight saving needs no user action.
-- Existing offsets are not converted: every learner restarts on Asia/Taipei, the
-- zone the old 480-minute default stood for, and can pick another in settings.
ALTER TABLE reminder_settings ADD COLUMN timezone TEXT NOT NULL DEFAULT 'Asia/Taipei';
ALTER TABLE reminder_settings DROP COLUMN utc_offset_minutes;
ALTER TABLE daily_plan_settings ADD COLUMN timezone TEXT NOT NULL DEFAULT 'Asia/Taipei';
ALTER TABLE daily_plan_settings DROP COLUMN utc_offset_minutes;
