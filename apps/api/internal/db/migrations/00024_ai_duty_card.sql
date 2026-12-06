-- +goose Up
-- The state duty card shown under a chat answer, kept with it: history shows
-- the sums the chat showed, whatever the rates are later. duty_saved marks
-- answers saved since (duty NULL then means «no card»); older answers get
-- their card recounted as before.
ALTER TABLE ai_messages ADD COLUMN duty jsonb;
ALTER TABLE ai_messages ADD COLUMN duty_saved boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE ai_messages DROP COLUMN duty_saved;
ALTER TABLE ai_messages DROP COLUMN duty;
