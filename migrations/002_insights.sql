CREATE SCHEMA IF NOT EXISTS product;
ALTER TABLE auth.users ADD COLUMN analytics_consent BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE product.events (
 id BIGSERIAL PRIMARY KEY,
 user_id TEXT NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
 client_event_id VARCHAR(64) NOT NULL,
 session_digest TEXT NOT NULL,
 name TEXT NOT NULL,
 page TEXT NOT NULL,
 device TEXT NOT NULL,
 duration_seconds INTEGER NOT NULL DEFAULT 0 CHECK(duration_seconds BETWEEN 0 AND 60),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(user_id,client_event_id)
);
CREATE INDEX ON product.events(user_id,created_at);
CREATE INDEX ON product.events(created_at);
CREATE TABLE product.feedback (
 id TEXT PRIMARY KEY,
 user_id TEXT NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
 category TEXT NOT NULL CHECK(category IN ('bug','feature','ux','other')),
 page TEXT NOT NULL,
 message TEXT NOT NULL CHECK(char_length(message) BETWEEN 5 AND 2000),
 rating INTEGER NOT NULL CHECK(rating BETWEEN 1 AND 5),
 status TEXT NOT NULL DEFAULT 'new' CHECK(status IN ('new','planned','resolved','declined')),
 response TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON product.feedback(user_id,created_at);
