package clients

import (
	"fmt"
	"strconv"
	"strings"
)

// supportedCLICompatibilityRanges records the exact CLI versions exercised by
// the disposable-profile integration tests. Bounds are inclusive; a point
// range deliberately keeps unverified versions in detection-only mode.
var supportedCLICompatibilityRanges = map[string]struct {
	Minimum string
	Maximum string
}{
	"claude-code": {Minimum: "2.1.332", Maximum: "2.1.332"},
	"codex-cli":   {Minimum: "0.146.1", Maximum: "0.146.1"},
	"opencode":    {Minimum: "2.6.4", Maximum: "2.6.4"},
	"gemini-cli":  {Minimum: "0.74.1", Maximum: "0.74.1"},
}

func SupportedVersionRange(clientID string) (minimum, maximum string, ok bool) {
	rangeForClient, ok := supportedCLICompatibilityRanges[clientID]
	if !ok {
		return "", "", false
	}
	return rangeForClient.Minimum, rangeForClient.Maximum, true
}

func IsSupportedVersion(clientID, version string) bool {
	minimumVersion, maximumVersion, ok := SupportedVersionRange(clientID)
	if !ok || version == "" {
		return false
	}
	minimum, minErr := compareVersions(version, minimumVersion)
	maximum, maxErr := compareVersions(version, maximumVersion)
	return minErr == nil && maxErr == nil && minimum >= 0 && maximum <= 0
}

func ParseVersionOutput(clientID string, output []byte) (string, error) {
	fields := strings.Fields(string(output))
	if clientID == "codex-cli" {
		for i, field := range fields {
			if strings.EqualFold(strings.Trim(field, ":"), "codex-cli") && i+1 < len(fields) {
				candidate := strings.TrimPrefix(fields[i+1], "v")
				if _, err := compareVersions(candidate, "0.0.0"); err == nil {
					return candidate, nil
				}
			}
		}
		return "", fmt.Errorf("%s CLI returned no semantic version", clientID)
	}
	for _, field := range fields {
		candidate := strings.TrimPrefix(field, "v")
		if _, err := compareVersions(candidate, "0.0.0"); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%s CLI returned no semantic version", clientID)
}

func compareVersions(a, b string) (int, error) {
	parse := func(value string) ([]int, error) {
		parts := strings.Split(value, ".")
		if len(parts) != 3 {
			return nil, fmt.Errorf("invalid semantic version %q", value)
		}
		values := make([]int, 3)
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("invalid semantic version %q", value)
			}
			values[i] = n
		}
		return values, nil
	}
	left, err := parse(a)
	if err != nil {
		return 0, err
	}
	right, err := parse(b)
	if err != nil {
		return 0, err
	}
	for i := range left {
		if left[i] < right[i] {
			return -1, nil
		}
		if left[i] > right[i] {
			return 1, nil
		}
	}
	return 0, nil
}
