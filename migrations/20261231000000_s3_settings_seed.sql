-- +goose Up
INSERT INTO setting (id, key, value) VALUES ('5evcfw2n8l5pkwk', 's3_enabled',    'false')     ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('sq907n7f852xi7d', 's3_endpoint',   '')           ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('8o2rsvsbaht5rpj', 's3_region',     'us-east-1') ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('e6453r2bkiellte', 's3_bucket',     '')           ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('n5taxp66mgcsatn', 's3_access_key', '')           ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('hjmk6twda7po6vx', 's3_secret_key', '')           ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('9p9odxbqydl4sqj', 's3_public_url', '')           ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM setting WHERE key IN (
    's3_enabled', 's3_endpoint', 's3_region', 's3_bucket',
    's3_access_key', 's3_secret_key', 's3_public_url'
);
