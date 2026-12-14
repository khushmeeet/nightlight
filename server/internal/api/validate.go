package api

import (
	"math/rand/v2"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Input arrives from forms, so each field is first normalised (trimmed,
// lowercased where case does not matter) and then checked.

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// looksLikeEmail tells an email from a handle in a box that takes either.
// A handle may start with @ but has no other.
func looksLikeEmail(s string) bool {
	s = strings.TrimSpace(s)
	return strings.Contains(s, "@") && !strings.HasPrefix(s, "@")
}

func validateEmail(email string) error {
	if email == "" {
		return invalid("email", "Enter your email address.")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || !strings.Contains(email[strings.LastIndexByte(email, '@'):], ".") {
		return invalid("email", "That doesn't look like an email address.")
	}
	return nil
}

func validatePassword(field, password string) error {
	switch {
	case utf8.RuneCountInString(password) < 8:
		return invalid(field, "Use at least 8 characters for your password.")
	case len(password) > 256:
		return invalid(field, "Use at most 256 characters for your password.")
	}
	return nil
}

func normalizeHandle(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "@")
}

var (
	handlePattern = regexp.MustCompile(`^[a-z0-9_]{3,20}$`)
	// handlePrefix matches the start of a handle, as typed into a search.
	handlePrefix = regexp.MustCompile(`^[a-z0-9_]{1,20}$`)
)

// reservedHandles would make confusing profile or friend links.
var reservedHandles = map[string]bool{
	"admin": true, "api": true, "help": true, "me": true, "mod": true,
	"nightlight": true, "root": true, "settings": true, "support": true, "system": true,
}

func validateHandle(handle string) error {
	switch {
	case !handlePattern.MatchString(handle):
		return invalid("handle", "Use 3 to 20 letters, digits or underscores for your handle.")
	case reservedHandles[handle]:
		return invalid("handle", "That handle is taken.")
	}
	return nil
}

// normalizeName trims a display name and collapses runs of spaces.
func normalizeName(s string) string { return strings.Join(strings.Fields(s), " ") }

func validateName(name string) error {
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return invalid("name", "Enter a name.")
	case n > 40:
		return invalid("name", "Use at most 40 characters for your name.")
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return invalid("name", "Your name contains characters we can't show.")
	}
	return nil
}

var colourPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func validateColour(field, colour string) error {
	if !colourPattern.MatchString(colour) {
		return invalid(field, "Pick a colour as #rrggbb.")
	}
	return nil
}

// avatarColours are the quiet tones new accounts start with.
var avatarColours = []string{
	"#b4533c", "#c98a2b", "#6f8f3d", "#2f7d6d", "#3c6e9e",
	"#5b5aa0", "#8a4f8c", "#a8456a", "#7a6a58", "#4f6470",
}

func randomAvatarColour() string { return avatarColours[rand.IntN(len(avatarColours))] }
