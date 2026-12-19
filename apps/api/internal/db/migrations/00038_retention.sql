-- +goose Up
ALTER TABLE users ADD COLUMN history_days integer NOT NULL DEFAULT 90 CHECK(history_days IN (0,30,90,180)),
 ADD COLUMN previous_days integer NOT NULL DEFAULT 90 CHECK(previous_days IN (30,90,180));
ALTER TABLE sessions ADD COLUMN public_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid();
ALTER TABLE documents ADD COLUMN permanent boolean NOT NULL DEFAULT false;
ALTER TABLE lawyer_requests ADD COLUMN warned_at timestamptz, ADD COLUMN guest_lookup bytea;
CREATE INDEX guest_lookup_idx ON lawyer_requests(guest_lookup) WHERE user_id IS NULL;
CREATE TABLE guest_erasure(token_hash bytea PRIMARY KEY, address_mac bytea NOT NULL, issued_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE deletion_ledger(kind text NOT NULL,target_id uuid NOT NULL,deleted_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(kind,target_id));
CREATE INDEX deletion_ledger_time ON deletion_ledger(deleted_at);
-- +goose StatementBegin
CREATE FUNCTION record_erasure() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
 INSERT INTO public.deletion_ledger(kind,target_id) VALUES(TG_TABLE_NAME,OLD.id)
 ON CONFLICT DO NOTHING;
 RETURN OLD;
END $$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION record_erasure() FROM PUBLIC;
CREATE TRIGGER erased AFTER DELETE ON users FOR EACH ROW EXECUTE FUNCTION record_erasure();
CREATE TRIGGER erased AFTER DELETE ON parties FOR EACH ROW EXECUTE FUNCTION record_erasure();
CREATE TRIGGER erased AFTER DELETE ON documents FOR EACH ROW EXECUTE FUNCTION record_erasure();
CREATE TRIGGER erased AFTER DELETE ON lawyer_requests FOR EACH ROW EXECUTE FUNCTION record_erasure();
CREATE TRIGGER erased AFTER DELETE ON ai_conversations FOR EACH ROW EXECUTE FUNCTION record_erasure();

-- +goose Down
DROP TRIGGER erased ON users;
DROP TRIGGER erased ON parties;
DROP TRIGGER erased ON documents;
DROP TRIGGER erased ON lawyer_requests;
DROP TRIGGER erased ON ai_conversations;
DROP FUNCTION record_erasure();
DROP TABLE deletion_ledger,guest_erasure;
ALTER TABLE users DROP COLUMN history_days,DROP COLUMN previous_days;
ALTER TABLE sessions DROP COLUMN public_id;
ALTER TABLE documents DROP COLUMN permanent;
ALTER TABLE lawyer_requests DROP COLUMN warned_at, DROP COLUMN guest_lookup;
