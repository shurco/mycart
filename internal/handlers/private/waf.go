package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/internal/waf"
	"github.com/shurco/mycart/pkg/logging"
	"github.com/shurco/mycart/pkg/webutil"
)

// wafManager returns the running manager, or answers 503 itself and returns nil
// when the application started without one.
func wafManager(c fiber.Ctx) *waf.Manager {
	m := waf.Default()
	if m == nil {
		_ = webutil.Response(c, fiber.StatusServiceUnavailable, "waf is not available", nil)
	}
	return m
}

// wafError maps the manager's sentinel errors to HTTP answers.
func wafError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, waf.ErrInvalidConfig), errors.Is(err, waf.ErrInvalidList), errors.Is(err, waf.ErrDownload):
		return webutil.Response(c, fiber.StatusUnprocessableEntity, "invalid", err.Error())
	case errors.Is(err, waf.ErrInvalidKind), errors.Is(err, waf.ErrInvalidURL):
		return webutil.StatusBadRequest(c, err.Error())
	case errors.Is(err, waf.ErrSourceNotFound):
		return webutil.StatusNotFound(c)
	case errors.Is(err, waf.ErrSourceExists), errors.Is(err, waf.ErrWouldLockOut), errors.Is(err, waf.ErrPathLockOut):
		return webutil.Response(c, fiber.StatusConflict, "conflict", err.Error())
	}
	logging.New().ErrorStack(err)
	return webutil.StatusInternalServerError(c)
}

// UpdateWAFSettings saves the WAF setting group and applies it at once.
//
// @Summary      Update WAF settings
// @Description  Save the WAF settings (enabled, mode, rule set, paranoia level, refresh interval) and reload the engine
// @Tags         WAF
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body models.WAF true "WAF settings"
// @Success      200 {object} webutil.HTTPResponse "Settings saved"
// @Failure      400 {object} webutil.HTTPResponse "Validation error"
// @Failure      422 {object} webutil.HTTPResponse "Saved, but the engine could not load"
// @Router       /api/_/settings/waf [patch]
func UpdateWAFSettings(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}

	req := &models.WAF{}
	if err := c.Bind().Body(req); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	if err := req.Validate(); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	norm := req.Normalized()
	norm.Enabled = req.Enabled

	if err := queries.DB().UpdateSettingByGroup(c.Context(), &norm); err != nil {
		logging.New().ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	if err := m.Apply(c.Context()); err != nil {
		return webutil.Response(c, fiber.StatusUnprocessableEntity, "settings saved, WAF failed to load", err.Error())
	}
	return webutil.Response(c, fiber.StatusOK, "WAF settings updated", nil)
}

// WAFReview returns the full audit snapshot.
//
// @Summary      WAF review
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse{result=waf.ReviewData} "Review"
// @Router       /api/_/settings/waf/review [get]
func WAFReview(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	data, err := m.Review(c.Context())
	if err != nil {
		logging.New().ErrorStack(err)
		return webutil.StatusInternalServerError(c)
	}
	return webutil.Response(c, fiber.StatusOK, "WAF review", data)
}

// WAFStatus reports whether the WAF is running.
//
// @Summary      WAF status
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse{result=waf.Status} "Status"
// @Router       /api/_/settings/waf/status [get]
func WAFStatus(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	return webutil.Response(c, fiber.StatusOK, "WAF status", m.Status())
}

// wafConfigBody is the request and response body of the config endpoints.
type wafConfigBody struct {
	Config string `json:"config"`
}

// WAFConfig returns the operator's rules file.
//
// @Summary      Get WAF rules file
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse "custom.conf"
// @Router       /api/_/settings/waf/config [get]
func WAFConfig(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	text, err := m.Config()
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "WAF config", wafConfigBody{Config: text})
}

// SaveWAFConfig replaces the operator's rules file after checking it compiles.
//
// @Summary      Save WAF rules file
// @Description  Validates the file by compiling it with the current settings; on error nothing changes
// @Tags         WAF
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body wafConfigBody true "Rules"
// @Success      200 {object} webutil.HTTPResponse "Saved"
// @Failure      422 {object} webutil.HTTPResponse "Rules rejected"
// @Router       /api/_/settings/waf/config [put]
func SaveWAFConfig(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	req := &wafConfigBody{}
	if err := c.Bind().Body(req); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	if err := m.SaveConfig(c.Context(), req.Config); err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "WAF config saved", nil)
}

// WAFIPLists returns the allow and block list sources.
//
// @Summary      Get WAF IP lists
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse{result=models.WAFIPLists} "Sources"
// @Router       /api/_/settings/waf/iplists [get]
func WAFIPLists(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	lists, err := m.IPLists(c.Context())
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "WAF IP lists", lists)
}

