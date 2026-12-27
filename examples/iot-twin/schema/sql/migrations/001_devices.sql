CREATE TABLE devices (
    id TEXT PRIMARY KEY NOT NULL,
    sequence INTEGER NOT NULL CHECK (sequence >= 0),
    milli_celsius INTEGER NOT NULL,
    battery INTEGER NOT NULL,
    throttled INTEGER NOT NULL,
    version INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
