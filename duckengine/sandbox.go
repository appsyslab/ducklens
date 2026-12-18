package duckengine

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

type sqlToken struct {
	text   string
	quoted bool
}

// ValidateUserSQL validates user-supplied SQL before execution in sandboxed mode.
// It strips SQL comments and string literals, splits statements on unquoted
// semicolons, and rejects administrative, extension, catalog-attachment,
// file-export/import statements (INSTALL, LOAD, ATTACH, DETACH, PRAGMA, SET,
// RESET, EXPORT, CALL, CREATE/DROP SECRET, and COPY), as well as sensitive
// built-in inspection and host-file/env functions.
func ValidateUserSQL(rawSQL string) error {
	stmts := tokenizeSQLStatements(rawSQL)
	for _, stmt := range stmts {
		if len(stmt) == 0 {
			continue
		}
		first := stmt[0]
		if !first.quoted {
			switch first.text {
			case "INSTALL", "LOAD", "ATTACH", "DETACH", "PRAGMA", "SET", "RESET", "EXPORT", "CALL":
				return fmt.Errorf("SQL statement %s is not allowed in sandboxed mode", first.text)
			case "FORCE":
				if len(stmt) > 1 && !stmt[1].quoted && stmt[1].text == "INSTALL" {
					return fmt.Errorf("SQL statement FORCE INSTALL is not allowed in sandboxed mode")
				}
			case "COPY":
				for _, tok := range stmt[1:] {
					if !tok.quoted && (tok.text == "TO" || tok.text == "FROM") {
						return fmt.Errorf("COPY ... %s statements are not allowed in sandboxed mode", tok.text)
					}
				}
			case "CREATE":
				if isSecretDDL(stmt) {
					return fmt.Errorf("SQL statement CREATE SECRET is not allowed in sandboxed mode")
				}
			case "DROP":
				if isSecretDDL(stmt) {
					return fmt.Errorf("SQL statement DROP SECRET is not allowed in sandboxed mode")
				}
			}
		}

		for _, tok := range stmt {
			if tok.quoted {
				continue
			}
			if isBlockedSandboxFunction(tok.text) {
				return fmt.Errorf("SQL function %s is not allowed in sandboxed mode", tok.text)
			}
		}
	}
	return nil
}

func isBlockedSandboxFunction(ident string) bool {
	switch ident {
	case "GETENV",
		"CURRENT_SETTING",
		"SET_CONFIG",
		"DUCKDB_SECRETS",
		"DUCKDB_SETTINGS",
		"DUCKDB_DATABASES",
		"DUCKDB_EXTENSIONS",
		"READ_TEXT",
		"READ_BLOB":
		return true
	}
	return strings.HasPrefix(ident, "PRAGMA_")
}

func isSecretDDL(stmt []sqlToken) bool {
	// Match CREATE [OR REPLACE] [PERSISTENT|TEMPORARY|TEMP] SECRET ...
	// and DROP [PERSISTENT|TEMPORARY|TEMP] SECRET ...
	limit := min(len(stmt), 6)
	for i := 1; i < limit; i++ {
		if stmt[i].quoted {
			return false
		}
		switch stmt[i].text {
		case "OR", "REPLACE", "PERSISTENT", "TEMPORARY", "TEMP", "IF", "EXISTS", "NOT":
			continue
		case "SECRET":
			return true
		default:
			return false
		}
	}
	return false
}

