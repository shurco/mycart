package queries

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/pkg/security"
)

// wafIPListsKey is the setting row that holds the IP list sources as JSON. A
// list of sources does not fit the one-column-per-field group mapping, so it
// has a row of its own.
const wafIPListsKey = "waf_iplists"

// GetWAFIPLists returns the stored IP list sources; none stored means empty
// lists.
func (q *SettingQueries) GetWAFIPLists(ctx context.Context) (*models.WAFIPLists, error) {
	var raw string
	err := q.DB.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, wafIPListsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return &models.WAFIPLists{Allow: []models.WAFIPSource{}, Block: []models.WAFIPSource{}}, nil
	}
	if err != nil {
		return nil, err
	}

	lists := &models.WAFIPLists{}
	if err := json.Unmarshal([]byte(raw), lists); err != nil {
		return nil, fmt.Errorf("decode %s: %w", wafIPListsKey, err)
	}
	if lists.Allow == nil {
		lists.Allow = []models.WAFIPSource{}
	}
	if lists.Block == nil {
		lists.Block = []models.WAFIPSource{}
	}
	return lists, nil
}

// SetWAFIPLists stores the IP list sources.
func (q *SettingQueries) SetWAFIPLists(ctx context.Context, lists *models.WAFIPLists) error {
	data, err := json.Marshal(lists)
	if err != nil {
		return err
	}
	_, err = q.DB.ExecContext(ctx, `
		INSERT INTO setting (id, key, value) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, security.RandomString(), wafIPListsKey, string(data))
	return err
}
