package tenancy

import (
	"fmt"
	"strings"

	"mosaic/domain/shared"
)

const DefaultAppearance = "auto"

// NormalizeAppearance trims/lowercases raw and accepts only auto/light/dark.
// Empty/whitespace resets to auto (follow the operating system).
func NormalizeAppearance(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return DefaultAppearance, nil
	}
	switch trimmed {
	case "auto", "light", "dark":
		return trimmed, nil
	default:
		return "", fmt.Errorf("%w: unsupported appearance %q", shared.ErrInvalidArgument, strings.TrimSpace(raw))
	}
}

// ResolveAppearance maps stored/unknown values to a displayable appearance, defaulting to auto.
func ResolveAppearance(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	switch trimmed {
	case "auto", "light", "dark":
		return trimmed
	default:
		return DefaultAppearance
	}
}
