-- Spreads the demo referrals over the past couple of weeks.
--
-- cmd/demoseed creates every sample referral within about a minute, so without
-- this every case reads "referred today", trend charts show a single bar and the
-- time to completion is zero. Run once, right after demoseed, on the demo
-- database only.
--
-- Each referral is moved back by an offset that fits how far it got (drafts are
-- recent, finished cases are older). Its history moves back by a decreasing share
-- of that offset, so the steps keep their order: created first, then the liaison
-- review, then the hospital's decision, then scheduling. Appointment dates and
-- arrivals are left alone; they stay today or in the coming days.

BEGIN;

CREATE TEMP TABLE demo_offsets ON COMMIT DROP AS
SELECT
  r.id,
  make_interval(secs => (
    CASE r.status::text
      WHEN 'DRAFT' THEN 0.2
      WHEN 'SUBMITTED' THEN 0.6
      WHEN 'UNDER_LIAISON_REVIEW' THEN 1.1
      WHEN 'NEED_REVISION' THEN 2.4
      WHEN 'REJECTED_BY_LIAISON' THEN 4.5
      WHEN 'FORWARDED' THEN 1.6
      WHEN 'UNDER_SPECIALIST_REVIEW' THEN 2.2
      WHEN 'ACCEPTED' THEN 1.3
      WHEN 'REJECTED_BY_SPECIALIST' THEN 6.5
      WHEN 'REDIRECTED' THEN 3.8
      WHEN 'SCHEDULED' THEN 3.0
      WHEN 'COMPLETED' THEN 5.2
      ELSE 2.0
    END
    -- A little variety so cases in the same state do not line up exactly.
    + (row_number() OVER (ORDER BY r.created_at) % 4) * 0.7
  ) * 86400) AS back
FROM referrals r
WHERE r.deleted_at IS NULL;

-- Share of the offset each kind of step moves back by (1 = as far as the referral itself).
CREATE TEMP TABLE demo_weights (status text PRIMARY KEY, w numeric) ON COMMIT DROP;
INSERT INTO demo_weights VALUES
  ('DRAFT', 1.0), ('SUBMITTED', 1.0),
  ('UNDER_LIAISON_REVIEW', 0.95),
  ('NEED_REVISION', 0.8), ('REJECTED_BY_LIAISON', 0.8),
  ('FORWARDED', 0.75),
  ('UNDER_SPECIALIST_REVIEW', 0.6),
  ('ACCEPTED', 0.45), ('REJECTED_BY_SPECIALIST', 0.45), ('REDIRECTED', 0.45),
  ('SCHEDULED', 0.3);

UPDATE referral_status_histories h
SET changed_at = h.changed_at - o.back * w.w
FROM demo_offsets o, demo_weights w
WHERE h.referral_id = o.id AND w.status = h.to_status;

UPDATE referrals r
SET created_at = r.created_at - o.back,
    updated_at = r.updated_at - o.back * COALESCE((SELECT w.w FROM demo_weights w WHERE w.status = r.status::text), 0)
FROM demo_offsets o
WHERE r.id = o.id;

-- Queue entries start when the hospital accepted the referral.
UPDATE triage_queues q
SET assigned_at = q.assigned_at - o.back * 0.45
FROM demo_offsets o
WHERE q.referral_id = o.id;

-- The activity log and the SMS/in-app notices belong to the same referrals, so they move back too.
-- Without this the activity log shows "referral created" minutes ago for a referral that
-- the list says is two weeks old.
UPDATE audit_logs a
SET "timestamp" = a."timestamp" - o.back * 0.75
FROM demo_offsets o
WHERE a.referral_id = o.id;

UPDATE notifications n
SET created_at = n.created_at - o.back * 0.75,
    sent_at = n.sent_at - o.back * 0.75
FROM demo_offsets o
WHERE n.referral_id = o.id;

COMMIT;
