-- +goose Up
-- +goose StatementBegin
CREATE TABLE category_system (
  id         TEXT    PRIMARY KEY NOT NULL,
  name       TEXT    NOT NULL UNIQUE,
  is_shopify BOOLEAN NOT NULL DEFAULT FALSE
);

INSERT INTO category_system (id, name, is_shopify) VALUES ('cs_shopify', 'Shopify Taxonomy', TRUE);

CREATE TABLE category (
  id        TEXT    PRIMARY KEY NOT NULL,
  system_id TEXT    NOT NULL REFERENCES category_system(id) ON DELETE CASCADE,
  parent_id TEXT    REFERENCES category(id) ON DELETE CASCADE,
  name      TEXT    NOT NULL
);

CREATE UNIQUE INDEX category_system_parent_name_ux ON category(system_id, COALESCE(parent_id, ''), name);

ALTER TABLE product ADD COLUMN category_system_id TEXT REFERENCES category_system(id) ON DELETE SET NULL;
ALTER TABLE product ADD COLUMN custom_category_id  TEXT REFERENCES category(id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE product DROP COLUMN custom_category_id;
ALTER TABLE product DROP COLUMN category_system_id;
DROP INDEX IF EXISTS category_system_parent_name_ux;
DROP TABLE category;
DROP TABLE category_system;
-- +goose StatementEnd
