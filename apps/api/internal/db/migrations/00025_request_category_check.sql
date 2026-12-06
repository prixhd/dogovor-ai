-- +goose Up
-- Request categories (06.12): the database keeps the widget's answers in
-- step with the topic, as the server does (supportCategories); a document
-- chat is a lawyer request with category document_chat.
ALTER TABLE lawyer_requests ADD CONSTRAINT lawyer_requests_category CHECK (
    (topic = 'lawyer' AND category IN ('document_chat', 'draft', 'review', 'court', 'other'))
    OR (topic = 'support' AND category IN ('login', 'document', 'billing', 'other')));

-- +goose Down
ALTER TABLE lawyer_requests DROP CONSTRAINT lawyer_requests_category;
