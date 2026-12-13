CREATE SCHEMA IF NOT EXISTS auth;
CREATE SCHEMA IF NOT EXISTS notes_data;
CREATE TABLE auth.users (
    id TEXT PRIMARY KEY,
    login VARCHAR(40) NOT NULL UNIQUE,
    display_name VARCHAR(80) NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE auth.sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    refresh_digest TEXT NOT NULL UNIQUE,
    access_expires_at TIMESTAMPTZ NOT NULL,
    refresh_expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX ON auth.sessions(user_id);
CREATE TABLE notes_data.notes (
    id TEXT PRIMARY KEY,
    owner_user_id TEXT NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    markdown TEXT NOT NULL CHECK(octet_length(markdown) <= 1048576),
    revision BIGINT NOT NULL DEFAULT 1 CHECK(revision > 0),
    updated_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expired_at TIMESTAMPTZ NOT NULL,
    last_edited_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON notes_data.notes(owner_user_id);
CREATE INDEX ON notes_data.notes(expired_at);
CREATE TABLE notes_data.editors (
    note_id TEXT NOT NULL REFERENCES notes_data.notes(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(note_id,user_id)
);
CREATE INDEX ON notes_data.editors(user_id);
CREATE TABLE notes_data.versions (
    id TEXT PRIMARY KEY,
    note_id TEXT NOT NULL REFERENCES notes_data.notes(id) ON DELETE CASCADE,
    number BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    title VARCHAR(200) NOT NULL,
    markdown TEXT NOT NULL,
    source TEXT NOT NULL CHECK(source IN ('INITIAL','SESSION','BEFORE_RESTORE','RESTORE')),
    created_by_user_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE(note_id,number)
);
CREATE TABLE notes_data.share_tokens (
    id TEXT PRIMARY KEY,
    digest TEXT NOT NULL UNIQUE,
    note_id TEXT NOT NULL REFERENCES notes_data.notes(id) ON DELETE CASCADE,
    type TEXT NOT NULL CHECK(type IN ('READ','WRITE')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON notes_data.share_tokens(note_id);
