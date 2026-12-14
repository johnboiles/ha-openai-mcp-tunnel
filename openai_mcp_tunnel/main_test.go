package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(n string) tunnel {
	return tunnel{Name: "unit-" + n, Enabled: true, ID: "tunnel_" + strings.Repeat(n, 32),
		Key: "sk-test-" + strings.Repeat(n, 40), Token: "test-credential-" + strings.Repeat(n, 28),
		URL: "http://homeassistant:8123/api/mcp/assist"}
}

func encode(ts ...tunnel) []byte {
	data, _ := json.Marshal(map[string]any{"tunnels": ts})
	return data
}

func TestTargetPolicy(t *testing.T) {
	for _, s := range []string{"https://ha.example.org/api/mcp", "http://homeassistant:8123/api/mcp",
		"http://homeassistant:8123/api/mcp/assist", "http://local-board:8789/mcp", "http://12ab34cd-board:8080/v1/mcp"} {
		if !validTarget(s) {
			t.Errorf("expected valid %q", s)
		}
	}
	for _, s := range []string{"", "file:///tmp/data", "http://public.example.org/mcp", "http://supervisor/core/api/mcp",
		"http://homeassistant:8123/api/services", "http://homeassistant:8123/api/mcp/assist?key=x",
		"https://x:y@board.example.org/mcp", "https://board.example.org/../mcp",
		"https://board.example.org/mcp#x", "https://board.example.org/mcp,channel=foo",
		"https://board.example.org/%2fsecrets", "https://board.example.org/mcp\nX: foo",
		"https://board.example.org:65536/mcp", "http://127.0.0.1/mcp", "http://local-board.example.org:80/mcp",
		"http://homeassistant:8123/mcp", "http://local-device:8789/api/state", "https://192.0.2.1/mcp"} {
		if validTarget(s) {
			t.Errorf("unexpected valid %q", s)
		}
	}
}

func TestServiceTunnelIDs(t *testing.T) {
	suffix := strings.Repeat("gz19", 8)
	legacy, plain, namespaced := fixture("a"), fixture("b"), fixture("c")
	plain.ID = "tunnel_" + suffix
	namespaced.ID = "tunnel_x3z9_" + suffix
	got, err := parseOptions(bytes.NewReader(encode(legacy, plain, namespaced)))
	if err != nil || len(got) != 3 || got[0] != legacy || got[1] != plain || got[2] != namespaced {
		t.Fatal("preserve complete legacy, alphanumeric and namespaced IDs")
	}

	for _, id := range []string{
		"tunnel_" + suffix[:31], "tunnel_" + suffix + "0", "tunnel_" + strings.ToUpper(suffix),
		"tunnel_abc_" + suffix, "tunnel_abcde_" + suffix, "tunnel_abC1_" + suffix,
		"tunnel_abc-_" + suffix, "tunnel_ab12_cd34_" + suffix, namespaced.ID + "\n",
	} {
		bad := fixture("a")
		bad.ID = id
		if _, err := parseOptions(bytes.NewReader(encode(bad))); err == nil {
			t.Errorf("accepted invalid tunnel ID %q", id)
		}
	}
}

func TestValidateAllBeforeStarting(t *testing.T) {
	a, b := fixture("a"), fixture("b")
	entries, err := parseOptions(bytes.NewReader(encode(a, b, tunnel{Enabled: false})))
	if err != nil || len(entries) != 2 || entries[1] != b {
		t.Fatal("two active entries expected")
	}
	for _, bad := range []func(*tunnel){
		func(v *tunnel) { v.Name = a.Name }, func(v *tunnel) { v.ID = a.ID },
		func(v *tunnel) { v.Token = a.Token }, func(v *tunnel) { v.Key = a.Key },
		func(v *tunnel) { v.Key = a.Token }, func(v *tunnel) { v.Key = v.Token },
		func(v *tunnel) { v.Name = "../name" }, func(v *tunnel) { v.ID = "test" },
		func(v *tunnel) { v.URL = "http://bad.example.org/" + a.Token },
		func(v *tunnel) { v.Key = "" }, func(v *tunnel) { v.Token = "Bearer " + v.Token },
		func(v *tunnel) { v.Token += "\r\nHeader: extra" }, func(v *tunnel) { v.Key = "sk-" + strings.Repeat("a", 4097) },
		func(v *tunnel) { v.Key, v.Token = v.Token, v.Key },
	} {
		v := b
		bad(&v)
		got, err := parseOptions(bytes.NewReader(encode(a, v)))
		if got != nil || err == nil || strings.Contains(err.Error(), a.Token) {
			t.Fatal("rejected options must be private and atomic")
		}
	}
}

func TestBoundedOptions(t *testing.T) {
	tests := []string{`{}`, `{"tunnels":null}`, `{"tunnels":[],"extra":true}`, `{"tunnels":[]}{}`,
		string(encode(make([]tunnel, 9)...)), `{"tunnels":[]}` + strings.Repeat(" ", maxOptions)}
	for _, s := range tests {
		if _, err := parseOptions(strings.NewReader(s)); err == nil {
			t.Error("invalid document accepted")
		}
	}
	f := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(f, []byte(`{"tunnels":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOptions(f); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOptions(f); err == nil {
		t.Fatal("readable options accepted")
	}
}

func TestChildBoundary(t *testing.T) {
	t.Setenv("SUPERVISOR_TOKEN", "never-pass-this")
	t.Setenv("HTTPS_PROXY", "never-pass-this")
	t.Setenv("CONTROL_PLANE_BASE_URL", "never-pass-this")
	a := fixture("a")
	c := command(a, 32001, "/test")
	fields := strings.Join(c.Args, " ") + strings.Join(c.Env, " ")
	for _, s := range []string{"never-pass-this", a.Key, a.Token, "http_proxy", "MCP_COMMAND="} {
		if strings.Contains(fields, s) {
			t.Error("unexpected value in worker environment or arguments")
		}
	}
	for _, s := range []string{"MCP_OAUTH_DISCOVERY=disabled", "HEALTH_UNIX_SOCKET=/test/health.sock",
		"Authorization: file:/test/bearer", "--control-plane.api-key=file:/test/runtime"} {
		if !strings.Contains(fields, s) {
			t.Errorf("missing %q", s)
		}
	}
	cr := c.SysProcAttr.Credential
	if cr.Uid != 32001 || cr.Gid != 32001 || cr.NoSetGroups || len(cr.Groups) > 0 {
		t.Error("child identity not isolated")
	}
}

func TestConnectionRequiresSuccessfulPoll(t *testing.T) {
	for _, test := range []struct {
		body, want string
		live       bool
	}{
		{`{"schema_version":1,"status":"ok","details":{"last_success":"2026-01-01T00:00:00Z"}}`, "connected", true},
		{`{"schema_version":1,"status":"ok"}`, "waiting", true},
		{`{"schema_version":1,"status":"degraded","details":{"http_status":401,"last_success":"2026-01-01T00:00:00Z"}}`, "access denied", true},
		{`{"schema_version":1,"status":"degraded","debug":"private-value"}`, "OpenAI connection degraded", true},
		{`{"ready":true}`, "unrecognized", false},
		{`not-json`, "unrecognized", false},
	} {
		got, live := classify(strings.NewReader(test.body))
		if !strings.HasPrefix(got, test.want) || strings.Contains(got, "private-value") || live != test.live {
			t.Errorf("unexpected status %q", got)
		}
	}
}
