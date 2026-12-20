\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ;
LOCK TABLE public.deletion_ledger IN SHARE MODE;
\ir verify.sql
DO $$
BEGIN
  IF EXISTS (SELECT kind,target_id,deleted_at FROM erasure.events
             EXCEPT SELECT kind,target_id,deleted_at FROM public.deletion_ledger) THEN
    RAISE EXCEPTION 'unexpected extra entries in archive, reconcile before backup';
  END IF;
END $$;
COMMIT;
