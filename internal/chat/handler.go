package chat

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/platform/http/httputil"
)

// Handler groups chat endpoints.
type Handler struct {
	service Service
}

// NewHandler creates a new chat Handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// ProcessMessage handles POST /v1/conversations/message
func (h *Handler) ProcessMessage(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	var req MessageRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request payload"); !ok {
		return err
	}

	// Security: Override StoreID with resolved authenticated StoreID to prevent cross-tenant impersonation
	req.StoreID = storeID

	res, err := h.service.ProcessMessage(c.Request().Context(), &req)
	if err != nil {
		return httputil.WriteError(c, err, "error processing message")
	}

	return c.JSON(http.StatusOK, res)
}

// RegisterHandlers mounts chat endpoints.
func RegisterHandlers(g *echo.Group, h *Handler) {
	g.POST("/conversations/message", h.ProcessMessage)
}
