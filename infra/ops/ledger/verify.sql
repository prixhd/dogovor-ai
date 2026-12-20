-- Run as database owner, in the same consistent transaction as replay.
DO $$
DECLARE archive_id uuid; expected bigint;
BEGIN
  SELECT origin INTO STRICT archive_id FROM erasure.binding;
  SELECT entries INTO STRICT expected FROM erasure.state
    WHERE origin=archive_id AND cluster_id<>(SELECT system_identifier FROM pg_control_system());
  IF expected<>(SELECT count(*) FROM erasure.events WHERE origin=archive_id)
     OR EXISTS (SELECT FROM erasure.events WHERE origin<>archive_id)
     OR NOT EXISTS (SELECT FROM pg_trigger WHERE tgrelid='public.deletion_ledger'::regclass
                    AND tgname='mirror_erasure' AND tgenabled IN ('O','A')) THEN
    RAISE EXCEPTION 'archive failed integrity checks';
  END IF;
  IF EXISTS (SELECT kind,target_id,deleted_at FROM public.deletion_ledger
             EXCEPT SELECT kind,target_id,deleted_at FROM erasure.events) THEN
    RAISE EXCEPTION 'archive missing entries from snapshot';
  END IF;
END $$;
