-- Draft schema for the text-only submission form.
CREATE TABLE submissions (
    id INTEGER PRIMARY KEY,
    url_id TEXT NOT NULL UNIQUE,
    dog_name TEXT NOT NULL,
    description TEXT,
    owner_name TEXT NOT NULL,
    owner_email TEXT NOT NULL,
    neighborhood TEXT,

    -- UTC RFC 3339 text.
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
) STRICT;
