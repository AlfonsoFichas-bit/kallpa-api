package customers

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/platform/http/httputil"
)

// CustomerUpsertRequest holds the payload for upserting a customer.
type CustomerUpsertRequest struct {
	TelegramID int64  `json:"telegram_id" validate:"required"`
	Name       string `json:"name" validate:"required"`
}

// CustomerProfileUpdateRequest holds optional fields for PATCH /v1/customers/:id.
type CustomerProfileUpdateRequest struct {
	FullName *string `json:"full_name,omitempty"`
	Phone    *string `json:"phone,omitempty"`
	Email    *string `json:"email,omitempty" validate:"omitempty,email"`
	Address  *string `json:"address,omitempty"`
}

// CustomerHandler groups customer HTTP endpoints.
type CustomerHandler struct {
	service CustomerService
}

// NewCustomerHandler creates a new CustomerHandler.
func NewCustomerHandler(service CustomerService) *CustomerHandler {
	return &CustomerHandler{service: service}
}

// ListCustomers handles GET /v1/customers
func (h *CustomerHandler) ListCustomers(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	status := c.QueryParam("status")
	if status == "" {
		status = c.QueryParam("filter_status")
	}
	customers, err := h.service.GetCustomers(c.Request().Context(), storeID, status)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching customers")
	}

	return c.JSON(http.StatusOK, customers)
}

// GetCustomer handles GET /v1/customers/:id
func (h *CustomerHandler) GetCustomer(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid customer id")
	if !ok {
		return err
	}

	customer, err := h.service.GetCustomer(c.Request().Context(), storeID, id)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching customer")
	}
	if customer == nil {
		return httputil.WriteError(c, ErrCustomerNotFound, "error fetching customer")
	}

	return c.JSON(http.StatusOK, customer)
}

// UpsertCustomer handles POST /v1/customers
func (h *CustomerHandler) UpsertCustomer(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	var req CustomerUpsertRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}

	customer, err := h.service.UpsertCustomerFromTelegram(c.Request().Context(), storeID, req.TelegramID, req.Name)
	if err != nil {
		return httputil.WriteError(c, err, "error upserting customer")
	}

	return c.JSON(http.StatusOK, customer)
}

// UpdateCustomerProfile handles PATCH /v1/customers/:id
func (h *CustomerHandler) UpdateCustomerProfile(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid customer id")
	if !ok {
		return err
	}

	var req CustomerProfileUpdateRequest
	if ok, err := httputil.BindJSON(c, &req, "invalid request"); !ok {
		return err
	}
	if req.Email != nil {
		trimmed := strings.TrimSpace(*req.Email)
		req.Email = &trimmed
	}
	if ok, err := httputil.ValidateStruct(c, &req); !ok {
		return err
	}

	update := ProfileUpdate{
		FullName: trimOptionalString(req.FullName),
		Phone:    trimOptionalString(req.Phone),
		Email:    trimOptionalString(req.Email),
		Address:  trimOptionalString(req.Address),
	}

	customer, err := h.service.UpdateProfile(c.Request().Context(), storeID, id, update)
	if err != nil {
		return httputil.WriteError(c, err, "error updating customer")
	}
	if customer == nil {
		return httputil.WriteError(c, ErrCustomerNotFound, "error updating customer")
	}

	return c.JSON(http.StatusOK, customer)
}

func trimOptionalString(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	return &trimmed
}

// RegisterHandlers mounts customer routes to the given group.
func RegisterHandlers(g *echo.Group, h *CustomerHandler) {
	g.GET("/customers", h.ListCustomers)
	g.GET("/customers/:id", h.GetCustomer)
	g.POST("/customers", h.UpsertCustomer)
	g.PATCH("/customers/:id", h.UpdateCustomerProfile)
}
