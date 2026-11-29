-- +goose Up
CREATE TABLE articles (
    id              uuid PRIMARY KEY,
    slug            text NOT NULL UNIQUE,
    title           text NOT NULL,
    body            text NOT NULL DEFAULT '',
    cover           text NOT NULL DEFAULT '',
    seo_title       text NOT NULL DEFAULT '',
    seo_description text NOT NULL DEFAULT '',
    tags            text[] NOT NULL DEFAULT '{}',
    templates       text[] NOT NULL DEFAULT '{}',
    author_id       uuid REFERENCES users(id) ON DELETE SET NULL,
    status          text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    published_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX articles_published_idx ON articles(status, published_at DESC);

-- +goose Down
DROP TABLE articles;
