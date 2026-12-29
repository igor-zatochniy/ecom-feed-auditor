CREATE TABLE IF NOT EXISTS feed_snapshots (
 id text PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now(),
 data jsonb NOT NULL
);
CREATE TABLE IF NOT EXISTS audit_runs (
 id text PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now(),
 data jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS audit_started ON audit_runs ((data->>'started') DESC);
CREATE INDEX IF NOT EXISTS audit_source ON audit_runs ((data->'config'->>'source'));
CREATE TABLE IF NOT EXISTS audit_reports (
 id text PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now(),
 data jsonb NOT NULL
);
CREATE TABLE IF NOT EXISTS audit_requests (
 id text PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now(),
 data jsonb NOT NULL
);
CREATE OR REPLACE VIEW feed_auditor_issues AS
SELECT r.id AS run_id, rowdata->'offer'->>'id' AS offer_id,
 (rowdata->'offer'->>'row')::integer AS row_no, finding->>'rule' AS rule,
 finding->>'outcome' AS outcome, finding AS details
FROM audit_reports AS r
CROSS JOIN LATERAL jsonb_array_elements(r.data->'results') AS rowdata
CROSS JOIN LATERAL jsonb_array_elements(rowdata->'findings') AS finding;
