-- +goose Up
-- +goose StatementBegin
-- Seed seo_robots_enabled=true so existing shops keep their robots.txt after upgrade.
-- ON CONFLICT DO NOTHING preserves any value an admin has already saved.
INSERT INTO setting (id, key, value) VALUES ('nkRmiIsUNr6BvOB', 'seo_robots_enabled', 'true')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM setting WHERE key = 'seo_robots_enabled' AND id = 'nkRmiIsUNr6BvOB';
-- +goose StatementEnd
