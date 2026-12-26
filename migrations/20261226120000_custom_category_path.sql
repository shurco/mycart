-- +goose Up
-- +goose StatementBegin
ALTER TABLE product ADD COLUMN custom_category_path TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE product DROP COLUMN custom_category_path;
-- +goose StatementEnd
