package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

const sampleID = "12345678-1234-4123-8123-123456789abc"

func TestDeviceDigest(t *testing.T) {
	key := deviceDigest("windows", sampleID)
	if !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(key) ||
		key != deviceDigest("windows", " {"+strings.ToUpper(sampleID)+"}\n") ||
		key == deviceDigest("darwin", sampleID) ||
		key == deviceDigest("windows", "0"+sampleID[1:]) {
		t.Fatal("device digest must be canonical, scoped and stable")
	}
	for _, invalid := range []string{"", "no-id", "{" + sampleID, sampleID + "}", sampleID + "\n" + sampleID,
		"00000000-0000-0000-0000-000000000000", "FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF"} {
		if deviceDigest("windows", invalid) != "" {
			t.Fatal("invalid identifier did not fail closed")
		}
	}
}

func TestIORegistryParser(t *testing.T) {
	in := `+-o Mac  <class IOPlatformExpertDevice>
  {
    "IOPlatformSerialNumber" = "not-the-key"
    "IOPlatformUUID" = "` + strings.ToUpper(sampleID) + `"
  }
`
	if macDeviceDigest([]byte(in)) != deviceDigest("darwin", sampleID) {
		t.Fatal("platform UUID not found")
	}
	for _, invalid := range []string{in + in, strings.ReplaceAll(in, "IOPlatformUUID", "OtherUUID"),
		strings.ReplaceAll(in, strings.ToUpper(sampleID), "placeholder"), ""} {
		if macDeviceDigest([]byte(invalid)) != "" {
			t.Fatal("unexpected fallback platform identifier")
		}
	}
}

func TestDeviceConflictWithoutNetwork(t *testing.T) {
	a := fixtureApp(t)
	a.ticket = ai.Ticket{Token: "fixture-token", ExpiresAt: time.Now().Add(time.Minute)}
	a.events = map[string][]ai.Event{"fixture": {{Input: 10, Client: "codex"}}}
	a.device = func(context.Context) string { return deviceDigest("windows", sampleID) }
	old := client.Transport
	defer func() { client.Transport = old }()
	client.Transport = fakeTransport(func(req *http.Request) (*http.Response, error) {
		gz, err := gzip.NewReader(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		defer gz.Close()
		payload, err := io.ReadAll(gz)
		var upload ai.Upload
		if err != nil || json.Unmarshal(payload, &upload) != nil || upload.Device != deviceDigest("windows", sampleID) ||
			strings.Contains(string(payload), sampleID) {
			t.Fatal("upload must contain only the scoped digest")
		}
		w := httptest.NewRecorder()
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"server details not for display"}`)
		return w.Result(), nil
	})
	out := local(t, a, "upload", map[string]any{"sessions": []string{"fixture"}, "consent": true}, 409)
	if !a.bound || a.ticket.Token != "" || strings.Contains(out, "server details") || !strings.Contains(out, `"bound":true`) {
		t.Fatal("expected safe conflict notice")
	}
}
