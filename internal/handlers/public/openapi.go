package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/internal/seo"
	"github.com/swaggo/swag"
)

func OpenAPISpec(c fiber.Ctx) error {
	db := queries.DB()
	s, err := queries.GetSettingByGroup[models.SEO](c.Context(), db)
	if err != nil || !s.OpenAPIEnabled {
		return c.SendStatus(fiber.StatusNotFound)
	}

	specJSON, err := swag.ReadDoc("swagger")
	if err != nil || specJSON == "" {
		return c.SendStatus(fiber.StatusNotFound)
	}

	m := seo.NewMatcher(s.OpenAPIInclude, s.OpenAPIExclude)
	filtered, err := seo.FilterSpec([]byte(specJSON), m)
	if err != nil {
		return c.SendStatus(fiber.StatusInternalServerError)
	}

	c.Set(fiber.HeaderContentType, "application/json")
	return c.Send(filtered)
}
