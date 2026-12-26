package http

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/platform/http/httputil"
)

// CustomHTTPErrorHandler translates domain errors, Echo HTTPErrors, and unexpected panics/failures
// into uniform JSON responses without exposing internal error messages on HTTP 500 responses.
func CustomHTTPErrorHandler(c *echo.Context, err error) {
	if err == nil {
		return
	}

	if eRes, ok := c.Response().(*echo.Response); ok && eRes.Committed {
		return
	}

	status, msg := httputil.ResolveError(err, httputil.DefaultInternalErrorMessage)
	if status >= http.StatusInternalServerError {
		slog.Error("Unhandled HTTP request error",
			"method", c.Request().Method,
			"uri", c.Request().RequestURI,
			"status", status,
			"error", err,
		)
	}

	if c.Request().Method == http.MethodHead {
		_ = c.NoContent(status)
		return
	}

	_ = c.JSON(status, httputil.ErrorResponse{Message: msg})
}
