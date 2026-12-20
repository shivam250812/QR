-- 001_init.sql: initial schema for Ungender.
--
-- ON DELETE policy:
--   * References to users use RESTRICT. Complaints, events and messages are legal
--     records under PoSH, so a user row must never disappear while they exist.
--     Accounts are deactivated (is_active = false), never hard-deleted.
--   * Rows that only mean something inside their parent use CASCADE:
--     sessions -> user, complaint_events -> complaint, messages -> conversation.

-- Keeps updated_at current on UPDATE.
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------- users
CREATE TABLE users (
  id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name                 TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  email                TEXT NOT NULL CHECK (length(email) BETWEEN 3 AND 320),
  password_hash        TEXT NOT NULL,
  role                 TEXT NOT NULL CHECK (role IN ('admin', 'handler', 'user')),
  department           TEXT,
  is_active            BOOLEAN NOT NULL DEFAULT TRUE,
  must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Case-insensitive uniqueness: Admin@x.com and admin@x.com are the same person.
CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email));

-- ---------------------------------------------------------------- sessions
-- Only a SHA-256 hash of the session token is stored; a database leak
-- does not hand out working logins.
CREATE TABLE sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- ---------------------------------------------------------------- invite tokens
-- The token is stored as-is (not hashed) on purpose: it is printed on a
-- poster QR, so it is public by design. Its safety comes from expiry,
-- max_uses and revocation, and storing it lets the Admin re-show the QR.
CREATE TABLE invite_tokens (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  token      TEXT NOT NULL UNIQUE,
  label      TEXT,                                   -- e.g. "Pune office poster"
  created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  expires_at TIMESTAMPTZ,                            -- NULL = never expires
  max_uses   INT CHECK (max_uses IS NULL OR max_uses > 0),  -- NULL = unlimited
  use_count  INT NOT NULL DEFAULT 0 CHECK (use_count >= 0),
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------- complaints
-- Complaints are identified (user_id), because a PoSH inquiry needs a known
-- complainant. Anonymity lives in the messenger, which has no link to complaints.
CREATE TABLE complaints (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id             UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  incident_date       DATE NOT NULL,
  location            TEXT NOT NULL CHECK (length(location) BETWEEN 1 AND 500),
  harassment_types    TEXT[] NOT NULL CHECK (
                        cardinality(harassment_types) >= 1
                        AND harassment_types <@ ARRAY[
                          'physical_contact', 'sexual_favours', 'sexual_remarks',
                          'pornography', 'other'
                        ]::TEXT[]
                      ),
  description         TEXT NOT NULL CHECK (length(description) BETWEEN 1 AND 10000),
  respondent_name     TEXT,          -- NULL allowed: respondent may be unknown
  respondent_role     TEXT,
  witnesses           TEXT,
  is_ongoing          BOOLEAN NOT NULL DEFAULT FALSE,
  status              TEXT NOT NULL DEFAULT 'submitted' CHECK (status IN (
                        'submitted', 'under_review', 'inquiry', 'conciliation',
                        'resolved', 'closed', 'withdrawn'
                      )),
  assigned_handler_id UUID REFERENCES users(id) ON DELETE RESTRICT,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX complaints_user_id_idx ON complaints (user_id);
CREATE INDEX complaints_status_idx  ON complaints (status);
CREATE TRIGGER complaints_set_updated_at
  BEFORE UPDATE ON complaints FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------- complaint events
-- Append-only history: status changes and notes. visible_to_user separates
-- internal Handler notes from updates the complainant may see.
CREATE TABLE complaint_events (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  complaint_id    UUID NOT NULL REFERENCES complaints(id) ON DELETE CASCADE,
  actor_id        UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  type            TEXT NOT NULL CHECK (type IN ('created', 'status_change', 'note')),
  from_status     TEXT,
  to_status       TEXT,
  note            TEXT CHECK (note IS NULL OR length(note) <= 5000),
  visible_to_user BOOLEAN NOT NULL DEFAULT FALSE,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX complaint_events_complaint_idx ON complaint_events (complaint_id, created_at);

-- ---------------------------------------------------------------- conversations
-- user_id is kept for access control only and is never returned to staff.
-- pseudonym is random per conversation, so Handlers can't link conversations.
CREATE TABLE conversations (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  pseudonym  TEXT NOT NULL UNIQUE,
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX conversations_user_id_idx ON conversations (user_id);

-- ---------------------------------------------------------------- messages
-- NOTE: polling by this global id turned out to lose messages under concurrent
-- commits; 002_messaging_seq.sql adds a per-conversation seq used for polling.
CREATE TABLE messages (
  id                BIGSERIAL PRIMARY KEY,
  conversation_id   UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
  sender_role       TEXT NOT NULL CHECK (sender_role IN ('user', 'handler')),
  sender_handler_id UUID REFERENCES users(id) ON DELETE RESTRICT,
  body              TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  -- A handler message must say which handler; a user message must not.
  CHECK ((sender_role = 'handler') = (sender_handler_id IS NOT NULL))
);
CREATE INDEX messages_conversation_id_idx ON messages (conversation_id, id);
