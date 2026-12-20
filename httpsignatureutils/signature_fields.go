package httpsignatureutils

import (
	"strconv"
	"strings"
)

type signatureInputMember struct {
	label            string
	components       []string
	params           map[string]string
	serializedParams string
}

func splitDictionaryMembers(header string) ([]string, bool) {
	var members []string
	var current strings.Builder
	inQuotes := false
	depth := 0

	for i := 0; i < len(header); i++ {
		char := header[i]
		if char == '"' && (i == 0 || header[i-1] != '\\') {
			inQuotes = !inQuotes
		} else if !inQuotes && char == '(' {
			depth++
		} else if !inQuotes && char == ')' {
			depth--
			if depth < 0 {
				return nil, false
			}
		}

		if char == ',' && !inQuotes && depth == 0 {
			member := strings.TrimSpace(current.String())
			if member == "" {
				return nil, false
			}
			members = append(members, member)
			current.Reset()
			continue
		}
		current.WriteByte(char)
	}

	if inQuotes || depth != 0 {
		return nil, false
	}
	member := strings.TrimSpace(current.String())
	if member == "" {
		return nil, false
	}
	members = append(members, member)
	return members, true
}

func parseSignatureInput(header string) ([]signatureInputMember, error) {
	members, ok := splitDictionaryMembers(header)
	if !ok {
		return nil, ErrInvalidSignature
	}

	parsed := make([]signatureInputMember, 0, len(members))
	seen := map[string]struct{}{}
	for _, member := range members {
		eq := strings.IndexByte(member, '=')
		if eq <= 0 {
			return nil, ErrInvalidSignature
		}
		label := member[:eq]
		serialized := member[eq+1:]
		if _, exists := seen[label]; exists {
			return nil, ErrInvalidSignature
		}
		components, params, ok := parseSignatureParams(serialized)
		if !ok || params["keyid"] == "" || params["created"] == "" {
			return nil, ErrInvalidSignature
		}
		if _, err := strconv.ParseInt(params["created"], 10, 64); err != nil {
			return nil, ErrInvalidSignature
		}
		seen[label] = struct{}{}
		parsed = append(parsed, signatureInputMember{
			label:            label,
			components:       components,
			params:           params,
			serializedParams: serialized,
		})
	}
	if len(parsed) == 0 {
		return nil, ErrInvalidSignature
	}
	return parsed, nil
}

func parseSignatureParams(serialized string) ([]string, map[string]string, bool) {
	if !strings.HasPrefix(serialized, "(") {
		return nil, nil, false
	}
	close := strings.IndexByte(serialized, ')')
	if close < 0 {
		return nil, nil, false
	}

	inner := strings.TrimSpace(serialized[1:close])
	var components []string
	if inner != "" {
		for _, component := range strings.Fields(inner) {
			components = append(components, strings.Trim(component, `"`))
		}
	}

	params := map[string]string{}
	rest := serialized[close+1:]
	if rest != "" && !strings.HasPrefix(rest, ";") {
		return nil, nil, false
	}
	if rest != "" {
		for _, part := range strings.Split(rest, ";")[1:] {
			eq := strings.IndexByte(part, '=')
			if eq <= 0 {
				return nil, nil, false
			}
			name := part[:eq]
			value := strings.Trim(part[eq+1:], `"`)
			if name == "" || value == "" {
				return nil, nil, false
			}
			if _, exists := params[name]; exists {
				return nil, nil, false
			}
			params[name] = value
		}
	}
	return components, params, true
}

func parseSignatureHeader(header string) (map[string]string, error) {
	members, ok := splitDictionaryMembers(header)
	if !ok {
		return nil, ErrInvalidSignature
	}
	signatures := map[string]string{}
	for _, member := range members {
		eq := strings.IndexByte(member, '=')
		if eq <= 0 {
			return nil, ErrInvalidSignature
		}
		label := member[:eq]
		value := member[eq+1:]
		if _, exists := signatures[label]; exists || !strings.HasPrefix(value, ":") || !strings.HasSuffix(value, ":") || len(value) < 3 {
			return nil, ErrInvalidSignature
		}
		signatures[label] = value[1 : len(value)-1]
	}
	if len(signatures) == 0 {
		return nil, ErrInvalidSignature
	}
	return signatures, nil
}
