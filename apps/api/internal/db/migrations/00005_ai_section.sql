-- +goose Up
-- Documents drafted by AI have no template: template_slug = '' and the text
-- lives in body (blocks), rendered through a synthetic template.
ALTER TABLE documents ADD COLUMN body jsonb;

CREATE TABLE ai_conversations (
    id          uuid PRIMARY KEY,
    owner_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('chat', 'draft')),
    title       text NOT NULL,
    document_id uuid REFERENCES documents(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_conversations_owner_idx ON ai_conversations(owner_id, updated_at DESC);

-- Messages are stored masked (as sent to the model): no passports or phones.
CREATE TABLE ai_messages (
    id              uuid PRIMARY KEY,
    conversation_id uuid NOT NULL REFERENCES ai_conversations(id) ON DELETE CASCADE,
    role            text NOT NULL CHECK (role IN ('user', 'assistant')),
    content         text NOT NULL,
    citations       jsonb NOT NULL DEFAULT '[]',
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_messages_conversation_idx ON ai_messages(conversation_id, created_at);

-- +goose Down
DROP TABLE ai_messages;
DROP TABLE ai_conversations;
ALTER TABLE documents DROP COLUMN body;
