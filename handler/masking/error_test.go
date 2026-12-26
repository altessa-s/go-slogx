// Copyright 2021-2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package masking_test

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/altessa-s/go-slogx"
	"github.com/altessa-s/go-slogx/handler/masking"
	"github.com/altessa-s/go-slogx/slogxtest"
)

type fieldError struct{ Detail string }

func (fieldError) Error() string { return "invalid input" }

type panicError struct{}

func (panicError) Error() string { panic("private panic payload") }

type jsonError struct{ panicError }

func (jsonError) MarshalJSON() ([]byte, error) {
	return []byte("{\"code\":\"invalid\",\"password\":\"hidden\"}"), nil
}

type logValueError struct{ jsonError }

func (logValueError) LogValue() slog.Value { return slog.StringValue("resolved") }

func TestErrorRendering(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		err  error
		want any
	}{
		{"exported fields", fieldError{"private detail"}, "invalid input"},
		{"wrapped", fmt.Errorf("read: %w", fmt.Errorf("decode: %w", errors.New("invalid byte"))), "read: decode: invalid byte"},
		{"joined", errors.Join(errors.New("first"), errors.New("second")), "first; second"},
		{"JSON marshaler", jsonError{}, map[string]any{"code": "invalid", "password": "********"}},
		{"LogValuer", logValueError{}, "resolved"},
		{"panic", panicError{}, "<masking: Error() panicked>"},
		{"typed nil", (*errUnexportedMsg)(nil), "<masking: Error() panicked>"},
		{"control characters", errors.New("\x00a\tb\r\nc\x1b[31m\x7f\u0085d\u2028e\u2029f"), "ab; c[31m; d; e; f"},
		{"invalid UTF-8", errors.New("a\xff\xfe�b"), "a�b"},
		{"multiple URLs", errors.New("open (https://u:p%40ss@[::1]:80/a@b?q=u@v#x@y), then git+ssh://user@host."), "open (https://[::1]:80/a@b?q=u@v#x@y), then git+ssh://host."},
		{"network path with password", errors.New("open //user:secret@host/path"), "open //host/path"},
		{"network path with username", errors.New("//user@host"), "//host"},
		{"network path at signs", errors.New("//host/a@b//c@d?q=u@v#x@y"), "//host/a@b//c@d?q=u@v#x@y"},
		{"other at signs", errors.New("mail a@b about https://host/a@b and https://host?q=a@b"), "mail a@b about https://host/a@b and https://host?q=a@b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := logJSON(t, []masking.Option{masking.WithDefaults(true)}, slogx.Error(tc.err))
			require.Equal(t, tc.want, row["error"])
		})
	}
}

func TestErrorLength(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 1025)
	shortened := strings.Repeat("x", 1021) + "..."

	for _, tc := range []struct {
		name   string
		option masking.Option
		input  string
		want   string
	}{
		{"default", nil, long, shortened},
		{"zero", masking.WithMaxErrorLength(0), long, shortened},
		{"negative", masking.WithMaxErrorLength(-1), long, shortened},
		{"exact fit", masking.WithMaxErrorLength(5), "abcé", "abcé"},
		{"smaller than suffix", masking.WithMaxErrorLength(2), "abc", ".."},
		{"suffix only", masking.WithMaxErrorLength(3), "abcd", "..."},
		{"whole rune", masking.WithMaxErrorLength(6), "aébcdef", "aé..."},
		{"partial rune", masking.WithMaxErrorLength(6), "abédefg", "ab..."},
		{"redact before truncating", masking.WithMaxErrorLength(12), "s\xff://user:password@host\npath", "s://host;..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := []masking.Option{masking.WithDefaults(true)}
			if tc.option != nil {
				opts = append(opts, tc.option)
			}

			row := logJSON(t, opts, slogx.Error(errors.New(tc.input)))
			require.Equal(t, tc.want, row["error"])
		})
	}
}

func TestErrorsInGroupsAndWithAttrs(t *testing.T) {
	t.Parallel()

	sink := slogxtest.NewRecorder()
	h := portedHandler(t, sink, masking.WithDefaults(true))
	bound := slogx.Error(errors.New("read\nfailed"))
	slog.New(h).WithGroup("request").With(bound).Info("record",
		slog.Group("retry", slogx.Error(errors.New("connect to https://user@host"))))

	rows, err := sink.Records()
	require.NoError(t, err)
	require.Equal(t, map[string]any{"error": "read; failed", "retry": map[string]any{"error": "connect to https://host"}}, rows[0]["request"])
}

func TestErrorUnderMatchedKey(t *testing.T) {
	t.Parallel()

	rule := fieldOption("error", func(value string) string {
		require.Equal(t, "s://host;...", value)
		return "masked"
	})
	opts := []masking.Option{rule, masking.WithMaxErrorLength(12)}
	row := logJSON(t, opts, slogx.Error(errors.New("s\xff://private@host\npath")))
	require.Equal(t, "masked", row["error"])

	row = logJSON(t, opts, slogx.Error(panicError{}))
	require.Equal(t, "<masking: Error() panicked>", row["error"])
}

func TestNestedErrorsUseJSON(t *testing.T) {
	t.Parallel()

	err := fieldError{"field value"}
	row := logJSON(t, []masking.Option{masking.WithDefaults(true)},
		"struct", struct{ Err error }{err},
		"map", map[string]error{"err": errors.New("private")},
		"slice", []error{err})
	fields := map[string]any{"Detail": "field value"}
	require.Equal(t, map[string]any{"Err": fields}, row["struct"])
	require.Equal(t, map[string]any{"err": map[string]any{}}, row["map"])
	require.Equal(t, []any{fields}, row["slice"])
}

func TestErrorWithoutRulesAndNilError(t *testing.T) {
	t.Parallel()

	message := "open\nhttps://user:password@host"
	row := logJSON(t, []masking.Option{masking.WithMaxErrorLength(1)}, slogx.Error(errors.New(message)))
	require.Equal(t, message, row["error"])

	row = logJSON(t, []masking.Option{masking.WithDefaults(true)}, slogx.Error(nil))
	require.NotContains(t, row, "error")
	require.NotContains(t, row, "")
}
