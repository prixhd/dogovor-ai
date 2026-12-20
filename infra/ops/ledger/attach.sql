-- Run once with writes stopped. Credentials live in the postgres server's
-- libpq service file, never in the application database or its dump.
\set ON_ERROR_STOP on
BEGIN;
LOCK TABLE public.deletion_ledger IN ACCESS EXCLUSIVE MODE;
CREATE EXTENSION IF NOT EXISTS postgres_fdw;
CREATE SCHEMA erasure;
CREATE SERVER deletion_archive FOREIGN DATA WRAPPER postgres_fdw
  OPTIONS (service 'erasure_writer', connect_timeout '5');
CREATE USER MAPPING FOR CURRENT_USER SERVER deletion_archive
  OPTIONS (user 'erasure_writer');
CREATE FOREIGN TABLE erasure.state (origin uuid,cluster_id bigint,entries bigint)
  SERVER deletion_archive;
CREATE FOREIGN TABLE erasure.events (origin uuid,kind text,target_id uuid,deleted_at timestamptz)
  SERVER deletion_archive;
CREATE TABLE erasure.binding (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  origin uuid NOT NULL
);
INSERT INTO erasure.binding(origin)
SELECT origin FROM erasure.state WHERE entries=0
 AND cluster_id<>(SELECT system_identifier FROM pg_control_system());
DO $$
BEGIN
  IF (SELECT count(*) FROM erasure.binding)<>1 OR EXISTS(SELECT FROM erasure.events) THEN
    RAISE EXCEPTION 'expected a new independent archive on a different cluster';
  END IF;
END $$;
INSERT INTO erasure.events
SELECT origin,kind,target_id,deleted_at FROM erasure.binding CROSS JOIN public.deletion_ledger;
CREATE FUNCTION erasure.mirror() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE archive_id uuid;
BEGIN
  SELECT origin INTO STRICT archive_id FROM erasure.binding;
  INSERT INTO erasure.events VALUES(archive_id,NEW.kind,NEW.target_id,NEW.deleted_at);
  RETURN NEW;
END $$;
REVOKE EXECUTE ON FUNCTION erasure.mirror() FROM PUBLIC;
CREATE TRIGGER mirror_erasure AFTER INSERT ON public.deletion_ledger
  FOR EACH ROW EXECUTE FUNCTION erasure.mirror();
COMMIT;
