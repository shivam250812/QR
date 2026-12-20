-- 002_messaging_seq.sql: fixes found when reviewing 001.
--
-- 1. Messages get a per-conversation sequence number (seq) for polling.
--    Polling by the global messages.id can lose messages: ids are handed out
--    at INSERT, but rows become visible at COMMIT, so a lower id can commit
--    after a higher one and a client polling "id > last_id" skips it for good.
--    seq is assigned by
--      UPDATE conversations SET last_seq = last_seq + 1, last_activity_at = now()
--      WHERE id = $1 RETURNING last_seq
--    in the same transaction as the INSERT. That UPDATE locks the conversation
--    row, so writers to one conversation take turns and seq values commit in
--    order. Clients poll with "seq > $last ORDER BY seq".
--    messages.id stays as the internal primary key and is never sent to clients:
--    a global counter would show how busy every other conversation is.
--
-- 2. conversations.last_activity_at, so Handler lists sort by recent activity
--    instead of creation time (less timing signal about new users).
--
-- 3. Extra integrity checks on invite_tokens and complaint_events.

-- ---------------------------------------------------------------- conversations
ALTER TABLE conversations
  ADD COLUMN last_seq         BIGINT      NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
  ADD COLUMN last_activity_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE INDEX conversations_last_activity_idx ON conversations (last_activity_at DESC);

-- ---------------------------------------------------------------- messages
-- No DEFAULT: the application must always assign seq from conversations.last_seq.
-- Adding a NOT NULL column without a default only works while the table is
-- empty, which it is at this point; on a non-empty table this migration fails
-- and rolls back as a whole instead of half-applying.
ALTER TABLE messages
  ADD COLUMN seq BIGINT NOT NULL CHECK (seq >= 1);

ALTER TABLE messages
  ADD CONSTRAINT messages_conversation_seq_key UNIQUE (conversation_id, seq);

-- The unique index on (conversation_id, seq) now serves the polling query.
DROP INDEX messages_conversation_id_idx;

-- ---------------------------------------------------------------- invite tokens
-- The registration UPDATE already refuses to go past max_uses; this is a
-- second guard at the database level in case a future code path forgets to.
ALTER TABLE invite_tokens
  ADD CONSTRAINT invite_tokens_use_count_within_max
  CHECK (max_uses IS NULL OR use_count <= max_uses);

-- ---------------------------------------------------------------- complaint events
-- A status change must say from what and to what, and actually change it.
ALTER TABLE complaint_events
  ADD CONSTRAINT complaint_events_status_change_complete
  CHECK (type <> 'status_change'
         OR (from_status IS NOT NULL AND to_status IS NOT NULL AND from_status <> to_status));

-- A note event must carry a note.
ALTER TABLE complaint_events
  ADD CONSTRAINT complaint_events_note_present
  CHECK (type <> 'note' OR (note IS NOT NULL AND length(note) >= 1));

-- Status values in events must be real complaint statuses.
ALTER TABLE complaint_events
  ADD CONSTRAINT complaint_events_status_values
  CHECK (
    (from_status IS NULL OR from_status IN ('submitted', 'under_review', 'inquiry',
                                            'conciliation', 'resolved', 'closed', 'withdrawn'))
    AND
    (to_status IS NULL OR to_status IN ('submitted', 'under_review', 'inquiry',
                                        'conciliation', 'resolved', 'closed', 'withdrawn'))
  );
