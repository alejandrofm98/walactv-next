-- Preserve efficient per-kind ordering so a large movie backlog cannot starve
-- series and their episodes. This does not alter the existing queue or 008.
CREATE INDEX source_automatic_identity_kind_pending_idx
  ON source_automatic_identity_queue(kind,next_attempt_at,source_id,item_id)
  WHERE state='pending';
CREATE INDEX source_automatic_identity_kind_refresh_idx
  ON source_automatic_identity_queue(kind,next_attempt_at,source_id,item_id)
  WHERE state='complete';
