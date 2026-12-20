ALTER TABLE public.deletion_ledger ENABLE TRIGGER mirror_erasure;
-- Reject unexpected new tombstones, e.g. a cascade absent from the archive.
\ir verify.sql
