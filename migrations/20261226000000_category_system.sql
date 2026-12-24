-- +goose Up
-- +goose StatementBegin
CREATE TABLE category_system (
  id         INTEGER PRIMARY KEY,
  name       TEXT    NOT NULL UNIQUE,
  is_shopify BOOLEAN NOT NULL DEFAULT FALSE
);

INSERT INTO category_system (name, is_shopify) VALUES ('Shopify Taxonomy', TRUE);

CREATE TABLE category (
  id        INTEGER PRIMARY KEY,
  system_id INTEGER NOT NULL REFERENCES category_system(id) ON DELETE CASCADE,
  parent_id INTEGER REFERENCES category(id) ON DELETE CASCADE,
  name      TEXT NOT NULL
);

CREATE UNIQUE INDEX category_system_parent_name_ux ON category(system_id, COALESCE(parent_id, 0), name);

ALTER TABLE product ADD COLUMN category_system_id INTEGER REFERENCES category_system(id) ON DELETE SET NULL;
ALTER TABLE product ADD COLUMN custom_category_id  INTEGER REFERENCES category(id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE product DROP COLUMN custom_category_id;
ALTER TABLE product DROP COLUMN category_system_id;
DROP INDEX IF EXISTS category_system_parent_name_ux;
DROP TABLE category;
DROP TABLE category_system;
-- +goose StatementEnd
