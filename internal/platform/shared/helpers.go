package shared

import (
	"net/url"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// SafeNotificationLink keeps app-relative or http(s) links; javascript:/data: would execute in the app origin, so all else is "".
func SafeNotificationLink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//") {
		return link
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" {
		return ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return link
}

// NormalizeEmail lowercases emails (RFC 5321); mixed-case squatting defeated uniqueness and hijacked invites.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func Ternary[T any](condition bool, trueVal T, falseVal T) T {
	if condition {
		return trueVal
	}
	return falseVal
}

func CapitalizeFirstLetter(str string) string {
	return cases.Title(language.English, cases.Compact).String(str)
}

func CamelCaseToSentenceCase(str string) string {
	splitWords := []string{}

	currentWord := ""
	for i, letter := range str {
		if unicode.IsUpper(letter) && i > 0 {
			splitWords = append(splitWords, CapitalizeFirstLetter(currentWord))
			currentWord = ""
		}
		currentWord += string(letter)
	}
	splitWords = append(splitWords, CapitalizeFirstLetter(currentWord))
	return strings.Join(splitWords, " ")
}

func GenerateUuidV7() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func StringToUuid(id string) (uuid.UUID, error) {
	val, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, err
	}
	return val, nil
}

// UUIDsToStrings flattens ids for JSON payloads and workflow trigger data.
func UUIDsToStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

// SafeFileName keeps a name from splitting headers: drops path segments, CR, LF, quotes, backslashes and control characters.
func SafeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 32 || r == 127 {
			return -1
		}
		return r
	}, filepath.Base(name))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}
