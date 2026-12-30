package main

import (
	"regexp"
	"strings"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

var uuidText = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// The account, selected records, install location and pairing ticket never
// enter the device key. Scope it to this service, report year and platform.
// Never substitute a random value for a missing system identifier.
func deviceDigest(platform, value string) string {
	id := strings.ToLower(strings.TrimSpace(value))
	if strings.HasPrefix(id, "{") && strings.HasSuffix(id, "}") {
		id = id[1 : len(id)-1]
	}
	if !uuidText.MatchString(id) || id == "00000000-0000-0000-0000-000000000000" ||
		id == "ffffffff-ffff-ffff-ffff-ffffffffffff" {
		return ""
	}
	return ai.Digest("device", site+apiRoot+platform, id)
}

var platformUUID = regexp.MustCompile(`(?m)^[\t |]*"IOPlatformUUID"[\t ]*=[\t ]*"([^"\r\n]+)"[\t \r]*$`)

// Keep this parser portable so that non-Mac builds can exercise the fixture.
func macDeviceDigest(data []byte) string {
	matches := platformUUID.FindAllSubmatch(data, 2)
	if len(matches) != 1 {
		return ""
	}
	return deviceDigest("darwin", string(matches[0][1]))
}
