package tenancy

import (
	"fmt"
	"strings"

	"mosaic/domain/shared"
)

const (
	LocaleZhCN    = "zh-CN"
	LocaleEnUS    = "en-US"
	DefaultLocale = LocaleZhCN
)

// NormalizeLocale trims raw and validates the exact allowlist without case folding.
// Empty or whitespace-only input falls back to zh-CN; anything outside the allowlist is invalid.
func NormalizeLocale(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return LocaleZhCN, nil
	}
	if trimmed == LocaleZhCN || trimmed == LocaleEnUS {
		return trimmed, nil
	}
	return "", fmt.Errorf("%w: unsupported locale %q", shared.ErrInvalidArgument, trimmed)
}

// ResolveLocale maps stored or context locale values to a supported locale, defaulting to zh-CN.
func ResolveLocale(locale string) string {
	if locale == LocaleEnUS {
		return LocaleEnUS
	}
	return LocaleZhCN
}

func IsSupportedLocale(locale string) bool {
	return locale == LocaleZhCN || locale == LocaleEnUS
}
