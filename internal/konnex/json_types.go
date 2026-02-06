package konnex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// Int64 accepts JSON numbers or strings (e.g. 123 or "123").
type Int64 int64

func (n *Int64) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*n = 0
		return nil
	}

	if b[0] == '"' && b[len(b)-1] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			*n = 0
			return nil
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return fmt.Errorf("parse int from string %q: %w", s, err)
		}
		*n = Int64(v)
		return nil
	}

	var num json.Number
	if err := json.Unmarshal(b, &num); err != nil {
		return err
	}
	v, err := num.Int64()
	if err != nil {
		f, ferr := num.Float64()
		if ferr != nil {
			return fmt.Errorf("parse number %q: %w", num.String(), err)
		}
		*n = Int64(int64(f))
		return nil
	}
	*n = Int64(v)
	return nil
}
