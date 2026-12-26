package dashboard

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/platform/http/httputil"
)

// Handler groups dashboard endpoints.
type Handler struct {
	service Service
}

// NewHandler creates a new dashboard Handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GetMetrics handles GET /v1/dashboard/metrics
func (h *Handler) GetMetrics(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	metrics, err := h.service.GetDashboardMetrics(c.Request().Context(), storeID)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching metrics")
	}

	return c.JSON(http.StatusOK, metrics)
}

// RegisterHandlers mounts dashboard routes.
func RegisterHandlers(g *echo.Group, h *Handler) {
	g.GET("/dashboard/metrics", h.GetMetrics)
}
