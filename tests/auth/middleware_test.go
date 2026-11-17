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
