package handlers

import (
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/pkg/logging"
	"github.com/shurco/mycart/pkg/webutil"
)

func parseID(c fiber.Ctx, name string) (int64, error) {
	n, err := strconv.ParseInt(c.Params(name), 10, 64)
	if err != nil || n <= 0 {
		return 0, fiber.ErrBadRequest
	}
	return n, nil
}

// CategorySystems returns all category systems.
func CategorySystems(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	systems, err := db.ListCategorySystems(c.Context())
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	return webutil.StatusOK(c, "Category systems", map[string]any{
		"systems": systems,
		"total":   len(systems),
	})
}

// AddCategorySystem creates a new category system.
func AddCategorySystem(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	body := new(models.CategorySystem)
	if err := c.Bind().JSON(body); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	if err := body.Validate(); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}

	system, err := db.AddCategorySystem(c.Context(), body.Name)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	return webutil.StatusOK(c, "Category system added", system)
}

// DeleteCategorySystem deletes a category system (cascades to categories).
func DeleteCategorySystem(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	id, err := parseID(c, "system_id")
	if err != nil {
		return webutil.StatusBadRequest(c, "invalid system_id")
	}

	ok, err := db.DeleteCategorySystem(c.Context(), id)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	if !ok {
		return webutil.StatusBadRequest(c, "system not found or protected")
	}

	return webutil.StatusOK(c, "Category system deleted", nil)
}

// ListCategories returns root categories for a system.
func ListCategories(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	id, err := parseID(c, "system_id")
	if err != nil {
		return webutil.StatusBadRequest(c, "invalid system_id")
	}

	cats, err := db.ListCategories(c.Context(), id)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	return webutil.StatusOK(c, "Categories", map[string]any{
		"categories": cats,
		"total":      len(cats),
	})
}

// AddCategory creates a category (root or subcategory).
func AddCategory(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	systemID, err := parseID(c, "system_id")
	if err != nil {
		return webutil.StatusBadRequest(c, "invalid system_id")
	}

	body := new(models.Category)
	if err := c.Bind().JSON(body); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	body.SystemID = systemID
	if err := body.Validate(); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}

	cat, err := db.AddCategory(c.Context(), systemID, body.ParentID, body.Name)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	return webutil.StatusOK(c, "Category added", cat)
}

// ListSubcategories returns immediate children of a category.
func ListSubcategories(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	id, err := parseID(c, "category_id")
	if err != nil {
		return webutil.StatusBadRequest(c, "invalid category_id")
	}

	cats, err := db.ListSubcategories(c.Context(), id)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	return webutil.StatusOK(c, "Subcategories", map[string]any{
		"categories": cats,
		"total":      len(cats),
	})
}

// DeleteCategory deletes a category and its descendants.
func DeleteCategory(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	id, err := parseID(c, "category_id")
	if err != nil {
		return webutil.StatusBadRequest(c, "invalid category_id")
	}

	if err := db.DeleteCategory(c.Context(), id); err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	return webutil.StatusOK(c, "Category deleted", nil)
}
