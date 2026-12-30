
CREATE TABLE refresh_failures (
    run_id TEXT NOT NULL REFERENCES refresh_runs(id),
    source_id TEXT NOT NULL,
    PRIMARY KEY(run_id,source_id)
);
