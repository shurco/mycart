package routes

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
	handlers "github.com/shurco/mycart/internal/handlers/public"
	"github.com/shurco/mycart/internal/middleware"
)

func RegisterSwagger(app *fiber.App) error {
	// Swagger UI: JWT-protected, no directory listing.
	app.Get("/_/swagger/*", middleware.JWTProtected(), static.New("./docs/swagger", static.Config{
		Browse: false,
	}))

	// OpenAPI spec endpoints (filtered via settings)
	app.Get("/openapi.json", handlers.OpenAPISpec)
	app.Get("/swagger.json", handlers.OpenAPISpec)
	app.Get("/.well-known/openapi.json", handlers.OpenAPISpec)
	app.Get("/.well-known/swagger.json", handlers.OpenAPISpec)

	return nil
}
