package domain_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/domain"
)

func TestDomainErrors_UnwrapAndCategories(t *testing.T) {
	t.Run("typed constructors unwrap to base sentinel errors", func(t *testing.T) {
		cases := []struct {
			name     string
			err      error
			expected error
			msg      string
		}{
			{
				name:     "NewNotFound",
				err:      domain.NewNotFound("product not found"),
				expected: domain.ErrNotFound,
				msg:      "product not found",
			},
			{
				name:     "NewNotFoundf",
				err:      domain.NewNotFoundf("variant %d not found", 42),
				expected: domain.ErrNotFound,
				msg:      "variant 42 not found",
			},
			{
				name:     "NewValidation",
				err:      domain.NewValidation("invalid status transition"),
				expected: domain.ErrValidation,
				msg:      "invalid status transition",
			},
			{
				name:     "NewValidationf",
				err:      domain.NewValidationf("invalid field %s", "quantity"),
				expected: domain.ErrValidation,
				msg:      "invalid field quantity",
			},
			{
				name:     "NewConflict",
				err:      domain.NewConflict("insufficient stock"),
				expected: domain.ErrConflict,
				msg:      "insufficient stock",
			},
			{
				name:     "NewUnauthorized",
				err:      domain.NewUnauthorized("invalid credentials"),
				expected: domain.ErrUnauthorized,
				msg:      "invalid credentials",
			},
			{
				name:     "NewForbidden",
				err:      domain.NewForbidden("cross-store access denied"),
				expected: domain.ErrForbidden,
				msg:      "cross-store access denied",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				require.Error(t, tc.err)
				assert.ErrorIs(t, tc.err, tc.expected)
				assert.Equal(t, tc.msg, tc.err.Error())
			})
		}
	})

	t.Run("nested Wrap preserves both intermediate sentinel and root category", func(t *testing.T) {
		moduleSentinel := domain.NewNotFound("customer not found")
		contextualErr := domain.Wrapf(moduleSentinel, "customer %d not found for this store", 999)

		assert.True(t, errors.Is(contextualErr, moduleSentinel))
		assert.True(t, errors.Is(contextualErr, domain.ErrNotFound))
		assert.False(t, errors.Is(contextualErr, domain.ErrValidation))
		assert.Equal(t, "customer 999 not found for this store", contextualErr.Error())
	})

	t.Run("empty message falls back to underlying Kind", func(t *testing.T) {
		wrapped := &domain.Error{Kind: domain.ErrConflict}
		assert.Equal(t, domain.ErrConflict.Error(), wrapped.Error())

		var nilErr *domain.Error
		assert.Equal(t, "", nilErr.Error())
		assert.Nil(t, nilErr.Unwrap())
	})
}

func TestDomainJSON_ValueScanAndMarshal(t *testing.T) {
	t.Run("empty JSON emits nil driver.Value and null JSON literal", func(t *testing.T) {
		var empty domain.JSON
		val, err := empty.Value()
		require.NoError(t, err)
		assert.Nil(t, val)

		encoded, err := json.Marshal(empty)
		require.NoError(t, err)
		assert.Equal(t, "null", string(encoded))
		assert.Equal(t, "json", empty.GormDataType())
	})

	t.Run("Scan handles byte slice, string, null, and rejects malformed payloads", func(t *testing.T) {
		var target domain.JSON

		require.NoError(t, target.Scan([]byte(` {"origen":"telegram"} `)))
		assert.JSONEq(t, `{"origen":"telegram"}`, string(target))

		val, err := target.Value()
		require.NoError(t, err)
		assert.Equal(t, `{"origen":"telegram"}`, val)

		require.NoError(t, target.Scan(`{"step":2}`))
		assert.JSONEq(t, `{"step":2}`, string(target))

		require.NoError(t, target.Scan("null"))
		assert.Nil(t, target)

		require.NoError(t, target.Scan(nil))
		assert.Nil(t, target)

		assert.Error(t, target.Scan("{invalid-json"))
		assert.Error(t, target.Scan(12345))
	})

	t.Run("struct JSON round-trip preserves nested objects", func(t *testing.T) {
		type wrapper struct {
			Settings domain.JSON `json:"settings"`
		}

		var decoded wrapper
		require.NoError(t, json.Unmarshal([]byte(`{"settings":{"currency":"BOB","tax":0}}`), &decoded))
		assert.JSONEq(t, `{"currency":"BOB","tax":0}`, string(decoded.Settings))

		reencoded, err := json.Marshal(decoded)
		require.NoError(t, err)
		assert.JSONEq(t, `{"settings":{"currency":"BOB","tax":0}}`, string(reencoded))

		require.NoError(t, json.Unmarshal([]byte(`{"settings":null}`), &decoded))
		assert.Nil(t, decoded.Settings)
	})
}
