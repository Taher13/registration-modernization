// Package pii replaces personal values with keyed tokens so shadow tables can be compared
// without holding personal data.
package pii

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// PersonalKeys are the JSON keys whose values are personal data (see go-services/pii.yaml).
var PersonalKeys = map[string]bool{
	"name":                  true,
	"full_name":             true,
	"debtor_name":           true,
	"street":                true,
	"city":                  true,
	"postal_code":           true,
	"driver_licence_number": true,
	"owners":                true,
	"owner_of_record":       true,
}

// Tokenizer turns values into stable HMAC tokens.
type Tokenizer struct{ key []byte }

// New returns a Tokenizer with the given key.
func New(key string) Tokenizer { return Tokenizer{key: []byte(key)} }

// Token returns the token for one value.
func (t Tokenizer) Token(v string) string {
	m := hmac.New(sha256.New, t.key)
	m.Write([]byte(v))
	return "tok_" + hex.EncodeToString(m.Sum(nil))[:16]
}

// Redact returns a copy of a decoded JSON value with every personal value tokenized.
func (t Tokenizer) Redact(v any) any { return t.walk(v, false) }

func (t Tokenizer) walk(v any, personal bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = t.walk(val, personal || PersonalKeys[k])
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = t.walk(val, personal)
		}
		return out
	case string:
		if personal {
			return t.Token(x)
		}
		return x
	default:
		return v
	}
}
