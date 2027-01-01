-- Persist a series-level watched decision alongside movie and episode states.
ALTER TABLE library_item_state
  DROP CONSTRAINT IF EXISTS library_item_state_kind_check;
ALTER TABLE library_item_state
  ADD CONSTRAINT library_item_state_kind_check CHECK (kind IN ('movie','episode','series'));
