package notifications

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/platform/http/httputil"
)

// Handler groups notification endpoints.
type Handler struct {
	service Service
}

// NewHandler creates a new notification Handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// ListNotifications handles GET /v1/notifications
func (h *Handler) ListNotifications(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	unreadOnly := c.QueryParam("unread") == "true"

	notifs, err := h.service.GetNotifications(c.Request().Context(), storeID, unreadOnly)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching notifications")
	}

	return c.JSON(http.StatusOK, notifs)
}

// MarkAsRead handles PATCH /v1/notifications/:id/read
func (h *Handler) MarkAsRead(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid notification id")
	if !ok {
		return err
	}

	if err := h.service.MarkNotificationAsRead(c.Request().Context(), storeID, id); err != nil {
		return httputil.WriteError(c, err, "error updating notification")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "notification marked as read"})
}

// RegisterHandlers mounts notification endpoints.
func RegisterHandlers(g *echo.Group, h *Handler) {
	g.GET("/notifications", h.ListNotifications)
	g.PATCH("/notifications/:id/read", h.MarkAsRead)
}
