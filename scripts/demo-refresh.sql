-- Keeps the sample data "current" on the hosted demo.
--
-- The demo is seeded once. Without this, "arrived today" and "scheduled tomorrow" turn
-- into last week after a few days. This script runs on every start of the demo server.
-- It remembers the day the data was last aligned (demo_clock) and, when days have passed,
-- moves every referral-related date forward by that many days, so each case keeps the same
-- age and each appointment keeps the same distance from today. Accounts, sessions and
-- hospitals are not touched. Safe to run repeatedly.

CREATE TABLE IF NOT EXISTS demo_clock (
  id     integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  anchor date    NOT NULL
);
INSERT INTO demo_clock (anchor) VALUES (CURRENT_DATE) ON CONFLICT (id) DO NOTHING;

DO $$
DECLARE
  d integer;
  big constant integer := 100000;  -- two-step move for columns with a unique index on the date
BEGIN
  SELECT CURRENT_DATE - anchor INTO d FROM demo_clock WHERE id = 1;
  IF d IS NULL OR d <= 0 THEN
    RETURN;
  END IF;

  UPDATE referrals SET created_at = created_at + d * interval '1 day',
                       updated_at = updated_at + d * interval '1 day',
                       archived_at = archived_at + d * interval '1 day';
  UPDATE referral_status_histories SET changed_at = changed_at + d * interval '1 day';

  -- (referral_id, appointment_date) is unique, so move the dates away first and back after.
  UPDATE triage_queues SET appointment_date = appointment_date + (big + d);
  UPDATE triage_queues SET appointment_date = appointment_date - big,
                           assigned_at = assigned_at + d * interval '1 day',
                           arrived_at = arrived_at + d * interval '1 day',
                           doctor_assigned_at = doctor_assigned_at + d * interval '1 day';

  UPDATE daily_schedules SET schedule_date = schedule_date + (big + d);
  UPDATE daily_schedules SET schedule_date = schedule_date - big;
  UPDATE capacity_overrides SET target_date = target_date + (big + d);
  UPDATE capacity_overrides SET target_date = target_date - big;

  UPDATE audit_logs SET "timestamp" = "timestamp" + d * interval '1 day';
  UPDATE notifications SET created_at = created_at + d * interval '1 day',
                           sent_at = sent_at + d * interval '1 day';
  UPDATE in_app_notifications SET created_at = created_at + d * interval '1 day';
  UPDATE chat_messages SET created_at = created_at + d * interval '1 day';
  UPDATE conversations SET created_at = created_at + d * interval '1 day',
                           updated_at = updated_at + d * interval '1 day',
                           last_message_at = last_message_at + d * interval '1 day';
  UPDATE conversation_participants SET joined_at = joined_at + d * interval '1 day',
                                       last_read_at = last_read_at + d * interval '1 day';
  UPDATE clinical_updates SET created_at = created_at + d * interval '1 day';
  UPDATE referral_outcomes SET recorded_at = recorded_at + d * interval '1 day';
  UPDATE referral_redirections SET created_at = created_at + d * interval '1 day',
                                   updated_at = updated_at + d * interval '1 day';
  UPDATE referral_accesses SET granted_at = granted_at + d * interval '1 day';
  UPDATE ml_predictions SET predicted_at = predicted_at + d * interval '1 day';
  UPDATE vitals SET recorded_at = recorded_at + d * interval '1 day';
  UPDATE referral_emergency_details SET admitted_at = admitted_at + d * interval '1 day';
  UPDATE attachments SET uploaded_at = uploaded_at + d * interval '1 day';

  UPDATE demo_clock SET anchor = CURRENT_DATE WHERE id = 1;
END $$;
