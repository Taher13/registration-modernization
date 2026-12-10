// Package registry maps a jurisdiction code to its ported Go rules. A jurisdiction is listed
// here only once its port has passed make demo-check; every other code is still served by
// Rails and reports ErrNotPorted.
package registry

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Taher13/registration-modernization/go-services/internal/rules"
	"github.com/Taher13/registration-modernization/go-services/internal/rules/ca"
	"github.com/Taher13/registration-modernization/go-services/internal/rules/fl"
)

// ErrNotPorted means the jurisdiction's rules exist only in Rails.
var ErrNotPorted = errors.New("Go rules not ported yet")

var ported = map[string]rules.Policy{
	ca.Code: ca.Rules{},
	fl.Code: fl.Rules{},
}

// For returns the rules for a jurisdiction code.
func For(code string) (rules.Policy, error) {
	p, ok := ported[strings.ToUpper(code)]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotPorted, strings.ToUpper(code))
	}
	return p, nil
}

// Ported lists the jurisdictions with Go rules.
func Ported() []string {
	out := make([]string, 0, len(ported))
	for code := range ported {
		out = append(out, code)
	}
	return out
}