// wafSourceBody is the request body for adding a list URL.
type wafSourceBody struct {
	URL string `json:"url"`
}

// AddWAFIPSource adds a list URL and downloads it.
//
// @Summary      Add WAF IP list URL
// @Description  kind is allow or block. The list is downloaded immediately; the allow list overrides the block list.
// @Tags         WAF
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        kind    path string        true "allow or block"
// @Param        request body wafSourceBody true "List URL"
// @Success      200 {object} webutil.HTTPResponse{result=models.WAFIPSource} "Added"
// @Failure      409 {object} webutil.HTTPResponse "Already added, or the list would block you"
// @Failure      422 {object} webutil.HTTPResponse "Download failed or not an IP list"
// @Router       /api/_/settings/waf/iplists/{kind} [post]
func AddWAFIPSource(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	req := &wafSourceBody{}
	if err := c.Bind().Body(req); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	src, err := m.AddSource(c.Context(), c.Params("kind"), req.URL, c.IP())
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "IP list added", src)
}

// DeleteWAFIPSource removes a list URL.
//
// @Summary      Remove WAF IP list URL
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Param        kind path string true "allow or block"
// @Param        id   path string true "Source id"
// @Success      200 {object} webutil.HTTPResponse "Removed"
// @Failure      404 {object} webutil.HTTPResponse "No such source"
// @Router       /api/_/settings/waf/iplists/{kind}/{id} [delete]
func DeleteWAFIPSource(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	if err := m.RemoveSource(c.Context(), c.Params("kind"), c.Params("id"), c.IP()); err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "IP list removed", nil)
}

// RefreshWAFIPLists downloads the lists again now.
//
// @Summary      Refresh WAF IP lists
// @Description  Optional query kind=allow|block limits the refresh to one list
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Param        kind query string false "allow or block"
// @Success      200 {object} webutil.HTTPResponse{result=models.WAFIPLists} "Sources after the refresh"
// @Router       /api/_/settings/waf/iplists/refresh [post]
func RefreshWAFIPLists(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	if err := m.Refresh(c.Context(), c.Query("kind"), true); err != nil {
		return wafError(c, err)
	}
	lists, err := m.IPLists(c.Context())
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "IP lists refreshed", lists)
}

// wafPathRuleBody is the request body for adding a path rule.
type wafPathRuleBody struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	Msg  string `json:"msg,omitempty"`
}

// WAFPathRules returns the path-scoped IP rules.
//
// @Summary      Get WAF path rules
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse{result=models.WAFIPLists} "Lists with path rules"
// @Router       /api/_/settings/waf/pathrules [get]
func WAFPathRules(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	lists, err := m.IPLists(c.Context())
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "WAF path rules", lists)
}

// AddWAFPathRule adds a path-scoped IP allowlist rule.
//
// @Summary      Add WAF path rule
// @Description  Restricts a URL prefix to IPs from the given list URL
// @Tags         WAF
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body wafPathRuleBody true "Path rule"
// @Success      200 {object} webutil.HTTPResponse{result=models.WAFPathRule} "Added"
// @Failure      409 {object} webutil.HTTPResponse "Already added"
// @Failure      422 {object} webutil.HTTPResponse "Download failed or limit reached"
// @Router       /api/_/settings/waf/pathrules [post]
func AddWAFPathRule(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	req := &wafPathRuleBody{}
	if err := c.Bind().Body(req); err != nil {
		return webutil.StatusBadRequest(c, err.Error())
	}
	rule, err := m.AddPathRule(c.Context(), req.Path, req.URL, req.Msg, c.IP())
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "Path rule added", rule)
}

// DeleteWAFPathRule removes a path rule.
//
// @Summary      Remove WAF path rule
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "Rule id"
// @Success      200 {object} webutil.HTTPResponse "Removed"
// @Failure      404 {object} webutil.HTTPResponse "No such rule"
// @Router       /api/_/settings/waf/pathrules/{id} [delete]
func DeleteWAFPathRule(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	if err := m.RemovePathRule(c.Context(), c.Params("id")); err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "Path rule removed", nil)
}

// RefreshWAFPathRules re-downloads all path rule IP lists.
//
// @Summary      Refresh WAF path rules
// @Tags         WAF
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} webutil.HTTPResponse{result=models.WAFIPLists} "Lists after refresh"
// @Router       /api/_/settings/waf/pathrules/refresh [post]
func RefreshWAFPathRules(c fiber.Ctx) error {
	m := wafManager(c)
	if m == nil {
		return nil
	}
	if err := m.RefreshPathRules(c.Context()); err != nil {
		return wafError(c, err)
	}
	lists, err := m.IPLists(c.Context())
	if err != nil {
		return wafError(c, err)
	}
	return webutil.Response(c, fiber.StatusOK, "Path rules refreshed", lists)
}
