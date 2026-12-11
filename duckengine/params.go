package duckengine

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// QueryParam represents a typed parameter value for SQL template substitution ({{param}}).
type QueryParam struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	Default string `json:"default,omitempty"`
}

var (
	paramNameRe   = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,63}$`)
	paramNumberRe = regexp.MustCompile(`^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$`)
	paramDateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:?\d{2})?)?$`)
)

type parsedPlaceholder struct {
	name       string
	paramType  string
	defaultVal string
	hasDefault bool
}

// parsePlaceholder parses the inside of {{...}}:
//   - {{param}}
//   - {{param:default}}
//   - {{param|type}}
//   - {{param|type:default}}
func parsePlaceholder(inner string) (parsedPlaceholder, error) {
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return parsedPlaceholder{}, fmt.Errorf("empty SQL parameter placeholder {{}}")
	}

	var head, defaultVal string
	hasDefault := false
	if colonIdx := strings.IndexByte(trimmed, ':'); colonIdx >= 0 {
		head = strings.TrimSpace(trimmed[:colonIdx])
		defaultVal = strings.TrimSpace(trimmed[colonIdx+1:])
		hasDefault = true
	} else {
		head = trimmed
	}

	var name, paramType string
	if pipeIdx := strings.IndexByte(head, '|'); pipeIdx >= 0 {
		name = strings.TrimSpace(head[:pipeIdx])
		paramType = strings.ToLower(strings.TrimSpace(head[pipeIdx+1:]))
	} else {
		name = head
	}

	if !paramNameRe.MatchString(name) {
		return parsedPlaceholder{}, fmt.Errorf("invalid SQL parameter name %q", name)
	}
	if paramType != "" {
		if !isValidParamType(paramType) {
			return parsedPlaceholder{}, fmt.Errorf("unsupported SQL parameter type %q for parameter %q (expected string, number, boolean, date, or identifier)", paramType, name)
		}
	}

	return parsedPlaceholder{
		name:       name,
		paramType:  paramType,
		defaultVal: defaultVal,
		hasDefault: hasDefault,
	}, nil
}

func isValidParamType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "string", "number", "boolean", "date", "identifier":
		return true
	default:
		return false
	}
}

// SubstituteSQLParams replaces {{param}}, {{param:default}}, and {{param|type:default}}
// placeholders in rawSQL with safely formatted, type-validated SQL literals/identifiers.
// Single-quoted string literals ('...') and SQL comments (-- and /* ... */) are skipped.
func SubstituteSQLParams(rawSQL string, params []QueryParam) (string, error) {
	if !strings.Contains(rawSQL, "{{") {
		return rawSQL, nil
	}

	byName := make(map[string]QueryParam, len(params))
	for _, p := range params {
		name := strings.TrimSpace(p.Name)
		if name != "" {
			byName[name] = p
		}
	}

	var out strings.Builder
	out.Grow(len(rawSQL))

	n := len(rawSQL)
	i := 0
	for i < n {
		// 1. Skip single-quoted SQL string literals (with '' escape).
		if rawSQL[i] == '\'' {
			start := i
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
			out.WriteString(rawSQL[start:i])
			continue
		}

		// 2. Skip single-line comments (-- ...\n).
		if rawSQL[i] == '-' && i+1 < n && rawSQL[i+1] == '-' {
			start := i
			i += 2
			for i < n && rawSQL[i] != '\n' {
				i++
			}
			out.WriteString(rawSQL[start:i])
			continue
		}

		// 3. Skip block comments (/* ... */).
		if rawSQL[i] == '/' && i+1 < n && rawSQL[i+1] == '*' {
			start := i
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if rawSQL[i] == '/' && i+1 < n && rawSQL[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if rawSQL[i] == '*' && i+1 < n && rawSQL[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			out.WriteString(rawSQL[start:i])
			continue
		}

		// 4. Parse {{ ... }} placeholder.
		if rawSQL[i] == '{' && i+1 < n && rawSQL[i+1] == '{' {
			closeRel := strings.Index(rawSQL[i+2:], "}}")
			if closeRel < 0 {
				return "", fmt.Errorf("unclosed SQL parameter placeholder starting near %q", rawSQL[i:min(n, i+24)])
			}
			inner := rawSQL[i+2 : i+2+closeRel]
			ph, err := parsePlaceholder(inner)
			if err != nil {
				return "", err
			}

			resolved, err := resolvePlaceholder(ph, byName)
			if err != nil {
				return "", err
			}
			out.WriteString(resolved)
			i = i + 2 + closeRel + 2
			continue
		}

		out.WriteByte(rawSQL[i])
		i++
	}

	return out.String(), nil
}

func resolvePlaceholder(ph parsedPlaceholder, byName map[string]QueryParam) (string, error) {
	supplied, hasSupplied := byName[ph.name]

	paramType := ph.paramType
	if hasSupplied && strings.TrimSpace(supplied.Type) != "" {
		t := strings.ToLower(strings.TrimSpace(supplied.Type))
		if !isValidParamType(t) {
			return "", fmt.Errorf("unsupported SQL parameter type %q for parameter %q", supplied.Type, ph.name)
		}
		if paramType == "" {
			paramType = t
		}
	}
	if paramType == "" {
		paramType = "string"
	}

	var val string
	hasVal := false
	if hasSupplied && supplied.Value != "" {
		val = supplied.Value
		hasVal = true
	} else if hasSupplied && supplied.Default != "" {
		val = supplied.Default
		hasVal = true
	} else if ph.hasDefault {
		val = ph.defaultVal
		hasVal = true
	}

	if !hasVal {
		return "", fmt.Errorf("missing required value for SQL parameter %q", ph.name)
	}

	return formatParamLiteral(ph.name, paramType, val)
}

func formatParamLiteral(name, paramType, raw string) (string, error) {
	switch paramType {
	case "string":
		return quoteLiteral(raw), nil

	case "number":
		trimmed := strings.TrimSpace(raw)
		if !paramNumberRe.MatchString(trimmed) {
			return "", fmt.Errorf("SQL parameter %q expects a valid number, got %q", name, raw)
		}
		f, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("SQL parameter %q expects a finite number, got %q", name, raw)
		}
		return trimmed, nil

	case "boolean":
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "true":
			return "TRUE", nil
		case "false":
			return "FALSE", nil
		default:
			return "", fmt.Errorf("SQL parameter %q expects a boolean (true or false), got %q", name, raw)
		}

	case "date":
		trimmed := strings.TrimSpace(raw)
		if !paramDateRe.MatchString(trimmed) {
			return "", fmt.Errorf("SQL parameter %q expects an ISO date or timestamp (YYYY-MM-DD), got %q", name, raw)
		}
		return quoteLiteral(trimmed), nil

	case "identifier":
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return "", fmt.Errorf("SQL parameter %q expects a non-empty identifier", name)
		}
		parts := strings.Split(trimmed, ".")
		quoted := make([]string, 0, len(parts))
		for _, part := range parts {
			if !IsValidIdentifier(part) {
				return "", fmt.Errorf("SQL parameter %q contains invalid identifier %q", name, raw)
			}
			quoted = append(quoted, quoteIdent(part))
		}
		return strings.Join(quoted, "."), nil

	default:
		return "", fmt.Errorf("unsupported SQL parameter type %q for parameter %q", paramType, name)
	}
}
