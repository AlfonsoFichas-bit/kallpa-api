package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
)

type fakeUserRepo struct {
	user *domain.User
}

func (f *fakeUserRepo) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	if f.user != nil && f.user.Email == email {
		return f.user, nil
	}
	return nil, nil
}

func (f *fakeUserRepo) FindByID(ctx context.Context, id int64) (*domain.User, error) {
	if f.user != nil && f.user.ID == id {
		return f.user, nil
	}
	return nil, nil
}

func (f *fakeUserRepo) Create(ctx context.Context, user *domain.User) error {
	f.user = user
	return nil
}

func newAuthService(t *testing.T, secret string) auth.AuthService {
	t.Helper()
	repo := &fakeUserRepo{}
	svc := auth.NewService(repo, secret)
	hash, err := svc.HashPassword("password123")
	assert.NoError(t, err)
	repo.user = &domain.User{
		ID:           1,
		Email:        "user@example.com",
		PasswordHash: hash,
		Role:         domain.RoleStoreOwner,
	}
	return svc
}

func TestAuthMiddleware_MissingHeader(t *testing.T) {
	svc := newAuthService(t, "secret")
	mw := auth.AuthMiddleware(svc, "")

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
	err := (mw(handler))(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthMiddleware_InvalidFormat(t *testing.T) {
	svc := newAuthService(t, "secret")
	mw := auth.AuthMiddleware(svc, "")

	cases := []string{"Bearer", "Token abc", "Bearer a b c"}
	for _, h := range cases {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", h)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		handler := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
		err := (mw(handler))(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "header=%s", h)
	}
}

func TestAuthMiddleware_InvalidToken(t *testing.T) {
	svc := newAuthService(t, "secret")
	mw := auth.AuthMiddleware(svc, "")

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer not-a-valid-token")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
	err := (mw(handler))(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthMiddleware_ServiceToken(t *testing.T) {
	svc := newAuthService(t, "secret")
	const serviceToken = "internal-service-token"
	mw := auth.AuthMiddleware(svc, serviceToken)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+serviceToken)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	called := false
	handler := func(c *echo.Context) error {
		called = true
		claims, ok := c.Get(auth.ContextKeyUser).(*auth.CustomClaims)
		assert.True(t, ok)
		assert.NotNil(t, claims)
		assert.Equal(t, domain.RoleStoreOwner, claims.Role)
		return c.NoContent(http.StatusOK)
	}
	err := (mw(handler))(c)

	assert.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestAuthMiddleware_ValidToken(t *testing.T) {
	secret := "secret"
	svc := newAuthService(t, secret)
	tokens, err := svc.Login(context.Background(), "user@example.com", "password123")
	assert.NoError(t, err)
	assert.NotNil(t, tokens)

	mw := auth.AuthMiddleware(svc, "")

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	called := false
	handler := func(c *echo.Context) error {
		called = true
		claims, ok := c.Get(auth.ContextKeyUser).(*auth.CustomClaims)
		assert.True(t, ok)
		assert.NotNil(t, claims)
		assert.Equal(t, int64(1), claims.UserID)
		assert.Equal(t, "access", claims.Type)
		return c.NoContent(http.StatusOK)
	}
	err = (mw(handler))(c)

	assert.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireRole_Allowed(t *testing.T) {
	mw := auth.RequireRole(domain.RoleStoreOwner, domain.RoleSuperadmin)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set(auth.ContextKeyUser, &auth.CustomClaims{Role: domain.RoleStoreOwner})

	called := false
	handler := func(c *echo.Context) error {
		called = true
		return c.NoContent(http.StatusOK)
	}
	err := (mw(handler))(c)

	assert.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRequireRole_Forbidden(t *testing.T) {
	mw := auth.RequireRole(domain.RoleSuperadmin)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set(auth.ContextKeyUser, &auth.CustomClaims{Role: domain.RoleSalesAgent})

	handler := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
	err := (mw(handler))(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRequireRole_NoClaims(t *testing.T) {
	mw := auth.RequireRole(domain.RoleSuperadmin)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	handler := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
	err := (mw(handler))(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthMiddleware_ServiceTokenMultiStoreAndValidation(t *testing.T) {
	svc := newAuthService(t, "secret")
	const serviceToken = "internal-service-token"
	mw := auth.AuthMiddleware(svc, serviceToken)

	t.Run("explicit X-Store-ID selects target store", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+serviceToken)
		req.Header.Set(auth.HeaderStoreID, "42")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		var resolvedStoreID int64
		err := (mw(func(c *echo.Context) error {
			claims := auth.GetUserClaims(c)
			if assert.NotNil(t, claims) && assert.NotNil(t, claims.StoreID) {
				resolvedStoreID = *claims.StoreID
			}
			return c.NoContent(http.StatusOK)
		}))(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, int64(42), resolvedStoreID)
	})

	t.Run("invalid X-Store-ID rejected with 400", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+serviceToken)
		req.Header.Set(auth.HeaderStoreID, "0")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		called := false
		err := (mw(func(c *echo.Context) error {
			called = true
			return c.NoContent(http.StatusOK)
		}))(c)

		assert.NoError(t, err)
		assert.False(t, called)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestResolveStoreID(t *testing.T) {
	e := echo.New()

	t.Run("superadmin without StoreID resolves X-Store-ID header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/products", nil)
		req.Header.Set(auth.HeaderStoreID, "7")
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{Role: domain.RoleSuperadmin, StoreID: nil})

		storeID, err := auth.ResolveStoreID(c)
		assert.NoError(t, err)
		assert.Equal(t, int64(7), storeID)
	})

	t.Run("superadmin without StoreID resolves store_id query param", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/products?store_id=9", nil)
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{Role: domain.RoleSuperadmin, StoreID: nil})

		storeID, err := auth.ResolveStoreID(c)
		assert.NoError(t, err)
		assert.Equal(t, int64(9), storeID)
	})

	t.Run("superadmin without StoreID or selector returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/products", nil)
		c := e.NewContext(req, httptest.NewRecorder())
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{Role: domain.RoleSuperadmin, StoreID: nil})

		_, err := auth.ResolveStoreID(c)
		assert.ErrorIs(t, err, auth.ErrSuperadminStoreRequired)
		status, _ := auth.StoreContextHTTPError(err)
		assert.Equal(t, http.StatusBadRequest, status)
	})

	t.Run("tenant user attempting cross-store X-Store-ID gets 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/products", nil)
		req.Header.Set(auth.HeaderStoreID, "2")
		c := e.NewContext(req, httptest.NewRecorder())
		ownStore := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{Role: domain.RoleStoreOwner, StoreID: &ownStore})

		_, err := auth.ResolveStoreID(c)
		assert.ErrorIs(t, err, auth.ErrCrossStoreForbidden)
		status, _ := auth.StoreContextHTTPError(err)
		assert.Equal(t, http.StatusForbidden, status)
	})
}
