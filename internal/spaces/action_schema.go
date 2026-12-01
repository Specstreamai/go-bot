package spaces

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

var fieldPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)

type Field struct {
	Type     string          `json:"type"`
	Required bool            `json:"required,omitempty"`
	Default  json.RawMessage `json:"default,omitempty"`
}
type Schema map[string]Field

func validateSchema(fields Schema) error {
	if len(fields) == 0 || len(fields) > 64 {
		return ErrInvalid
	}
	for n, f := range fields {
		if !fieldPattern.MatchString(n) {
			return ErrInvalid
		}
		switch f.Type {
		case "string", "number", "boolean", "object", "array":
		default:
			return ErrInvalid
		}
		if len(f.Default) > 0 {
			if e := validateValue(map[string]json.RawMessage{n: f.Default}, Schema{n: f}); e != nil {
				return e
			}
		}
	}
	return nil
}
func validateValue(value map[string]json.RawMessage, fields Schema) error {
	if value == nil {
		return ErrInvalid
	}
	for n, f := range fields {
		raw, ok := value[n]
		if !ok {
			if f.Required {
				return fmt.Errorf("%w: missing field %s", ErrInvalid, n)
			}
			continue
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return ErrInvalid
		}
		valid := false
		switch f.Type {
		case "string":
			_, valid = v.(string)
		case "number":
			_, valid = v.(float64)
		case "boolean":
			_, valid = v.(bool)
		case "object":
			_, valid = v.(map[string]any)
		case "array":
			_, valid = v.([]any)
		}
		if !valid {
			return fmt.Errorf("%w: invalid field %s", ErrInvalid, n)
		}
	}
	for n := range value {
		if _, ok := fields[n]; !ok {
			return fmt.Errorf("%w: unknown field %s", ErrInvalid, n)
		}
	}
	b, _ := json.Marshal(value)
	if len(b) > 128<<10 {
		return ErrInvalid
	}
	return nil
}
func active(ctx context.Context, tx *sql.Tx, id string) error {
	var n int
	e := tx.QueryRowContext(ctx, "SELECT 1 FROM spaces WHERE id=? AND archived=0", id).Scan(&n)
	if errors.Is(e, sql.ErrNoRows) {
		return ErrNotFound
	}
	return e
}
