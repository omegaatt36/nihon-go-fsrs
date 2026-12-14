-- The daily minutes only ever lowered the new-item limit as reviews piled up,
-- starving new learning during a backlog. The new-item limit now stands alone.
ALTER TABLE daily_plan_settings DROP COLUMN minutes;
