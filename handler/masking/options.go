// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package masking

//go:generate optgen generate --keep-empty-strings --no-default-modifiers
import (
	"github.com/altessa-s/go-slogx/internal/attrwalk"
	"github.com/altessa-s/go-slogx/mask"
)

// DefaultMaxErrorLength is the byte limit for sanitized error text, including the truncation suffix.
const DefaultMaxErrorLength = attrwalk.DefaultMaxErrorLength

type options struct {
	rules         []mask.Rule `optgen:"append"`
	defaults      bool        `optval:"param"`
	defaultMask   mask.Func
	messageMask   mask.Func
	caseSensitive bool `optval:"param"`
	// WithMaxErrorLength sets the byte limit for sanitized error text. Nonpositive values use DefaultMaxErrorLength.
	maxErrorLength int `optgen:"default=DefaultMaxErrorLength"`
}
