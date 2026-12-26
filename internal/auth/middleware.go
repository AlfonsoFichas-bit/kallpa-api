package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/domain"
)

const (
	// ContextKeyUser is the key used to store claims in Echo context.
	ContextKeyUser = "user_claims"
	// HeaderStoreID is the optional header used by superadmin and internal service tokens to select a target store.
	HeaderStoreID = "X-Store-ID"
)

var (
	// ErrStoreContextRequired indicates no authenticated store context exists on the request.
	ErrStoreContextRequired = domain.NewUnauthorized("store context required")
	// ErrSuperadminStoreRequired indicates a superadmin without a bound store did not specify X-Store-ID or store_id.
	ErrSuperadminStoreRequired = domain.NewValidation("store context required: provide X-Store-ID header or store_id query parameter")
	// ErrInvalidStoreContext indicates X-Store-ID or store_id is not a positive integer.
	ErrInvalidStoreContext = domain.NewValidation("invalid store id")
	// ErrCrossStoreForbidden indicates a tenant-bound user attempted to target a different store.
	ErrCrossStoreForbidden = domain.NewForbidden("forbidden to access another store")
)

// ConstantTimeTokenEquals compares two non-empty secret strings in constant time without leaking length via timing.
func ConstantTimeTokenEquals(provided, expected string) bool {
	if expected == "" || provided == "" {
		return false
	}
	providedHash := sha256.Sum256([]byte(provided))
	expectedHash := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(providedHash[:], expectedHash[:]) == 1
}

// AuthMiddleware creates a middleware to extract and validate JWT or ServiceToken from the Authorization header.
func AuthMiddleware(authService AuthService, serviceToken string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			authHeader := c.Request().Header.Get("Authorization")
			if authHeader == "" {
				return c.JSON(http.StatusUnauthorized, ErrorResponse{Message: "missing authorization header"})
			}

			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
				return c.JSON(http.StatusUnauthorized, ErrorResponse{Message: "invalid authorization header format"})
			}

			tokenStr := parts[1]

			// Evaluate internal service token in constant time before parsing as JWT.
			if serviceToken != "" && ConstantTimeTokenEquals(tokenStr, serviceToken) {
				storeID, explicit, parseErr := parseRequestedStoreID(c)
				if parseErr != nil {
					return c.JSON(http.StatusBadRequest, ErrorResponse{Message: "invalid X-Store-ID"})
				}
				if !explicit {
					storeID = 1
				}
				slog.Debug("Authenticated service token request",
					"store_id", storeID,
					"explicit_store", explicit,
					"uri", c.Request().RequestURI,
				)
				c.Set(ContextKeyUser, &CustomClaims{
					StoreID: &storeID,
					Role:    domain.RoleStoreOwner,
					Type:    "access",
				})
				return next(c)
			}

			claims, err := authService.ValidateToken(tokenStr)
			if err != nil || claims == nil || claims.Type != "access" {
				return c.JSON(http.StatusUnauthorized, ErrorResponse{Message: "invalid or expired token"})
			}

			c.Set(ContextKeyUser, claims)
			return next(c)
		}
	}
}

// RequireRole creates a middleware helper to enforce specific roles.
func RequireRole(allowedRoles ...domain.UserRole) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			claims, ok := c.Get(ContextKeyUser).(*CustomClaims)
			if !ok || claims == nil {
				return c.JSON(http.StatusUnauthorized, ErrorResponse{Message: "user context not found"})
			}

			isAllowed := false
			for _, role := range allowedRoles {
				if claims.Role == role {
					isAllowed = true
					break
				}
			}

			if !isAllowed {
				return c.JSON(http.StatusForbidden, ErrorResponse{Message: "insufficient role"})
			}

			return next(c)
		}
	}
}

// GetUserClaims retrieves the user claims extracted from context.
func GetUserClaims(c *echo.Context) *CustomClaims {
	claims, _ := c.Get(ContextKeyUser).(*CustomClaims)
	return claims
}

// ResolveStoreID determines the effective tenant store ID for the current request.
// Tenant-bound users (store_owner, sales_agent) are strictly locked to claims.StoreID,
// while superadmin users may target any store via X-Store-ID header or store_id query param.
func ResolveStoreID(c *echo.Context) (int64, error) {
	claims := GetUserClaims(c)
	if claims == nil {
		return 0, ErrStoreContextRequired
	}

	requestedStoreID, hasExplicitStore, parseErr := parseRequestedStoreID(c)
	if parseErr != nil {
		return 0, ErrInvalidStoreContext
	}

	if claims.Role == domain.RoleSuperadmin {
		if hasExplicitStore {
			return requestedStoreID, nil
		}
		if claims.StoreID != nil && *claims.StoreID > 0 {
			return *claims.StoreID, nil
		}
		return 0, ErrSuperadminStoreRequired
	}

	if claims.StoreID == nil || *claims.StoreID <= 0 {
		return 0, ErrStoreContextRequired
	}

	if hasExplicitStore && requestedStoreID != *claims.StoreID {
		return 0, ErrCrossStoreForbidden
	}

	return *claims.StoreID, nil
}

// StoreContextHTTPError translates a ResolveStoreID error into the appropriate HTTP status code and message.
func StoreContextHTTPError(err error) (status int, message string) {
	switch {
	case errors.Is(err, ErrInvalidStoreContext):
		return http.StatusBadRequest, ErrInvalidStoreContext.Error()
	case errors.Is(err, ErrSuperadminStoreRequired):
		return http.StatusBadRequest, ErrSuperadminStoreRequired.Error()
	case errors.Is(err, ErrCrossStoreForbidden):
		return http.StatusForbidden, ErrCrossStoreForbidden.Error()
	default:
		return http.StatusUnauthorized, ErrStoreContextRequired.Error()
	}
}

func parseRequestedStoreID(c *echo.Context) (storeID int64, explicit bool, err error) {
	raw := strings.TrimSpace(c.Request().Header.Get(HeaderStoreID))
	if raw == "" {
		raw = strings.TrimSpace(c.QueryParam("store_id"))
	}
	if raw == "" {
		return 0, false, nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, true, ErrInvalidStoreContext
	}
	return parsed, true, nil
}
