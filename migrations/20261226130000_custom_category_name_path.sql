-- +goose Up
-- +goose StatementBegin
ALTER TABLE product ADD COLUMN custom_category_name_path TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE product DROP COLUMN custom_category_name_path;
-- +goose StatementEnd
