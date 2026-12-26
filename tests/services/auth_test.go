package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"golang.org/x/crypto/bcrypt"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
)

const testJWTSecret = "supersecretkey"

func TestAuthService_Login(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		mockRepo := new(MockUserRepository)
		svc := auth.NewService(mockRepo, testJWTSecret)

		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)

		tokens, err := svc.Login(context.Background(), "test@example.com", password)
		assert.NoError(t, err)
		assert.NotNil(t, tokens)
		assert.NotEmpty(t, tokens.AccessToken)
		assert.NotEmpty(t, tokens.RefreshToken)
	})

	t.Run("Invalid Password", func(t *testing.T) {
		mockRepo := new(MockUserRepository)
		svc := auth.NewService(mockRepo, testJWTSecret)

		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("realpassword"), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
		}

		mockRepo.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)

		tokens, err := svc.Login(context.Background(), "test@example.com", "wrongpassword")
		assert.ErrorIs(t, err, auth.ErrInvalidCredentials)
		assert.Nil(t, tokens)
	})

	t.Run("User Not Found", func(t *testing.T) {
		mockRepo := new(MockUserRepository)
		svc := auth.NewService(mockRepo, testJWTSecret)

		mockRepo.On("FindByEmail", mock.Anything, "unknown@example.com").Return(nil, nil)

		tokens, err := svc.Login(context.Background(), "unknown@example.com", "password")
		assert.ErrorIs(t, err, auth.ErrInvalidCredentials)
		assert.Nil(t, tokens)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo := new(MockUserRepository)
		svc := auth.NewService(mockRepo, testJWTSecret)

		mockRepo.On("FindByEmail", mock.Anything, "test@example.com").Return(nil, errors.New("db error"))

		tokens, err := svc.Login(context.Background(), "test@example.com", "password")
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, tokens)
	})
}

func TestAuthService_Refresh(t *testing.T) {
	// Setup a valid refresh token using the service itself
	mockRepo := new(MockUserRepository)
	svc := auth.NewService(mockRepo, testJWTSecret)

	// Create token by manually generating it (bypassing Login DB call)
	// We'll reuse the service logic by making a valid login

	t.Run("Success", func(t *testing.T) {
		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)
		tokens, err := svc.Login(context.Background(), "test@example.com", password)
		assert.NoError(t, err)

		// Now test Refresh
		mockRepo.On("FindByID", mock.Anything, int64(1)).Return(user, nil)

		newTokens, err := svc.Refresh(context.Background(), tokens.RefreshToken)
		assert.NoError(t, err)
		assert.NotNil(t, newTokens)
		assert.NotEmpty(t, newTokens.AccessToken)
		assert.NotEmpty(t, newTokens.RefreshToken)
	})

	t.Run("Invalid Token - Used Access Token for Refresh", func(t *testing.T) {
		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo2 := new(MockUserRepository)
		svc2 := auth.NewService(mockRepo2, testJWTSecret)
		mockRepo2.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)
		tokens, _ := svc2.Login(context.Background(), "test@example.com", password)

		// Try to refresh with AccessToken instead of RefreshToken
		newTokens, err := svc2.Refresh(context.Background(), tokens.AccessToken)
		assert.ErrorIs(t, err, auth.ErrInvalidToken)
		assert.Nil(t, newTokens)
	})

	t.Run("User Not Found During Refresh", func(t *testing.T) {
		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           99,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo3 := new(MockUserRepository)
		svc3 := auth.NewService(mockRepo3, testJWTSecret)
		mockRepo3.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)
		tokens, _ := svc3.Login(context.Background(), "test@example.com", password)

		// Mock user no longer exists
		mockRepo3.On("FindByID", mock.Anything, int64(99)).Return(nil, nil)

		newTokens, err := svc3.Refresh(context.Background(), tokens.RefreshToken)
		assert.ErrorIs(t, err, auth.ErrUserNotFound)
		assert.Nil(t, newTokens)
	})

	t.Run("Repository Error During Refresh", func(t *testing.T) {
		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo4 := new(MockUserRepository)
		svc4 := auth.NewService(mockRepo4, testJWTSecret)
		mockRepo4.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)
		tokens, _ := svc4.Login(context.Background(), "test@example.com", password)

		// Mock repository error on FindByID
		mockRepo4.On("FindByID", mock.Anything, int64(1)).Return(nil, errors.New("db error"))

		newTokens, err := svc4.Refresh(context.Background(), tokens.RefreshToken)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, newTokens)
	})
}

