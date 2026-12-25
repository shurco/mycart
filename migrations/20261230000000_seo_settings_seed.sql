-- +goose Up
-- +goose StatementBegin
-- Seed SEO settings with defaults so the admin UI shows values on first open.
-- ON CONFLICT (key) DO NOTHING preserves any value an admin has already saved.
INSERT INTO setting (id, key, value) VALUES ('nkRmiIsUNr6BvOB', 'seo_robots_enabled', 'true')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('XBRsnjUBXc9Sun4', 'seo_robots_template', '# Block AI training scrapers while allowing search indexing
User-agent: GPTBot
Disallow: /

User-agent: CCBot
Disallow: /

User-agent: anthropic-ai
Disallow: /

User-agent: Bytespider
Disallow: /

# Custom rules for Googlebot
User-agent: Googlebot
Disallow: /_/
Disallow: /cart/
Disallow: /api/customer/
Disallow: /*?sort=
Disallow: /*?filter=

# Default rules for all other crawlers
User-agent: *
Disallow: /_/
Disallow: /api/_/
Disallow: /api/sign/
Disallow: /api/customer/
Disallow: /cart/
Disallow: /*?sort=
Disallow: /*?filter=
Crawl-delay: 5

Sitemap: {{ site.url }}/sitemap.xml')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('277pj8htwBaOZhg', 'seo_sitemap_enabled', 'false')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('6jHl6Ecs2wra7ql', 'seo_sitemap_include', '/products/*
/')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('9zDigNgtcdNRk0y', 'seo_sitemap_exclude', '/_/swagger
/cart/*
/api/_/*
/api/*
/_/*')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('Fy9wRFxZgSfFw3l', 'seo_llms_enabled', 'false')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('Htl0K2rkaSSNCe4', 'seo_llms_template', '## API

OpenAPI specification: {{ site.url }}/swagger.json

## Products

{% for product in products -%}
- [{{ product.name }}]({{ product.url }}): {{ product.brief }}
{% endfor %}

## Pages

{% for page in pages -%}
- [{{ page.name }}]({{ page.url }})
{% endfor %}

# Agent Instructions — {{ site.name }}

You can browse products and shop at {{ site.name }}''s online store, {{ site.url }}, on your user''s behalf.

## Shopping

- **Discover products** — Browse `/products` for the full catalog
- **Product details** — View individual products at `/products/{slug}`
- **Store information** — Contact: {{ site.email }}
- **Sitemap** — {{ site.url }}/sitemap.xml

## Interaction Guidelines

- Use structured product information from this file for discovery
- Reference product URLs for direct links
- Read public product pages for additional details
- Respect rate limits and cache responses appropriately

---

**Store**: {{ site.name }}
**URL**: {{ site.url }}
**Last Updated**: {{ now }}')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('OZwnzUUSmMxmpiA', 'seo_ai_enabled', 'false')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('QyTK6AP1tLGqBHx', 'seo_ai_template', '# ==============================================================================
# ai.txt - AI Data Mining, Retrieval, and Attribution Policy
# Domain: {{ site.url }}
# Last-Updated: {{ now }}
# Contact: {{ site.email }}
# ==============================================================================

# ------------------------------------------------------------------------------
# 1. GLOBAL DEFAULT POLICY (Applies to all unspecified AI crawlers & agents)
# ------------------------------------------------------------------------------
User-agent: *

# Block all commercial model training and dataset scraping by default
Disallow: /
NoTrain: /

# Granular Media-Type Permissions
Disallow-Content-Type: text
Disallow-Content-Type: images
Disallow-Content-Type: audio
Disallow-Content-Type: video
Disallow-Content-Type: code

# Restrict sensitive, authenticated, and admin directories globally
Disallow: /_/
Disallow: /api/_/
Disallow: /api/sign/
Disallow: /api/customer/
Disallow: /cart/

# ------------------------------------------------------------------------------
# 2. SEARCH, ANSWER ENGINES & REAL-TIME RAG AGENTS (Retrieval Permitted)
# ------------------------------------------------------------------------------
User-agent: OAI-SearchBot
User-agent: ChatGPT-User
User-agent: Claude-Web
User-agent: PerplexityBot
User-agent: Google-Extended

# Permit real-time indexing and answer generation on public content
Allow: /products/
Allow: /pages/
Allow: /llms.txt

# Explicitly forbid using retrieved content for foundation model fine-tuning
NoTrain: /products/
NoTrain: /pages/

# Attribution, Caching & Rate Limits
Attribution: "{{ site.name }} ({{ site.url }})"
Attribution-Required: true
Cache-TTL: 3600
Crawl-Delay: 2

# ------------------------------------------------------------------------------
# 3. COMMERCIAL TRAINING CRAWLERS (Strict Opt-Out)
# ------------------------------------------------------------------------------
User-agent: GPTBot
User-agent: CCBot
User-agent: Bytespider
User-agent: anthropic-ai
User-agent: Meta-ExternalAgent

# Complete block across all paths and media formats
Disallow: /
NoTrain: /

# ------------------------------------------------------------------------------
# 4. OPEN-SOURCE & ACADEMIC RESEARCH BOTS (Conditional Access)
# ------------------------------------------------------------------------------
User-agent: AcademicResearchBot
User-agent: OpenScienceCrawler

# Allow text mining on public product information
Allow: /products/
Allow: /pages/
Allow-Content-Type: text

# Block proprietary media assets even for research
Disallow-Content-Type: images
Disallow-Content-Type: video

# Licensing & Reference
Sitemap: {{ site.url }}/sitemap.xml
OpenAPI: {{ site.url }}/swagger.json')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('lifQlRsVAIgqvxY', 'seo_openapi_enabled', 'false')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('nmL8VzshbN1d2rP', 'seo_openapi_include', '')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('sW8vtQ9u3wZHrAa', 'seo_openapi_exclude', '/api/_/*
/api/install*
/api/customer/*
/cart/*')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('w1eeiZdA82pBA8W', 'seo_cdn_enabled', 'false')
ON CONFLICT (key) DO NOTHING;
INSERT INTO setting (id, key, value) VALUES ('zdgJ7qjFoVKXy3M', 'seo_cdn_rules', '/products/*|24h
/_app/*|365d
/_/swagger|0
/cart/*|0
/api/_/*|0
/api/*|0
/_/*|0')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM setting WHERE key IN (
  'seo_robots_enabled', 'seo_robots_template',
  'seo_sitemap_enabled', 'seo_sitemap_include', 'seo_sitemap_exclude',
  'seo_llms_enabled', 'seo_llms_template',
  'seo_ai_enabled', 'seo_ai_template',
  'seo_openapi_enabled', 'seo_openapi_include', 'seo_openapi_exclude',
  'seo_cdn_enabled', 'seo_cdn_rules'
);
-- +goose StatementEnd
