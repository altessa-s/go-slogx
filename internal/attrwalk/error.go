// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package attrwalk

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/altessa-s/go-slogx/mask"
)

// DefaultMaxErrorLength bounds sanitized error text when the configured limit is nonpositive.
const DefaultMaxErrorLength = 1024

const errorPanicPlaceholder = "<masking: Error() panicked>"

// lineBreaks keeps the boundary between lines (for example, the messages joined by
// errors.Join) visible after control characters are removed.
var lineBreaks = strings.NewReplacer(
	"\r\n", "; ", "\n", "; ", "\r", "; ", "\u0085", "; ", "\u2028", "; ", "\u2029", "; ",
)

// Match through the last @ in a URL authority, stopping at path, query,
// fragment or surrounding text delimiters. Require a text boundary for
// scheme-less references so a double slash inside a path stays intact.
var urlUserinfo = regexp.MustCompile(`((?:[A-Za-z][A-Za-z0-9+.\-]*:|^|[\s\p{Z}"'<(\[{])//)[^/?#\s\p{Z}"<>]*@`)

func maskError(err error, limit int, fn mask.Func) (text string) {
	defer func() {
		if recover() != nil {
			text = errorPanicPlaceholder
		}
	}()

	text = lineBreaks.Replace(strings.ToValidUTF8(err.Error(), ""))

	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}

		return r
	}, text)

	if strings.Contains(text, "//") && strings.Contains(text, "@") {
		text = urlUserinfo.ReplaceAllString(text, "${1}")
	}

	text = truncateErrorText(text, limit)
	if fn != nil {
		return MaskString(fn, text)
	}

	return text
}

func truncateErrorText(text string, limit int) string {
	if limit <= 0 {
		limit = DefaultMaxErrorLength
	}

	if len(text) <= limit {
		return text
	}

	const suffix = "..."
	if limit <= len(suffix) {
		return suffix[:limit]
	}

	end := limit - len(suffix)
	for !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end] + suffix
}
