\ir verify.sql
INSERT INTO erased SELECT kind,target_id,deleted_at FROM erasure.events;
-- Seed before replay. Cascading deletes hit ON CONFLICT DO NOTHING in
-- record_erasure, so an offline restore never writes back to the archive.
ALTER TABLE public.deletion_ledger DISABLE TRIGGER mirror_erasure;
INSERT INTO public.deletion_ledger(kind,target_id,deleted_at)
SELECT * FROM erased ON CONFLICT DO NOTHING;