// tokenizeSQLStatements lexes rawSQL into statements separated by unquoted
// semicolons, stripping line comments (--), nested block comments (/* */),
// single-quoted string literals ('...'), and dollar-quoted strings ($tag$...$tag$).
func tokenizeSQLStatements(rawSQL string) [][]sqlToken {
	var stmts [][]sqlToken
	var cur []sqlToken

	n := len(rawSQL)
	i := 0
	for i < n {
		ch := rawSQL[i]

		// Whitespace
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v' {
			i++
			continue
		}

		// Single-line comment: -- ... \n
		if ch == '-' && i+1 < n && rawSQL[i+1] == '-' {
			i += 2
			for i < n && rawSQL[i] != '\n' {
				i++
			}
			continue
		}

		// Block comment (supports nesting): /* ... */
		if ch == '/' && i+1 < n && rawSQL[i+1] == '*' {
			depth := 1
			i += 2
			for i < n && depth > 0 {
				if rawSQL[i] == '/' && i+1 < n && rawSQL[i+1] == '*' {
					depth++
					i += 2
				} else if rawSQL[i] == '*' && i+1 < n && rawSQL[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			continue
		}

		// Single-quoted string literal: '...' with '' escape
		if ch == '\'' {
			i++
			for i < n {
				if rawSQL[i] == '\'' {
					if i+1 < n && rawSQL[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			cur = append(cur, sqlToken{text: "''", quoted: true})
			continue
		}

		// Double-quoted identifier: "..." with "" escape
		if ch == '"' {
			i++
			for i < n {
				if rawSQL[i] == '"' {
					if i+1 < n && rawSQL[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			cur = append(cur, sqlToken{text: `""`, quoted: true})
			continue
		}

		// Dollar-quoted string literal: $tag$...$tag$
		if ch == '$' {
			if tag, endIdx, ok := matchDollarTag(rawSQL, i); ok {
				i = endIdx
				closeIdx := strings.Index(rawSQL[i:], tag)
				if closeIdx < 0 {
					i = n
				} else {
					i += closeIdx + len(tag)
				}
				cur = append(cur, sqlToken{text: "$$", quoted: true})
				continue
			}
		}

		// Statement separator
		if ch == ';' {
			if len(cur) > 0 {
				stmts = append(stmts, cur)
				cur = nil
			}
			i++
			continue
		}

		// Unquoted identifier / keyword
		if isWordStart(ch) {
			start := i
			i++
			for i < n && isWordPart(rawSQL[i]) {
				i++
			}
			cur = append(cur, sqlToken{
				text:   strings.ToUpper(rawSQL[start:i]),
				quoted: false,
			})
			continue
		}

		// Punctuation / operators (skip)
		i++
	}

	if len(cur) > 0 {
		stmts = append(stmts, cur)
	}
	return stmts
}

func matchDollarTag(s string, start int) (tag string, nextIdx int, ok bool) {
	if start >= len(s) || s[start] != '$' {
		return "", start, false
	}
	j := start + 1
	for j < len(s) {
		c := s[j]
		if c == '$' {
			return s[start : j+1], j + 1, true
		}
		if j == start+1 {
			if !isWordStart(c) {
				return "", start, false
			}
		} else if !isWordPart(c) {
			return "", start, false
		}
		j++
	}
	return "", start, false
}

func isWordStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || (b >= 0x80 && unicode.IsLetter(rune(b)))
}

func isWordPart(b byte) bool {
	return isWordStart(b) || (b >= '0' && b <= '9')
}

func sessionNeedsExternalAccess(storage StorageBackend, sc SessionContext) bool {
	if provider, ok := storage.(SandboxPolicyProvider); ok {
		if provider.SandboxPolicy().NeedsExternalAccess {
			return true
		}
	}
	if len(sc.Secrets) > 0 || len(sc.UCConnections) > 0 {
		return true
	}
	for _, s := range sc.Sources {
		if strings.EqualFold(strings.TrimSpace(s.SourceType), "s3") {
			return true
		}
		lower := strings.ToLower(strings.TrimSpace(s.Path))
		for _, scheme := range []string{"s3://", "http://", "https://", "gs://", "gcs://", "az://", "abfs://", "abfss://", "r2://", "hf://"} {
			if strings.HasPrefix(lower, scheme) {
				return true
			}
		}
	}
	return false
}

func sessionAllowedRemotePrefixes(storage StorageBackend, sc SessionContext) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(prefix string) {
		if _, exists := seen[prefix]; exists {
			return
		}
		seen[prefix] = struct{}{}
		out = append(out, prefix)
	}

	objectStorePrefixes := []string{"s3://", "r2://", "gs://", "gcs://", "az://", "abfs://", "abfss://"}
	if provider, ok := storage.(SandboxPolicyProvider); ok && provider.SandboxPolicy().NeedsExternalAccess {
		for _, p := range objectStorePrefixes {
			add(p)
		}
	}
	if len(sc.Secrets) > 0 {
		for _, p := range objectStorePrefixes {
			add(p)
		}
	}
	if len(sc.UCConnections) > 0 {
		add("https://")
		for _, p := range objectStorePrefixes {
			add(p)
		}
		for _, uc := range sc.UCConnections {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(uc.Endpoint)), "http://") {
				add("http://")
			}
		}
	}
	for _, s := range sc.Sources {
		if strings.EqualFold(strings.TrimSpace(s.SourceType), "s3") {
			add("s3://")
		}
		lower := strings.ToLower(strings.TrimSpace(s.Path))
		for _, scheme := range []string{"s3://", "http://", "https://", "gs://", "gcs://", "az://", "abfs://", "abfss://", "r2://", "hf://"} {
			if strings.HasPrefix(lower, scheme) {
				add(scheme)
			}
		}
	}
	return out
}

func collectAllowedDirs(engineDirs []string, tempDir string, storage StorageBackend, extraDirs []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(engineDirs)+len(extraDirs)+2)

	add := func(raw string) {
		p := strings.TrimSpace(raw)
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		p = filepath.Clean(p)
		if _, exists := seen[p]; exists {
			return
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}

	for _, d := range engineDirs {
		add(d)
	}
	add(tempDir)
	if provider, ok := storage.(SandboxPolicyProvider); ok {
		for _, d := range provider.SandboxPolicy().AllowedDirs {
			add(d)
		}
	}
	for _, d := range extraDirs {
		add(d)
	}
	return out
}

func (e *Engine) applySandboxLockdown(ctx context.Context, conn *sql.Conn, sc SessionContext, extraAllowedDirs []string) error {
	// Disable extension auto-installation, auto-loading, and community extensions.
	for _, stmt := range []string{
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
		"SET allow_community_extensions = false",
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("applying sandbox extension policy (%s): %w", stmt, err)
		}
	}

	needsExternal := sessionNeedsExternalAccess(e.Storage, sc)
	allowedDirs := collectAllowedDirs(e.AllowedDirs, e.TempDir, e.Storage, extraAllowedDirs)

	if !needsExternal && len(allowedDirs) == 0 {
		if _, err := conn.ExecContext(ctx, "SET enable_external_access = false"); err != nil {
			return fmt.Errorf("disabling external access: %w", err)
		}
	} else if len(allowedDirs) > 0 {
		entries := make([]string, 0, len(allowedDirs)+10)
		entries = append(entries, allowedDirs...)
		if needsExternal {
			entries = append(entries, sessionAllowedRemotePrefixes(e.Storage, sc)...)
		}
		quoted := make([]string, len(entries))
		for i, d := range entries {
			quoted[i] = quoteLiteral(d)
		}
		stmt := fmt.Sprintf("SET allowed_directories = [%s]", strings.Join(quoted, ", "))
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("setting allowed_directories: %w", err)
		}
		if _, err := conn.ExecContext(ctx, "SET enable_external_access = false"); err != nil {
			return fmt.Errorf("disabling external access after allowed_directories: %w", err)
		}
	} else {
		// External access is needed (e.g. S3/UC/remote catalog) and no local directories are allowed.
		if _, err := conn.ExecContext(ctx, "SET disabled_filesystems = 'LocalFileSystem'"); err != nil {
			return fmt.Errorf("disabling local filesystem: %w", err)
		}
	}

	if _, err := conn.ExecContext(ctx, "SET lock_configuration = true"); err != nil {
		return fmt.Errorf("locking DuckDB configuration: %w", err)
	}
	return nil
}
