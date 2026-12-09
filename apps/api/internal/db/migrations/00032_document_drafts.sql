-- +goose Up
-- Autosaved drafts of signed-in users (owner, 09.12): the questionnaire is
-- saved to the account while it is filled, so signing out (which clears the
-- browser copy) loses nothing. «Сохранить» or a download clears the mark.
ALTER TABLE documents ADD COLUMN draft boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE documents DROP COLUMN draft;
