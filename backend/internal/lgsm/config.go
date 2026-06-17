package lgsm

import (
	"bufio"
	"fmt"
	"regexp"
	"strings"
)

type ConfigEntry struct {
	Key      string `json:"key,omitempty"`
	Value    string `json:"value,omitempty"`
	Raw      string `json:"raw"`
	Comment  bool   `json:"comment"`
	Blank    bool   `json:"blank"`
	Secret   bool   `json:"secret"`
	Editable bool   `json:"editable"`
}

var assignmentPattern = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

func ParseConfig(data string, editable bool) []ConfigEntry {
	scanner := bufio.NewScanner(strings.NewReader(data))
	entries := make([]ConfigEntry, 0)
	for scanner.Scan() {
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		entry := ConfigEntry{Raw: raw, Editable: editable}
		switch {
		case trimmed == "":
			entry.Blank = true
		case strings.HasPrefix(trimmed, "#"):
			entry.Comment = true
		default:
			match := assignmentPattern.FindStringSubmatch(raw)
			if len(match) == 3 {
				entry.Key = match[1]
				entry.Value = unquoteShellValue(strings.TrimSpace(match[2]))
				entry.Secret = IsSecretKey(entry.Key)
			}
		}
		entries = append(entries, entry)
	}
	return entries
}

func RenderConfig(entries []ConfigEntry) string {
	var builder strings.Builder
	for index, entry := range entries {
		if entry.Key == "" || entry.Comment || entry.Blank {
			builder.WriteString(entry.Raw)
		} else {
			builder.WriteString(entry.Key)
			builder.WriteString("=")
			builder.WriteString(quoteShellValue(entry.Value))
		}
		if index < len(entries)-1 {
			builder.WriteString("\n")
		}
	}
	return builder.String()
}

func UpdateConfigValue(data, key, value string) (string, error) {
	if !assignmentPattern.MatchString(key + "=") {
		return "", fmt.Errorf("invalid config key %q", key)
	}
	entries := ParseConfig(data, true)
	for index := range entries {
		if entries[index].Key == key {
			entries[index].Value = value
			return RenderConfig(entries), nil
		}
	}
	if strings.TrimSpace(data) != "" && !strings.HasSuffix(data, "\n") {
		data += "\n"
	}
	return data + key + "=" + quoteShellValue(value), nil
}

func RedactedEntries(entries []ConfigEntry, revealSecrets bool) []ConfigEntry {
	copyEntries := make([]ConfigEntry, len(entries))
	copy(copyEntries, entries)
	if revealSecrets {
		return copyEntries
	}
	for index := range copyEntries {
		if copyEntries[index].Secret {
			copyEntries[index].Value = "********"
		}
	}
	return copyEntries
}

func IsSecretKey(key string) bool {
	lower := strings.ToLower(key)
	for _, marker := range []string{"password", "passwd", "secret", "token", "apikey", "api_key", "webhook", "steamuser", "steampass"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func unquoteShellValue(value string) string {
	if len(value) >= 2 {
		if value[0] == '"' && value[len(value)-1] == '"' {
			return strings.ReplaceAll(value[1:len(value)-1], `\"`, `"`)
		}
		if value[0] == '\'' && value[len(value)-1] == '\'' {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func quoteShellValue(value string) string {
	if value == "" {
		return `""`
	}
	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `"` + escaped + `"`
}
