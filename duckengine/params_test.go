package duckengine

import (
	"strings"
	"testing"
)

func TestSubstituteSQLParams_TypesAndDefaults(t *testing.T) {
	sql := `SELECT {{col|identifier:amount}}, {{flag|boolean:true}} FROM {{tbl|identifier}} WHERE customer = {{customer}} AND total >= {{min_total|number:100.5}} AND created_at >= {{since|date:2026-01-01}}`

	got, err := SubstituteSQLParams(sql, []QueryParam{
		{Name: "tbl", Type: "identifier", Value: "main.orders"},
		{Name: "customer", Type: "string", Value: "O'Reilly"},
		{Name: "min_total", Type: "number", Value: "250.75"},
	})
	if err != nil {
		t.Fatalf("SubstituteSQLParams: %v", err)
	}

	want := `SELECT "amount", TRUE FROM "main"."orders" WHERE customer = 'O''Reilly' AND total >= 250.75 AND created_at >= '2026-01-01'`
	if got != want {
		t.Fatalf("mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestSubstituteSQLParams_SkipsStringsAndComments(t *testing.T) {
	sql := strings.Join([]string{
		"-- comment with {{ignored_line}}",
		"/* block comment with {{ignored_block}} */",
		"SELECT '{{ignored_literal}}' AS tpl, 'it''s {{still_literal}}' AS esc, {{real_param}} AS val",
	}, "\n")

	got, err := SubstituteSQLParams(sql, []QueryParam{
		{Name: "real_param", Type: "string", Value: "hello"},
	})
	if err != nil {
		t.Fatalf("SubstituteSQLParams: %v", err)
	}

	if !strings.Contains(got, "{{ignored_line}}") {
		t.Fatalf("line comment placeholder was modified: %s", got)
	}
	if !strings.Contains(got, "{{ignored_block}}") {
		t.Fatalf("block comment placeholder was modified: %s", got)
	}
	if !strings.Contains(got, "'{{ignored_literal}}'") || !strings.Contains(got, "'it''s {{still_literal}}'") {
		t.Fatalf("string literal placeholder was modified: %s", got)
	}
	if !strings.Contains(got, "'hello' AS val") {
		t.Fatalf("real_param was not substituted: %s", got)
	}
}

func TestSubstituteSQLParams_ValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		sql    string
		params []QueryParam
	}{
		{
			name:   "missing required value",
			sql:    "SELECT * FROM t WHERE x = {{region}}",
			params: nil,
		},
		{
			name:   "invalid number injection",
			sql:    "SELECT * FROM t WHERE x = {{n|number}}",
			params: []QueryParam{{Name: "n", Type: "number", Value: "1 OR 1=1"}},
		},
		{
			name:   "invalid boolean",
			sql:    "SELECT * FROM t WHERE active = {{b|boolean}}",
			params: []QueryParam{{Name: "b", Type: "boolean", Value: "yes"}},
		},
		{
			name:   "invalid date",
			sql:    "SELECT * FROM t WHERE d = {{d|date}}",
			params: []QueryParam{{Name: "d", Type: "date", Value: "2026-01-01'; DROP TABLE t;--"}},
		},
		{
			name:   "invalid identifier",
			sql:    "SELECT {{col|identifier}} FROM t",
			params: []QueryParam{{Name: "col", Type: "identifier", Value: "a; DROP TABLE t"}},
		},
		{
			name:   "unclosed placeholder",
			sql:    "SELECT {{oops FROM t",
			params: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SubstituteSQLParams(tc.sql, tc.params); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
