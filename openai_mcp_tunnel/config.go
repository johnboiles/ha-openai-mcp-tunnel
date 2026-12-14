package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const maxOptions = 128 << 10

type tunnel struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	ID      string `json:"tunnel_id"`
	Key     string `json:"runtime_api_key"`
	URL     string `json:"mcp_server_url"`
	Token   string `json:"mcp_access_token"`
}

var (
	label    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	tunnelID = regexp.MustCompile(`^tunnel_([a-z0-9]{4}_)?[a-z0-9]{32}$`)
	secret   = regexp.MustCompile(`^[a-zA-Z0-9._~+/-]{16,}={0,2}$`)
	appHost  = regexp.MustCompile(`^(local|[0-9a-f]{8})-[a-z0-9][a-z0-9-]{0,53}$`)
	hostname = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*$`)
	endpoint = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)
)

// Only direct Supervisor-network destinations may receive a bearer over HTTP.
// Accept a single plain endpoint, never the runtime's extended target syntax.
func validTarget(raw string) bool {
	if len(raw) > 512 || strings.ContainsAny(raw, "#?%,\\") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.Host == "" || u.RawPath != "" ||
		!endpoint.MatchString(u.Path) || path.Clean(u.Path) != u.Path {
		return false
	}
	host := u.Hostname()
	if !hostname.MatchString(host) || strings.HasSuffix(u.Host, ":") || strings.Contains(host, "..") {
		return false
	}
	if u.Port() != "" {
		port, e := strconv.ParseUint(u.Port(), 10, 16)
		if e != nil || port == 0 {
			return false
		}
	}
	if u.Scheme == "https" {
		return !strings.EqualFold(host, "localhost") && net.ParseIP(host) == nil && strings.Contains(host, ".")
	}
	if u.Scheme != "http" {
		return false
	}
	if u.Host == "homeassistant:8123" {
		return u.Path == "/api/mcp" || u.Path == "/api/mcp/assist"
	}
	return appHost.MatchString(host) && u.Port() != "" && strings.HasSuffix(u.Path, "/mcp")
}

func loadOptions(filename string) ([]tunnel, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, errors.New("cannot open app options")
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil || !s.Mode().IsRegular() || s.Mode().Perm()&0077 != 0 {
		return nil, errors.New("options must be an owner-only regular file")
	}
	return parseOptions(f)
}

func parseOptions(r io.Reader) ([]tunnel, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxOptions+1))
	if err != nil || len(data) > maxOptions {
		return nil, errors.New("cannot read options or file too large")
	}
	var cfg struct {
		Tunnels []tunnel `json:"tunnels"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || cfg.Tunnels == nil || len(cfg.Tunnels) > 8 {
		// JSON errors can contain secret data. Never report raw input or parser errors.
		return nil, errors.New("expected a tunnels list with at most eight entries")
	}
	var active []tunnel
	names, ids, tokens := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, t := range cfg.Tunnels {
		if !t.Enabled {
			continue
		}
		var problem string
		switch {
		case !label.MatchString(t.Name) || names[t.Name]:
			problem = "choose a unique short lowercase name"
		case !tunnelID.MatchString(t.ID) || ids[t.ID]:
			problem = "check tunnel_id and remove duplicates"
		case !validTarget(t.URL):
			problem = "expected a trusted HTTPS or internal MCP endpoint"
		case !strings.HasPrefix(t.Key, "sk-") || strings.HasPrefix(t.Token, "sk-"):
			problem = "expected an OpenAI runtime key and a separate non-OpenAI server token"
		case len(t.Key) > 4096 || len(t.Token) > 4096 || !secret.MatchString(t.Key) || !secret.MatchString(t.Token):
			problem = "check runtime key and bare access token"
		case t.Key == t.Token || tokens[t.Key] || tokens[t.Token]:
			problem = "use separate credentials for every connection"
		}
		if problem != "" {
			return nil, fmt.Errorf("entry %d: %s", i+1, problem)
		}
		names[t.Name], ids[t.ID], tokens[t.Key], tokens[t.Token] = true, true, true, true
		active = append(active, t)
	}
	return active, nil
}
