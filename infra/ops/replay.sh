#!/bin/bash
# Called only for a newly restored, offline database. Source must be frozen.
set -euo pipefail
target=${1:?target}
[[ $target =~ ^[a-z_][a-z0-9_]{0,62}$ && $target != "${PGDATABASE:-dogovor}" ]] || exit 2
umask 077
ledger=$(mktemp)
trap 'rm -f "$ledger"' EXIT
cd "$(dirname "$0")"
mirror=$(psql -XAt -v ON_ERROR_STOP=1 -d "$target" -c "SELECT to_regclass('erasure.binding') IS NOT NULL")
if [[ "$mirror" != t ]]; then
  [[ "$mirror" == f && "${LEDGER_MODE:-local}" == local ]] || { echo "missing independent ledger binding" >&2; exit 1; }
  # Legacy snapshots require the original, frozen source database.
  psql -X -v ON_ERROR_STOP=1 -c 'COPY (SELECT kind,target_id,deleted_at FROM public.deletion_ledger) TO STDOUT' > "$ledger"
fi
psql -X -v ON_ERROR_STOP=1 -v mirror="$mirror" -d "$target" <<SQL
BEGIN;
CREATE TEMP TABLE erased (
 kind text NOT NULL CHECK (kind IN ('users','documents','lawyer_requests','parties','ai_conversations')),
 target_id uuid NOT NULL, deleted_at timestamptz NOT NULL
);
\if :mirror
\i ledger/recover.sql
\else
\copy erased FROM '$ledger'
\endif
DELETE FROM public.sessions;
DELETE FROM public.guest_erasure;
DELETE FROM public.usage_counters WHERE subject IN (SELECT 'user:'||target_id FROM erased WHERE kind='users');
-- Never delete a restored account on the strength of old delivery receipts.
UPDATE public.users SET active_at=now(), inactive_stage=0, inactive_sent_at=NULL,
 inactive_failed_at=NULL, inactive_delivery_verified=false;
DELETE FROM public.email_tokens;
-- Never resend snapshot mail automatically. Keep only support work for
-- operator review. Erased requests/users still cascade to these jobs below.
DELETE FROM public.mail_jobs WHERE kind NOT IN ('lawyer_reply','support_reply','staff_notice','closing_warning');
UPDATE public.mail_jobs SET failed_at=coalesce(failed_at,now()),locked_until=NULL,last_error='restore_review';
DELETE FROM public.lawyer_requests WHERE id IN (SELECT target_id FROM erased WHERE kind='lawyer_requests');
DELETE FROM public.ai_conversations WHERE id IN (SELECT target_id FROM erased WHERE kind='ai_conversations');
DELETE FROM public.parties WHERE id IN (SELECT target_id FROM erased WHERE kind='parties');
DELETE FROM public.documents WHERE id IN (SELECT target_id FROM erased WHERE kind='documents');
DELETE FROM public.users WHERE id IN (SELECT target_id FROM erased WHERE kind='users');
-- Keep tombstones even for objects absent from this snapshot.
INSERT INTO public.deletion_ledger(kind,target_id,deleted_at)
SELECT e.* FROM erased e WHERE NOT EXISTS (
 SELECT 1 FROM public.deletion_ledger l WHERE l.kind=e.kind AND l.target_id=e.target_id
) ON CONFLICT DO NOTHING;
\if :mirror
\i ledger/finish.sql
\endif
COMMIT;
SQL
