-- +goose Up
ALTER TABLE users
    ADD COLUMN role text NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'editor', 'lawyer', 'admin')),
    ADD COLUMN blocked_at timestamptz;

CREATE TABLE admin_audit (
    id          uuid PRIMARY KEY,
    actor_id    uuid REFERENCES users(id) ON DELETE SET NULL,
    action      text NOT NULL,
    target      text NOT NULL DEFAULT '',
    details     jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_audit_created_idx ON admin_audit (created_at DESC);

-- +goose Down
DROP TABLE admin_audit;
ALTER TABLE users DROP COLUMN blocked_at, DROP COLUMN role;
