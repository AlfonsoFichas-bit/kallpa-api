package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"kallpa-api/internal/app"
	"kallpa-api/internal/auth"
	"kallpa-api/internal/config"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/platform/db"
)

var (
	testDB     *gorm.DB
	testRouter *echo.Echo
	cfg        *config.Config
)

func TestMain(m *testing.M) {
	cfg = &config.Config{
		DBName:    "file::memory:?cache=shared",
		Port:      "8080",
		LogLevel:  "error",
		JWTSecret: "testsecret",
	}

	database, err := db.Init(cfg.DBName)
	if err != nil {
		os.Exit(1)
	}
	testDB = database

	_ = testDB.AutoMigrate(
		&domain.User{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.TelegramIdentity{},
		&domain.Customer{},
		&domain.Order{},
		&domain.OrderItem{},
		&domain.DeliveryZone{},
		&domain.ChatSession{},
		&domain.AiLog{},
		&domain.Notification{},
		&domain.Store{},
	)

	testRouter = app.NewRouter(testDB, cfg)

	// Add a dummy protected route for testing
	authService := auth.NewService(auth.NewUserRepository(testDB), cfg.JWTSecret)
	protectedGroup := testRouter.Group("/v1/protected")
	protectedGroup.Use(auth.AuthMiddleware(authService, ""))
	protectedGroup.GET("/admin-only", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "success"})
	}, auth.RequireRole(domain.RoleSuperadmin))

	code := m.Run()

	os.Exit(code)
}

func setupTestUser(t *testing.T, email, password string, role domain.UserRole) *domain.User {
	testDB.Exec("DELETE FROM users") // clean up
	authService := auth.NewService(auth.NewUserRepository(testDB), cfg.JWTSecret)
	hash, _ := authService.HashPassword(password)

	user := &domain.User{
		Name:         "Test User",
		Email:        email,
		PasswordHash: hash,
		Role:         role,
	}
	if err := testDB.Create(user).Error; err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}
	return user
}

func TestIntegration_AuthFlow(t *testing.T) {
	email := "agent@example.com"
	password := "agentpass"
	setupTestUser(t, email, password, domain.RoleSalesAgent)

	// 1. Test Login Success
	loginReq := auth.LoginRequest{
		Email:    email,
		Password: password,
	}
	body, _ := json.Marshal(loginReq)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()

	testRouter.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected login status 200, got %d", rec.Code)
	}

	var tokenRes auth.TokenResponse
	json.Unmarshal(rec.Body.Bytes(), &tokenRes)
	if tokenRes.AccessToken == "" || tokenRes.RefreshToken == "" {
		t.Fatalf("expected both tokens in response")
	}

	// 2. Test Invalid Credentials
	loginReq.Password = "wrong"
	body, _ = json.Marshal(loginReq)
	req = httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec = httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong credentials, got %d", rec.Code)
	}

	// 3. Test Refresh Success
	refreshReq := auth.RefreshRequest{
		RefreshToken: tokenRes.RefreshToken,
	}
	body, _ = json.Marshal(refreshReq)
	req = httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", bytes.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec = httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for refresh, got %d", rec.Code)
	}
	var newTokenRes auth.TokenResponse
	json.Unmarshal(rec.Body.Bytes(), &newTokenRes)
	if newTokenRes.AccessToken == "" {
		t.Errorf("expected new access token")
	}

	// 4. Test Protected Route - Missing Token
	req = httptest.NewRequest(http.MethodGet, "/v1/protected/admin-only", nil)
	rec = httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for missing token on protected route, got %d", rec.Code)
	}

	// 5. Test Protected Route - Insufficient Role
	req = httptest.NewRequest(http.MethodGet, "/v1/protected/admin-only", nil)
	req.Header.Set("Authorization", "Bearer "+tokenRes.AccessToken) // SalesAgent token
	rec = httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for insufficient role, got %d", rec.Code)
	}

	// 6. Test Protected Route - Success (Superadmin)
	setupTestUser(t, "admin@example.com", "adminpass", domain.RoleSuperadmin)
	adminLoginReq := auth.LoginRequest{Email: "admin@example.com", Password: "adminpass"}
	body, _ = json.Marshal(adminLoginReq)
	req = httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec = httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	var adminTokenRes auth.TokenResponse
	json.Unmarshal(rec.Body.Bytes(), &adminTokenRes)

	req = httptest.NewRequest(http.MethodGet, "/v1/protected/admin-only", nil)
	req.Header.Set("Authorization", "Bearer "+adminTokenRes.AccessToken)
	rec = httptest.NewRecorder()
	testRouter.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for superadmin on protected route, got %d", rec.Code)
	}
}

