// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package masking_test

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/altessa-s/go-slogx/handler/masking"
)

type errUnexportedMsg struct{ msg string }

func (e *errUnexportedMsg) Error() string { return e.msg }

func TestHandler_KindAny_PrivateErrorUsesText(t *testing.T) {
	t.Parallel()

	inner, store := newCaptureHandler()
	h := portedHandler(t, inner, masking.WithDefaults(true))
	lg := slog.New(h)

	lg.LogAttrs(t.Context(), slog.LevelWarn, "validation failed",
		slog.Any("error", &errUnexportedMsg{msg: "required field is empty"}))

	v, ok := store.attrs["error"]
	require.True(t, ok, "error attribute must reach the inner handler")
	require.Equal(t, slog.KindString, v.Kind())
	require.Equal(t, "required field is empty", v.String())
}

// stringerOnly exposes a private payload through native text formatting.
type stringerOnly struct{ v string }

func (s stringerOnly) String() string { return s.v }

// plainUnexported has no JSON fields.
type plainUnexported struct{ x int }

// renderThroughMasking uses a text sink that omits empty groups.
func renderThroughMasking(t *testing.T, attr slog.Attr) string {
	t.Helper()

	var buf bytes.Buffer

	h := portedHandler(t, slog.NewTextHandler(&buf, nil), masking.WithDefaults(true))
	rec := slog.NewRecord(time.Time{}, slog.LevelWarn, "validation failed", 0)
	rec.AddAttrs(attr)
	require.NoError(t, h.Handle(t.Context(), rec))

	return buf.String()
}

// Empty JSON containers remain present instead of becoming omitted slog groups.
func TestHandler_KindAny_NoExportedFieldsSurviveDescent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		key   string
		value any
		want  string // substring that must appear in the rendered line
	}{
		{"empty map", "meta", map[string]string{}, "meta"},
		{"empty slice", "ids", []string{}, "ids"},
		{"stringer only", "note", stringerOnly{v: "note"}, "note"},
		{"plain unexported struct", "blob", plainUnexported{x: 7}, "blob"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := renderThroughMasking(t, slog.Any(tc.key, tc.value))
			require.Contains(t, out, tc.key,
				"attribute key must survive masking descent, not collapse to an omitted empty group")
			require.Contains(t, out, tc.want)
		})
	}
}
