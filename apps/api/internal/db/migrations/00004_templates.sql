-- +goose Up
CREATE TABLE templates (
    slug              text PRIMARY KEY,
    published_version int,
    created_at        timestamptz NOT NULL DEFAULT now()
);

-- Every save is a new immutable version; documents keep pointing at theirs.
CREATE TABLE template_versions (
    slug         text NOT NULL REFERENCES templates(slug) ON DELETE CASCADE,
    version      int  NOT NULL,
    source       text NOT NULL,
    status       text NOT NULL CHECK (status IN ('draft', 'review', 'reviewed')),
    reviewed_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at  timestamptz,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    PRIMARY KEY (slug, version)
);

-- +goose Down
DROP TABLE template_versions;
DROP TABLE templates;