func TestIntegration_RBACAndSuperadminMultiStore(t *testing.T) {
	// Clean dependent rows respecting SQLite foreign_keys = ON
	testDB.Exec("DELETE FROM notifications")
	testDB.Exec("DELETE FROM ai_logs")
	testDB.Exec("DELETE FROM chat_sessions")
	testDB.Exec("DELETE FROM order_items")
	testDB.Exec("DELETE FROM orders")
	testDB.Exec("DELETE FROM delivery_zones")
	testDB.Exec("DELETE FROM product_variants")
	testDB.Exec("DELETE FROM products")
	testDB.Exec("DELETE FROM customers")
	testDB.Exec("DELETE FROM users")
	testDB.Exec("DELETE FROM stores")

	secretBotToken := "99887766:AAH-SUPER-SECRET-BOT-TOKEN-XYZ9"
	store1 := &domain.Store{ID: 1, Name: "Tienda Uno", Slug: "tienda-uno", BotToken: &secretBotToken, Currency: "BOB", IsActive: true}
	store2 := &domain.Store{ID: 2, Name: "Tienda Dos", Slug: "tienda-dos", Currency: "BOB", IsActive: true}
	if err := testDB.Create(store1).Error; err != nil {
		t.Fatalf("failed to seed store1: %v", err)
	}
	if err := testDB.Create(store2).Error; err != nil {
		t.Fatalf("failed to seed store2: %v", err)
	}

	authSvc := auth.NewService(auth.NewUserRepository(testDB), cfg.JWTSecret)
	hash, _ := authSvc.HashPassword("pass123")
	s1ID := store1.ID

	agentUser := &domain.User{StoreID: &s1ID, Name: "Agent", Email: "sales_rbac@kallpa.bo", PasswordHash: hash, Role: domain.RoleSalesAgent}
	superUser := &domain.User{StoreID: nil, Name: "Global Root", Email: "root_rbac@kallpa.bo", PasswordHash: hash, Role: domain.RoleSuperadmin}
	if err := testDB.Create(agentUser).Error; err != nil {
		t.Fatalf("failed to create agentUser: %v", err)
	}
	if err := testDB.Create(superUser).Error; err != nil {
		t.Fatalf("failed to create superUser: %v", err)
	}

	login := func(email string) string {
		b, _ := json.Marshal(auth.LoginRequest{Email: email, Password: "pass123"})
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(b))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		testRouter.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed for %s: %d", email, rec.Code)
		}
		var tr auth.TokenResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &tr)
		return tr.AccessToken
	}

	agentToken := login(agentUser.Email)
	superToken := login(superUser.Email)

	// 1. SalesAgent CANNOT execute administrative mutations (403 Forbidden)
	forbiddenReqs := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/v1/products", `{"name":"Poncho","base_price":120}`},
		{http.MethodPatch, "/v1/products/1/toggle", `{}`},
		{http.MethodPost, "/v1/stock-movements", `{"variant_id":1,"delta":5}`},
		{http.MethodPatch, "/v1/variants/1/stock", `{"stock_quantity":10}`},
		{http.MethodPost, "/v1/delivery-zones", `{"name":"Centro","price":15}`},
		{http.MethodDelete, "/v1/delivery-zones/1", ``},
		{http.MethodPatch, "/v1/stores/1", `{"name":"Hijack"}`},
	}
	for _, tc := range forbiddenReqs {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader([]byte(tc.body)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer "+agentToken)
		rec := httptest.NewRecorder()
		testRouter.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403 Forbidden for sales_agent on %s %s, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 2. SalesAgent CAN read own store GET /v1/stores/1, and bot_token is NEVER exposed
	getStoreReq := httptest.NewRequest(http.MethodGet, "/v1/stores/1", nil)
	getStoreReq.Header.Set("Authorization", "Bearer "+agentToken)
	getStoreRec := httptest.NewRecorder()
	testRouter.ServeHTTP(getStoreRec, getStoreReq)
	if getStoreRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for sales_agent reading own store, got %d", getStoreRec.Code)
	}
	if bytes.Contains(getStoreRec.Body.Bytes(), []byte(secretBotToken)) || bytes.Contains(getStoreRec.Body.Bytes(), []byte("bot_token_preview")) {
		t.Fatalf("store response leaked bot_token or preview to sales_agent: %s", getStoreRec.Body.String())
	}

	// 3. SalesAgent attempting cross-store header X-Store-ID: 2 gets 403 Forbidden
	crossReq := httptest.NewRequest(http.MethodGet, "/v1/products", nil)
	crossReq.Header.Set("Authorization", "Bearer "+agentToken)
	crossReq.Header.Set(auth.HeaderStoreID, "2")
	crossRec := httptest.NewRecorder()
	testRouter.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for cross-store X-Store-ID by sales_agent, got %d", crossRec.Code)
	}

	// 4. Superadmin (with nil StoreID) without X-Store-ID gets 400 Bad Request, and WITH X-Store-ID: 2 creates product in Store 2
	noStoreReq := httptest.NewRequest(http.MethodGet, "/v1/products", nil)
	noStoreReq.Header.Set("Authorization", "Bearer "+superToken)
	noStoreRec := httptest.NewRecorder()
	testRouter.ServeHTTP(noStoreRec, noStoreReq)
	if noStoreRec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for superadmin without X-Store-ID, got %d", noStoreRec.Code)
	}

	createS2Req := httptest.NewRequest(http.MethodPost, "/v1/products", bytes.NewReader([]byte(`{"name":"Chalina Store 2","base_price":85.50}`)))
	createS2Req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	createS2Req.Header.Set("Authorization", "Bearer "+superToken)
	createS2Req.Header.Set(auth.HeaderStoreID, "2")
	createS2Rec := httptest.NewRecorder()
	testRouter.ServeHTTP(createS2Rec, createS2Req)
	if createS2Rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for superadmin creating product in Store 2 via X-Store-ID, got %d (%s)", createS2Rec.Code, createS2Rec.Body.String())
	}

	// Confirm product belongs strictly to Store 2, not Store 1
	listS1Req := httptest.NewRequest(http.MethodGet, "/v1/products?store_id=1", nil)
	listS1Req.Header.Set("Authorization", "Bearer "+superToken)
	listS1Rec := httptest.NewRecorder()
	testRouter.ServeHTTP(listS1Rec, listS1Req)
	if listS1Rec.Code != http.StatusOK || bytes.Contains(listS1Rec.Body.Bytes(), []byte("Chalina Store 2")) {
		t.Errorf("Store 1 products should not contain Store 2 product: code=%d body=%s", listS1Rec.Code, listS1Rec.Body.String())
	}
}
