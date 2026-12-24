package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/internal/seo"
	"github.com/shurco/mycart/pkg/logging"
)

// loadSEOSettings fetches only the SEO settings (cheap).
func loadSEOSettings(c fiber.Ctx) (*models.SEO, error) {
	db := queries.DB()
	return queries.GetSettingByGroup[models.SEO](c.Context(), db)
}

// loadSEOData fetches products and pages for template rendering (expensive).
func loadSEOData(c fiber.Ctx) (seo.Data, error) {
	return seo.Load(c.Context(), queries.Conn(), c.BaseURL())
}

// Sitemap serves /sitemap.xml with active products and pages.
func Sitemap(c fiber.Ctx) error {
	log := logging.New()
	s, err := loadSEOSettings(c)
	if err != nil {
		log.ErrorStack(err)
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	if !s.SitemapEnabled {
		return c.SendStatus(fiber.StatusNotFound)
	}

	d, err := loadSEOData(c)
	if err != nil {
		log.ErrorStack(err)
		return c.SendStatus(fiber.StatusInternalServerError)
	}

	body, err := seo.BuildSitemap(d, s)
	if err != nil {
		log.ErrorStack(err)
		return c.SendStatus(fiber.StatusInternalServerError)
	}

	c.Set(fiber.HeaderContentType, "application/xml; charset=utf-8")
	return c.Send(body)
}

// seoTextFiles maps file keys to their MIME types and accessors.
var seoTextFiles = map[string]struct {
	mime     string
	enabled  func(*models.SEO) bool
	template func(*models.SEO) string
	needData bool
}{
	"llms":   {"text/markdown; charset=utf-8", func(s *models.SEO) bool { return s.LlmsEnabled }, func(s *models.SEO) string { return s.LlmsTemplate }, true},
	"ai":     {"text/plain; charset=utf-8", func(s *models.SEO) bool { return s.AiEnabled }, func(s *models.SEO) string { return s.AiTemplate }, true},
	"robots": {"text/plain; charset=utf-8", func(s *models.SEO) bool { return s.RobotsEnabled }, func(s *models.SEO) string { return s.RobotsTemplate }, false},
}

// SEOText returns a handler for llms.txt, ai.txt, or robots.txt.
func SEOText(file string) fiber.Handler {
	f := seoTextFiles[file]
	return func(c fiber.Ctx) error {
		log := logging.New()

		s, err := loadSEOSettings(c)
		if err != nil {
			log.ErrorStack(err)
			return c.SendStatus(fiber.StatusInternalServerError)
		}
		if !f.enabled(s) {
			return c.SendStatus(fiber.StatusNotFound)
		}

		tpl := f.template(s)
		if tpl == "" {
			tpl = seo.Default(file)
		}

		var d seo.Data
		if f.needData {
			d, err = loadSEOData(c)
			if err != nil {
				log.ErrorStack(err)
				return c.SendStatus(fiber.StatusInternalServerError)
			}
		}

		out, err := seo.Render(tpl, d)
		if err != nil {
			log.ErrorStack(err)
			return c.SendStatus(fiber.StatusInternalServerError)
		}

		c.Set(fiber.HeaderContentType, f.mime)
		c.Set("X-Content-Type-Options", "nosniff")
		return c.SendString(out)
	}
}
