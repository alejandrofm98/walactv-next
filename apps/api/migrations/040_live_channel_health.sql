-- Passive per-channel live health used to temporarily hide repeatedly failing channels.
CREATE TABLE source_live_channel_health (
  source_id text NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  channel_id text NOT NULL,
  consecutive_failures integer NOT NULL DEFAULT 0 CHECK (consecutive_failures >= 0),
  last_failure_at timestamptz,
  last_success_at timestamptz,
  last_cause text NOT NULL DEFAULT '',
  hidden_until timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (source_id, channel_id)
);

CREATE INDEX source_live_channel_health_hidden_idx
  ON source_live_channel_health(source_id, hidden_until)
  WHERE hidden_until IS NOT NULL;