func TestAuthService_ValidateToken(t *testing.T) {
	svc := auth.NewService(new(MockUserRepository), testJWTSecret)

	t.Run("Success", func(t *testing.T) {
		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo := new(MockUserRepository)
		svc2 := auth.NewService(mockRepo, testJWTSecret)
		mockRepo.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)
		tokens, _ := svc2.Login(context.Background(), "test@example.com", password)

		claims, err := svc.ValidateToken(tokens.AccessToken)
		assert.NoError(t, err)
		assert.NotNil(t, claims)
		assert.Equal(t, int64(1), claims.UserID)
		assert.Equal(t, "access", claims.Type)
	})

	t.Run("Expired Token", func(t *testing.T) {
		// Create an expired token manually
		claims := &auth.CustomClaims{
			UserID: 1,
			Role:   domain.RoleStoreOwner,
			Type:   "access",
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
			},
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		tokenStr, _ := token.SignedString([]byte(testJWTSecret))

		_, err := svc.ValidateToken(tokenStr)
		assert.Error(t, err)
	})

	t.Run("Invalid Signature", func(t *testing.T) {
		claims := &auth.CustomClaims{
			UserID: 1,
			Role:   domain.RoleStoreOwner,
			Type:   "access",
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Hour)),
			},
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		tokenStr, _ := token.SignedString([]byte("wrongsecret"))

		_, err := svc.ValidateToken(tokenStr)
		assert.Error(t, err)
	})

	t.Run("Malformed Token", func(t *testing.T) {
		_, err := svc.ValidateToken("not.a.valid.token")
		assert.Error(t, err)
	})

	t.Run("Wrong Token Type - Refresh Used as Access", func(t *testing.T) {
		password := "password123"
		hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		user := &domain.User{
			ID:           1,
			Email:        "test@example.com",
			PasswordHash: string(hashedPassword),
			Role:         domain.RoleStoreOwner,
		}

		mockRepo := new(MockUserRepository)
		svc2 := auth.NewService(mockRepo, testJWTSecret)
		mockRepo.On("FindByEmail", mock.Anything, "test@example.com").Return(user, nil)
		tokens, _ := svc2.Login(context.Background(), "test@example.com", password)

		// Refresh token should fail validation when checking as access token
		// But ValidateToken doesn't check type, so this passes validation
		// The type check happens in Refresh
		claims, err := svc.ValidateToken(tokens.RefreshToken)
		assert.NoError(t, err)
		assert.Equal(t, "refresh", claims.Type)
		assert.Equal(t, "1", claims.Subject)
		assert.NotNil(t, claims.IssuedAt)
		assert.NotNil(t, claims.NotBefore)
	})

	t.Run("Rejects Non-HS256 Signing Algorithms", func(t *testing.T) {
		now := time.Now()
		claims := &auth.CustomClaims{
			UserID: 1,
			Role:   domain.RoleStoreOwner,
			Type:   "access",
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "1",
				ExpiresAt: jwt.NewNumericDate(now.Add(15 * time.Minute)),
				IssuedAt:  jwt.NewNumericDate(now),
				NotBefore: jwt.NewNumericDate(now),
			},
		}

		// 1. alg: "none" unsigned token
		noneToken := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
		noneStr, err := noneToken.SignedString(jwt.UnsafeAllowNoneSignatureType)
		assert.NoError(t, err)
		_, err = svc.ValidateToken(noneStr)
		assert.Error(t, err)

		// 2. alg: "HS384" signed with the exact same secret must still be rejected
		hs384Token := jwt.NewWithClaims(jwt.SigningMethodHS384, claims)
		hs384Str, err := hs384Token.SignedString([]byte(testJWTSecret))
		assert.NoError(t, err)
		_, err = svc.ValidateToken(hs384Str)
		assert.Error(t, err)
	})
}

func TestAuthService_HashPassword(t *testing.T) {
	svc := auth.NewService(new(MockUserRepository), testJWTSecret)

	t.Run("Success", func(t *testing.T) {
		hash, err := svc.HashPassword("password123")
		assert.NoError(t, err)
		assert.NotEmpty(t, hash)
		// Verify it's a valid bcrypt hash
		err = bcrypt.CompareHashAndPassword([]byte(hash), []byte("password123"))
		assert.NoError(t, err)
	})

	t.Run("Different Passwords Produce Different Hashes", func(t *testing.T) {
		hash1, _ := svc.HashPassword("password123")
		hash2, _ := svc.HashPassword("password123")
		// bcrypt includes salt, so same password produces different hashes
		assert.NotEqual(t, hash1, hash2)
	})
}
