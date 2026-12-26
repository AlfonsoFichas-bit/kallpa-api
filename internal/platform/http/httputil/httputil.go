package httputil

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
)

// DefaultInternalErrorMessage is the generic client-safe message emitted for unexpected HTTP 500 errors.
const DefaultInternalErrorMessage = "internal server error"

// ErrorResponse represents the standard JSON error payload across all REST endpoints.
type ErrorResponse struct {
	Message string `json:"message"`
}

// ResolveError maps a domain or Echo error into an HTTP status code and a client-safe message.
// Unexpected internal errors never expose raw err.Error() strings to clients.
func ResolveError(err error, fallbackInternalMessage string) (status int, message string) {
	fallback := strings.TrimSpace(fallbackInternalMessage)
	if fallback == "" {
		fallback = DefaultInternalErrorMessage
	}
	if err == nil {
		return http.StatusOK, ""
	}

	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) {
		code := httpErr.Code
		if code <= 0 {
			code = http.StatusInternalServerError
		}
		if code >= http.StatusInternalServerError {
			return code, fallback
		}
		msg := strings.TrimSpace(httpErr.Message)
		if msg == "" {
			msg = strings.ToLower(http.StatusText(code))
		}
		return code, msg
	}

	switch {
	case errors.Is(err, domain.ErrValidation):
		return http.StatusBadRequest, nonEmptyErrorMessage(err, "validation failed")
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, nonEmptyErrorMessage(err, "unauthorized")
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, nonEmptyErrorMessage(err, "forbidden")
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, nonEmptyErrorMessage(err, "resource not found")
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, nonEmptyErrorMessage(err, "resource conflict")
	default:
		return http.StatusInternalServerError, fallback
	}
}

// WriteError writes a standardized JSON error response mapped from err without leaking internal details on 500s.
func WriteError(c *echo.Context, err error, fallbackInternalMessage string) error {
	status, msg := ResolveError(err, fallbackInternalMessage)
	return c.JSON(status, ErrorResponse{Message: msg})
}

// RequireStoreID resolves the effective multi-tenant StoreID from the authenticated Echo context.
// When resolution fails, it writes the corresponding 400/401/403 JSON response and returns ok=false.
func RequireStoreID(c *echo.Context) (storeID int64, ok bool, err error) {
	storeID, err = auth.ResolveStoreID(c)
	if err != nil {
		return 0, false, WriteError(c, err, "unauthorized")
	}
	return storeID, true, nil
}

// ParseIDParam parses a signed 64-bit integer path parameter (e.g. ":id").
// On parse error, it writes a 400 Bad Request JSON response with invalidMessage and returns ok=false.
func ParseIDParam(c *echo.Context, paramName, invalidMessage string) (id int64, ok bool, err error) {
	id, err = strconv.ParseInt(c.Param(paramName), 10, 64)
	if err != nil {
		if strings.TrimSpace(invalidMessage) == "" {
			invalidMessage = "invalid id"
		}
		return 0, false, c.JSON(http.StatusBadRequest, ErrorResponse{Message: invalidMessage})
	}
	return id, true, nil
}

// BindJSON binds the incoming JSON payload into dst and writes a 400 response with invalidBindMessage on failure.
func BindJSON(c *echo.Context, dst any, invalidBindMessage string) (bool, error) {
	if err := c.Bind(dst); err != nil {
		if strings.TrimSpace(invalidBindMessage) == "" {
			invalidBindMessage = "invalid request"
		}
		return false, c.JSON(http.StatusBadRequest, ErrorResponse{Message: invalidBindMessage})
	}
	return true, nil
}

// ValidateStruct validates dst when an Echo Validator is configured on the router,
// writing a 400 "validation failed" JSON response on failure. It is safe when Echo.Validator is nil.
func ValidateStruct(c *echo.Context, dst any) (bool, error) {
	if e := c.Echo(); e != nil && e.Validator != nil {
		if err := e.Validator.Validate(dst); err != nil {
			return false, c.JSON(http.StatusBadRequest, ErrorResponse{Message: "validation failed"})
		}
	}
	return true, nil
}

// BindAndValidate binds the JSON request body into dst and executes struct validation safely.
func BindAndValidate(c *echo.Context, dst any, invalidBindMessage string) (bool, error) {
	if ok, err := BindJSON(c, dst, invalidBindMessage); !ok {
		return false, err
	}
	return ValidateStruct(c, dst)
}

func nonEmptyErrorMessage(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	if msg := strings.TrimSpace(err.Error()); msg != "" {
		return msg
	}
	return fallback
}
