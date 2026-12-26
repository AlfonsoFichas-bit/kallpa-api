package domain

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
)

// JSON stores arbitrary raw JSON payloads using only Go's standard library,
// keeping the domain package free of ORM-specific dependencies while implementing
// sql.Scanner, driver.Valuer, json.Marshaler, and json.Unmarshaler.
type JSON json.RawMessage

// Value implements driver.Valuer so database drivers persist valid JSON text or NULL when empty.
func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return string(j), nil
}

// Scan implements sql.Scanner for both []byte and string database column values.
func (j *JSON) Scan(value any) error {
	if j == nil {
		return errors.New("domain.JSON: Scan on nil pointer")
	}
	if value == nil {
		*j = nil
		return nil
	}

	var raw []byte
	switch typed := value.(type) {
	case []byte:
		raw = typed
	case string:
		raw = []byte(typed)
	default:
		return fmt.Errorf("domain.JSON: unsupported Scan source %T", value)
	}

	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*j = nil
		return nil
	}
	if !json.Valid(trimmed) {
		return errors.New("domain.JSON: invalid JSON payload from database")
	}

	cp := make([]byte, len(trimmed))
	copy(cp, trimmed)
	*j = JSON(cp)
	return nil
}

// MarshalJSON implements json.Marshaler, emitting "null" when empty.
func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 {
		return []byte("null"), nil
	}
	return j, nil
}

// UnmarshalJSON implements json.Unmarshaler.
func (j *JSON) UnmarshalJSON(data []byte) error {
	if j == nil {
		return errors.New("domain.JSON: UnmarshalJSON on nil pointer")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*j = nil
		return nil
	}
	if !json.Valid(trimmed) {
		return errors.New("domain.JSON: invalid JSON payload")
	}
	cp := make([]byte, len(trimmed))
	copy(cp, trimmed)
	*j = JSON(cp)
	return nil
}

// GormDataType informs GORM schema migration of the logical JSON column type without importing gorm.io packages.
func (JSON) GormDataType() string {
	return "json"
}
