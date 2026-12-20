-- Install once as owner of a dedicated database on a different PostgreSQL
-- cluster. Provision a non-owner login erasure_writer separately.
\set ON_ERROR_STOP on
BEGIN;
CREATE SCHEMA erasure;
CREATE TABLE erasure.state (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  origin uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
  cluster_id bigint NOT NULL,
  entries bigint NOT NULL DEFAULT 0
);
INSERT INTO erasure.state(cluster_id) SELECT system_identifier FROM pg_control_system();
CREATE TABLE erasure.events (
  origin uuid NOT NULL REFERENCES erasure.state(origin),
  kind text NOT NULL CHECK (kind IN ('users','documents','lawyer_requests','parties','ai_conversations')),
  target_id uuid NOT NULL,
  deleted_at timestamptz NOT NULL,
  PRIMARY KEY (kind,target_id)
);
CREATE FUNCTION erasure.count_insert() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
  UPDATE erasure.state SET entries=entries+1 WHERE origin=NEW.origin;
  RETURN NEW;
END $$;
REVOKE EXECUTE ON FUNCTION erasure.count_insert() FROM PUBLIC;
CREATE TRIGGER record_insert AFTER INSERT ON erasure.events
  FOR EACH ROW EXECUTE FUNCTION erasure.count_insert();
GRANT USAGE ON SCHEMA erasure TO erasure_writer;
GRANT SELECT ON erasure.state, erasure.events TO erasure_writer;
GRANT INSERT ON erasure.events TO erasure_writer;
COMMIT;
