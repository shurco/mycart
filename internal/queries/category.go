package queries

import (
	"context"
	"database/sql"

	"github.com/shurco/mycart/internal/database"
	"github.com/shurco/mycart/internal/models"
)

// CategoryQueries holds a dialect-aware database handle for category operations.
type CategoryQueries struct {
	DB *database.Conn
}

// ListCategorySystems returns all category systems.
func (q *CategoryQueries) ListCategorySystems(ctx context.Context) ([]models.CategorySystem, error) {
	rows, err := q.DB.QueryContext(ctx, `SELECT id, name, is_shopify FROM category_system ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var systems []models.CategorySystem
	for rows.Next() {
		var s models.CategorySystem
		if err := rows.Scan(&s.ID, &s.Name, &s.IsShopify); err != nil {
			return nil, err
		}
		systems = append(systems, s)
	}
	return systems, rows.Err()
}

// AddCategorySystem creates a new category system.
func (q *CategoryQueries) AddCategorySystem(ctx context.Context, name string) (*models.CategorySystem, error) {
	var id int64
	err := q.DB.QueryRowContext(ctx,
		`INSERT INTO category_system (name, is_shopify) VALUES (?, FALSE) RETURNING id`, name,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return &models.CategorySystem{ID: id, Name: name, IsShopify: false}, nil
}

// DeleteCategorySystem removes a category system (cascades to categories).
// Returns false if the system is the Shopify system (protected).
func (q *CategoryQueries) DeleteCategorySystem(ctx context.Context, id int64) (bool, error) {
	var isShopify bool
	err := q.DB.QueryRowContext(ctx, `SELECT is_shopify FROM category_system WHERE id = ?`, id).Scan(&isShopify)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if isShopify {
		return false, nil
	}
	_, err = q.DB.ExecContext(ctx, `DELETE FROM category_system WHERE id = ?`, id)
	return err == nil, err
}

// ListSiteCustomCategorySystems returns non-Shopify systems with their root categories
// that appear on at least one active, non-deleted product.
func (q *CategoryQueries) ListSiteCustomCategorySystems(ctx context.Context) ([]models.CategorySystemWithCategories, error) {
	rows, err := q.DB.QueryContext(ctx, `
		SELECT cs.id, cs.name, c.id, c.name
		FROM category_system cs
		JOIN category c ON c.system_id = cs.id AND c.parent_id IS NULL
		WHERE cs.is_shopify = FALSE
		  AND EXISTS (
		    SELECT 1 FROM product p
		    WHERE p.custom_category_id = c.id
		      AND p.active = TRUE AND p.deleted = FALSE
		  )
		ORDER BY cs.id, c.name`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []models.CategorySystemWithCategories
	idx := map[int64]int{}
	for rows.Next() {
		var sysID int64
		var sysName string
		var cat models.Category
		if err := rows.Scan(&sysID, &sysName, &cat.ID, &cat.Name); err != nil {
			return nil, err
		}
		cat.SystemID = sysID
		if i, ok := idx[sysID]; ok {
			out[i].Categories = append(out[i].Categories, cat)
		} else {
			idx[sysID] = len(out)
			out = append(out, models.CategorySystemWithCategories{ID: sysID, Name: sysName, Categories: []models.Category{cat}})
		}
	}
	return out, rows.Err()
}

// ListCategories returns top-level categories (parent_id IS NULL) for a system.
func (q *CategoryQueries) ListCategories(ctx context.Context, systemID int64) ([]models.Category, error) {
	rows, err := q.DB.QueryContext(ctx,
		`SELECT id, system_id, parent_id, name FROM category WHERE system_id = ? AND parent_id IS NULL ORDER BY name`,
		systemID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanCategories(rows)
}

// ListSubcategories returns immediate children of a category.
func (q *CategoryQueries) ListSubcategories(ctx context.Context, parentID int64) ([]models.Category, error) {
	rows, err := q.DB.QueryContext(ctx,
		`SELECT id, system_id, parent_id, name FROM category WHERE parent_id = ? ORDER BY name`,
		parentID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanCategories(rows)
}

// AddCategory creates a new category node.
func (q *CategoryQueries) AddCategory(ctx context.Context, systemID int64, parentID *int64, name string) (*models.Category, error) {
	var id int64
	err := q.DB.QueryRowContext(ctx,
		`INSERT INTO category (system_id, parent_id, name) VALUES (?, ?, ?) RETURNING id`,
		systemID, parentID, name,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return &models.Category{ID: id, SystemID: systemID, ParentID: parentID, Name: name}, nil
}

// DeleteCategory removes a category and cascades to its children.
func (q *CategoryQueries) DeleteCategory(ctx context.Context, id int64) error {
	_, err := q.DB.ExecContext(ctx, `DELETE FROM category WHERE id = ?`, id)
	return err
}

func scanCategories(rows *sql.Rows) ([]models.Category, error) {
	var cats []models.Category
	for rows.Next() {
		var c models.Category
		var parentID sql.NullInt64
		if err := rows.Scan(&c.ID, &c.SystemID, &parentID, &c.Name); err != nil {
			return nil, err
		}
		if parentID.Valid {
			c.ParentID = &parentID.Int64
		}
		cats = append(cats, c)
	}
	return cats, rows.Err()
}
