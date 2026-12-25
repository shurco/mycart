package handlers

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/pkg/logging"
	"github.com/shurco/mycart/pkg/s3"
	"github.com/shurco/mycart/pkg/webutil"
)

// uploadsImgRe matches /uploads/{uuid}.{ext} paths embedded in product descriptions.
var uploadsImgRe = regexp.MustCompile(`/uploads/([0-9a-f-]{36})\.(png|jpg|jpeg)`)

// CheckImageSync counts product gallery images and description images not yet synced to S3.
//
// @Summary      Check image sync status
// @Tags         Settings
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse "Counts of unsynced gallery and description images"
// @Failure      400 {object} webutil.HTTPResponse "S3 not enabled"
// @Failure      500 {object} webutil.HTTPResponse "Internal server error"
// @Router       /api/_/image/sync/status [get]
func CheckImageSync(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	s3cfg, err := queries.GetSettingByGroup[models.S3](c.Context(), db)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	if !s3cfg.Enabled {
		return webutil.StatusBadRequest(c, "S3 storage is not enabled")
	}

	unsyncedGallery, err := db.UnsyncedProductImages(c.Context())
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	descs, err := db.ProductDescriptions(c.Context())
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	descCount := 0
	for _, d := range descs {
		descCount += len(uploadsImgRe.FindAllString(d.Desc, -1))
	}

	return webutil.Response(c, fiber.StatusOK, "sync status", map[string]int{
		"gallery":     len(unsyncedGallery),
		"description": descCount,
	})
}

// RunImageSync uploads all unsynced product gallery and description images to S3.
//
// @Summary      Sync images to S3
// @Tags         Settings
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse "Counts of synced and failed images"
// @Failure      400 {object} webutil.HTTPResponse "S3 not enabled"
// @Failure      500 {object} webutil.HTTPResponse "Internal server error"
// @Router       /api/_/image/sync [post]
func RunImageSync(c fiber.Ctx) error {
	db := queries.DB()
	log := logging.New()

	s3cfg, err := queries.GetSettingByGroup[models.S3](c.Context(), db)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	if !s3cfg.Enabled {
		return webutil.StatusBadRequest(c, "S3 storage is not enabled")
	}

	client, err := s3.New(s3.Config(*s3cfg))
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	synced, failed := 0, 0

	unsyncedGallery, err := db.UnsyncedProductImages(c.Context())
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	for _, img := range unsyncedGallery {
		if err := syncGalleryImage(c, db, client, img); err != nil {
			log.ErrorStack(err)
			failed++
		} else {
			synced++
		}
	}

	descs, err := db.ProductDescriptions(c.Context())
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	for _, d := range descs {
		newDesc, s, f := syncDescriptionImages(c, client, d.Desc)
		synced += s
		failed += f
		if newDesc != d.Desc {
			if err := db.UpdateProductDescription(c.Context(), d.ID, newDesc); err != nil {
				log.ErrorStack(err)
			}
		}
	}

	return webutil.Response(c, fiber.StatusOK, "sync complete", map[string]int{
		"synced": synced,
		"failed": failed,
	})
}

func syncGalleryImage(c fiber.Ctx, db *queries.Base, client *s3.Client, img queries.UnsyncedImage) error {
	path := fmt.Sprintf("./lc_uploads/%s.%s", img.Name, img.Ext)
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	key := fmt.Sprintf("products/%s.%s", img.Name, img.Ext)
	url, err := client.Upload(c.Context(), key, f, "image/"+img.Ext)
	if err != nil {
		return err
	}
	return db.UpdateImageURL(c.Context(), img.ID, url)
}

func syncDescriptionImages(c fiber.Ctx, client *s3.Client, desc string) (newDesc string, synced, failed int) {
	newDesc = desc
	for _, match := range uploadsImgRe.FindAllString(desc, -1) {
		subs := uploadsImgRe.FindStringSubmatch(match)
		if len(subs) < 3 {
			continue
		}
		uuid, ext := subs[1], subs[2]
		path := fmt.Sprintf("./lc_uploads/%s.%s", uuid, ext)
		if err := func() error {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			key := fmt.Sprintf("descriptions/%s.%s", uuid, ext)
			url, err := client.Upload(c.Context(), key, f, "image/"+ext)
			if err != nil {
				return err
			}
			newDesc = strings.ReplaceAll(newDesc, match, url)
			return nil
		}(); err != nil {
			failed++
		} else {
			synced++
		}
	}
	return newDesc, synced, failed
}
