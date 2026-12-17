package config

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type yamlEntry struct {
	scalar string
	block  bool
}

// parseYAMLMapping parses a top-level YAML mapping produced by the host.
// Unknown keys may hold nested collections or block scalars; they are kept as
// opaque entries and ignored by settings resolution.
func parseYAMLMapping(data []byte) (map[string]yamlEntry, error) {
	text := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	trimmed := strings.TrimSpace(string(text))
	if trimmed == "" {
		return map[string]yamlEntry{}, nil
	}
	if strings.HasPrefix(trimmed, "{") {
		return parseFlowMapping(trimmed)
	}
	out := make(map[string]yamlEntry)
	for _, rawLine := range strings.Split(string(text), "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			continue
		}
		trimmedLine := strings.TrimSpace(line)
		if strings.HasPrefix(trimmedLine, "#") || trimmedLine == "---" || trimmedLine == "..." {
			continue
		}
		keyRaw, valRaw, ok := splitMappingLine(line)
		if !ok {
			return nil, fmt.Errorf("invalid mapping line")
		}
		key, errKey := parseYAMLKey(keyRaw)
		if errKey != nil {
			return nil, errKey
		}
		if key == "" {
			return nil, errors.New("empty mapping key")
		}
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("duplicate mapping key %q", key)
		}
		if isBlockScalarIndicator(valRaw) || isFlowCollection(valRaw) {
			out[key] = yamlEntry{block: true}
			continue
		}
		val, errVal := parseYAMLScalar(valRaw)
		if errVal != nil {
			return nil, errVal
		}
		out[key] = yamlEntry{scalar: val}
	}
	return out, nil
}

func splitMappingLine(line string) (string, string, bool) {
	inSingle := false
	inDouble := false
	escaped := false
	for i := range len(line) {
		c := line[i]
		if inDouble {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case ':':
			if i+1 < len(line) && line[i+1] != ' ' && line[i+1] != '\t' {
				continue
			}
			return line[:i], line[i+1:], true
		case '#':
			if i > 0 && (line[i-1] == ' ' || line[i-1] == '\t') {
				return "", "", false
			}
		}
	}
	return "", "", false
}

func isFlowCollection(raw string) bool {
	s := strings.TrimSpace(raw)
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}

func parseYAMLKey(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("empty mapping key")
	}
	if s[0] == '"' || s[0] == '\'' {
		return parseYAMLScalar(s)
	}
	return s, nil
}

func isBlockScalarIndicator(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || (s[0] != '|' && s[0] != '>') {
		return false
	}
	for _, r := range s[1:] {
		if r == ' ' || r == '\t' {
			continue
		}
		if r == '+' || r == '-' || (r >= '0' && r <= '9') {
			continue
		}
		if r == '#' {
			return true
		}
		return false
	}
	return true
}

func parseYAMLScalar(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	switch s[0] {
	case '"':
		return parseDoubleQuoted(s)
	case '\'':
		return parseSingleQuoted(s)
	default:
		for i := range len(s) {
			if s[i] == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
				s = strings.TrimRight(s[:i], " \t")
				break
			}
		}
		return s, nil
	}
}

func parseDoubleQuoted(s string) (string, error) {
	var b strings.Builder
	i := 1
	for i < len(s) {
		c := s[i]
		if c == '"' {
			rest := strings.TrimSpace(s[i+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", errors.New("unexpected characters after double-quoted scalar")
			}
			return b.String(), nil
		}
		if c != '\\' {
			b.WriteByte(c)
			i++
			continue
		}
		i++
		if i >= len(s) {
			return "", errors.New("unterminated escape in double-quoted scalar")
		}
		esc := s[i]
		i++
		switch esc {
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case '/':
			b.WriteByte('/')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case '0':
			b.WriteByte(0)
		case 'a':
			b.WriteByte('\a')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'v':
			b.WriteByte('\v')
		case 'e':
			b.WriteByte(0x1b)
		case ' ':
			b.WriteByte(' ')
		case 'N':
			b.WriteRune('\u0085')
		case '_':
			b.WriteRune('\u00a0')
		case 'L':
			b.WriteRune('\u2028')
		case 'P':
			b.WriteRune('\u2029')
		case 'x', 'u', 'U':
			width := 2
			if esc == 'u' {
				width = 4
			} else if esc == 'U' {
				width = 8
			}
			if i+width > len(s) {
				return "", errors.New("truncated unicode escape")
			}
			var value rune
			for j := range width {
				digit := hexValue(s[i+j])
				if digit < 0 {
					return "", errors.New("invalid unicode escape")
				}
				value = value*16 + digit
			}
			if !utf8.ValidRune(value) {
				return "", errors.New("invalid unicode escape")
			}
			b.WriteRune(value)
			i += width
		default:
			return "", errors.New("unsupported escape in double-quoted scalar")
		}
	}
	return "", errors.New("unterminated double-quoted scalar")
}

func hexValue(c byte) rune {
	switch {
	case c >= '0' && c <= '9':
		return rune(c - '0')
	case c >= 'a' && c <= 'f':
		return rune(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return rune(c-'A') + 10
	default:
		return -1
	}
}

func parseSingleQuoted(s string) (string, error) {
	var b strings.Builder
	i := 1
	for i < len(s) {
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte('\'')
				i += 2
				continue
			}
			rest := strings.TrimSpace(s[i+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", errors.New("unexpected characters after single-quoted scalar")
			}
			return b.String(), nil
		}
		b.WriteByte(s[i])
		i++
	}
	return "", errors.New("unterminated single-quoted scalar")
}

func parseFlowMapping(text string) (map[string]yamlEntry, error) {
	s := strings.TrimSpace(text)
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
		return nil, errors.New("invalid flow mapping")
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	out := make(map[string]yamlEntry)
	if inner == "" {
		return out, nil
	}
	for _, item := range splitFlow(inner, ',') {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := splitFlow(item, ':')
		if len(parts) < 2 {
			return nil, errors.New("invalid flow mapping entry")
		}
		key, errKey := parseYAMLKey(parts[0])
		if errKey != nil {
			return nil, errKey
		}
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("duplicate mapping key %q", key)
		}
		rawVal := strings.Join(parts[1:], ":")
		if isFlowCollection(rawVal) {
			out[key] = yamlEntry{block: true}
			continue
		}
		val, errVal := parseYAMLScalar(rawVal)
		if errVal != nil {
			return nil, errVal
		}
		out[key] = yamlEntry{scalar: val}
	}
	return out, nil
}

func splitFlow(s string, separator byte) []string {
	var parts []string
	depth := 0
	inSingle := false
	inDouble := false
	escaped := false
	start := 0
	for i := range len(s) {
		c := s[i]
		if inDouble {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		default:
			if c == separator && depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}
