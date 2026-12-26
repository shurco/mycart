package models

import validation "github.com/go-ozzo/ozzo-validation/v4"

// CategorySystem is a named taxonomy (e.g. "Shopify Taxonomy" or a custom one).
type CategorySystem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsShopify bool   `json:"is_shopify"`
}

// CategorySystems is a list of category systems.
type CategorySystems struct {
	Total   int              `json:"total"`
	Systems []CategorySystem `json:"systems"`
}

// Category is a node in a custom category hierarchy.
type Category struct {
	ID       string     `json:"id"`
	SystemID string     `json:"system_id"`
	ParentID *string    `json:"parent_id,omitempty"`
	Name     string     `json:"name"`
	Children []Category `json:"children,omitempty"`
}

// Categories is a list of categories with their system.
type Categories struct {
	Total      int        `json:"total"`
	Categories []Category `json:"categories"`
}

// CategorySystemWithCategories carries a system and its root categories for the public site.
type CategorySystemWithCategories struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Categories []Category `json:"categories"`
}

// Validate validates CategorySystem for creation.
func (c CategorySystem) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.Name, validation.Required, validation.Length(1, 100)),
	)
}

// Validate validates Category for creation.
func (c Category) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.Name, validation.Required, validation.Length(1, 200)),
		validation.Field(&c.SystemID, validation.Required),
	)
}
