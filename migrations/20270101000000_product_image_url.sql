-- +goose Up
-- +goose StatementBegin
ALTER TABLE product_image ADD COLUMN url TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE product_image DROP COLUMN url;
-- +goose StatementEnd
