package handlers

import (
	"fmt"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/pkg/logging"
	"github.com/shurco/mycart/pkg/s3"
	"github.com/shurco/mycart/pkg/webutil"
)

// TestS3Config verifies that the configured S3 credentials can reach the bucket.
//
// @Summary      Test S3 storage connection
// @Tags         Settings
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse "Connection successful"
// @Failure      400 {object} webutil.HTTPResponse "S3 not enabled"
// @Failure      500 {object} webutil.HTTPResponse "Connection failed"
// @Router       /api/_/test/storage [post]
func TestS3Config(c fiber.Ctx) error {
	log := logging.New()
	db := queries.DB()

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

	if err := client.TestConnection(c.Context()); err != nil {
		log.ErrorStack(err)
		return webutil.StatusBadRequest(c, err.Error())
	}

	return webutil.Response(c, fiber.StatusOK, "connection successful", nil)
}

// UploadEditorImage handles image uploads triggered from the Tiptap editor
// toolbar. When S3 storage is enabled it uploads to the configured bucket;
// otherwise it saves the file locally and returns a /uploads/… URL.
//
// @Summary      Upload an inline editor image
// @Tags         Content
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        document formData file true "Image file (PNG or JPEG)"
// @Success      200 {object} webutil.HTTPResponse{result=map[string]string} "url key contains the public image URL"
// @Failure      400 {object} webutil.HTTPResponse "Invalid file"
// @Failure      500 {object} webutil.HTTPResponse "Internal server error"
// @Router       /api/_/image/upload [post]
func UploadEditorImage(c fiber.Ctx) error {
	log := logging.New()

	file, err := c.FormFile("document")
	if err != nil {
		return webutil.StatusBadRequest(c, "document file required")
	}

	if msg, err := checkImageUpload(file); msg != "" {
		return webutil.StatusBadRequest(c, msg)
	} else if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	fileUUID, fileExt, _ := generateFileName(file.Filename)

	db := queries.DB()
	s3cfg, err := queries.GetSettingByGroup[models.S3](c.Context(), db)
	if err != nil {
		log.ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}

	var publicURL string

	if s3cfg.Enabled {
		client, err := s3.New(s3.Config(*s3cfg))
		if err != nil {
			log.ErrorStack(err)
			return webutil.StatusInternalServerError(c)
		}

		mimeType, err := sniffMIMEType(file)
		if err != nil {
			log.ErrorStack(err)
			return webutil.StatusInternalServerError(c)
		}

		src, err := file.Open()
		if err != nil {
			log.ErrorStack(err)
			return webutil.StatusInternalServerError(c)
		}
		defer func() { _ = src.Close() }()

		key := fmt.Sprintf("editor/%s.%s", fileUUID, fileExt)
		publicURL, err = client.Upload(c.Context(), key, src, mimeType)
		if err != nil {
			log.ErrorStack(err)
			return webutil.StatusInternalServerError(c)
		}
	} else {
		filePath := fmt.Sprintf("%s/%s.%s", dirUploads, fileUUID, fileExt)
		if err := saveFile(file, filePath); err != nil {
			log.ErrorStack(err)
			return webutil.StatusInternalServerError(c)
		}
		publicURL = fmt.Sprintf("/uploads/%s.%s", fileUUID, fileExt)
	}

	return webutil.Response(c, fiber.StatusOK, "image uploaded", map[string]string{"url": publicURL})
}
