package tenancy

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"mosaic/domain/shared"
)

const DefaultTimezone = "UTC"

// NormalizeTimezone trims raw and validates it as an IANA timezone name.
// Empty/whitespace resets to UTC; "Local" is rejected so users pick an explicit zone.
func NormalizeTimezone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultTimezone, nil
	}
	if strings.EqualFold(trimmed, "Local") {
		return "", fmt.Errorf("%w: unsupported timezone %q", shared.ErrInvalidArgument, trimmed)
	}
	if _, err := time.LoadLocation(trimmed); err != nil {
		return "", fmt.Errorf("%w: unsupported timezone %q", shared.ErrInvalidArgument, trimmed)
	}
	return trimmed, nil
}

// ResolveTimezone maps stored/empty values to a displayable IANA name, defaulting to UTC.
func ResolveTimezone(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "Local") {
		return DefaultTimezone
	}
	if _, err := time.LoadLocation(trimmed); err != nil {
		return DefaultTimezone
	}
	return trimmed
}
