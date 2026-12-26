-- External XMLTV program guide. The source catalog keeps the provider's
-- epg_channel_id only for live items; external feeds are stored normalized by
-- canonical channel key so matching never depends on exact punctuation/case.
CREATE TABLE source_live_epg_ids (
  source_id text NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
  generation bigint NOT NULL,
  channel_id text NOT NULL,
  epg_channel_id text NOT NULL,
  PRIMARY KEY (source_id, generation, channel_id)
);
CREATE INDEX source_live_epg_ids_epg_idx ON source_live_epg_ids(epg_channel_id);

CREATE TABLE external_epg_feeds (
  feed_key text PRIMARY KEY,
  attempted_at timestamptz NOT NULL,
  succeeded_at timestamptz,
  error_code text NOT NULL DEFAULT '',
  channel_count integer NOT NULL DEFAULT 0,
  program_count integer NOT NULL DEFAULT 0,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE external_epg_programs (
  feed_key text NOT NULL REFERENCES external_epg_feeds(feed_key) ON DELETE CASCADE,
  channel_key text NOT NULL,
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  title text NOT NULL,
  PRIMARY KEY (feed_key, channel_key, starts_at, ends_at),
  CHECK (ends_at > starts_at)
);
CREATE INDEX external_epg_programs_lookup_idx
  ON external_epg_programs(channel_key, starts_at, ends_at);
