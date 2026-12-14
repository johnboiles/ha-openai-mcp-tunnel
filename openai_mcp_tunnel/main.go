// The supervisor only manages child processes. MCP traffic never passes through it.
package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const runtimeBinary = "/tunnel-client-runtime"

func main() {
	log.SetFlags(0)
	syscall.Umask(0077)
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		log.Fatal("cannot disable core dumps")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	tunnels, err := loadOptions("/data/options.json")
	if err != nil {
		log.Fatal(err)
	}
	if len(tunnels) == 0 {
		log.Print("No enabled tunnels. Configure the app and restart.")
		<-ctx.Done()
		return
	}
	var group sync.WaitGroup
	for i, t := range tunnels {
		group.Add(1)
		go func() { defer group.Done(); supervise(ctx, t, 32000+i) }()
	}
	group.Wait()
}

func supervise(ctx context.Context, t tunnel, uid int) {
	backoff := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		reason := run(ctx, t, uid)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 2*time.Minute {
			backoff = time.Second
		}
		delay := backoff + rand.N(backoff/4)
		log.Printf("[%s] %s. Retrying in %s", t.Name, reason, delay.Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		backoff = min(time.Minute, backoff*2)
	}
}

func writeSecret(dir, name, value string, uid int) error {
	filename := filepath.Join(dir, name)
	if err := os.WriteFile(filename, []byte(value), 0400); err != nil {
		return err
	}
	return os.Chown(filename, uid, uid)
}

func command(t tunnel, uid int, dir string) *exec.Cmd {
	cmd := exec.Command(runtimeBinary, "run", "--control-plane.api-key=file:"+dir+"/runtime")
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(uid)}}
	// No inherited Supervisor tokens, proxies, debug or tracing variables.
	// Upstream logs may contain URLs or server errors. Leave stdout/stderr on /dev/null.
	cmd.Env = []string{
		"HOME=" + dir, "TMPDIR=" + dir, "GOMAXPROCS=2", "GOMEMLIMIT=64MiB",
		"CONTROL_PLANE_TUNNEL_ID=" + t.ID, "MCP_SERVER_URL=" + t.URL,
		"MCP_OAUTH_DISCOVERY=disabled", "MCP_EXTRA_HEADERS=Authorization: file:" + dir + "/bearer",
		"HEALTH_UNIX_SOCKET=" + dir + "/health.sock", "MCP_STARTUP_WAIT_TIMEOUT=60s",
		"LOG_LEVEL=warn", "LOG_FORMAT=struct-text", "LOG_HTTP_RAW_UNSAFE=false",
	}
	return cmd
}

func run(ctx context.Context, t tunnel, uid int) string {
	// Docker provides a private tmpfs here. Never name a directory after user input.
	dir, err := os.MkdirTemp("/dev/shm", "client-")
	if err != nil {
		return "temporary storage unavailable"
	}
	defer os.RemoveAll(dir)
	if writeSecret(dir, "runtime", t.Key, uid) != nil || writeSecret(dir, "bearer", "Bearer "+t.Token, uid) != nil ||
		os.Chown(dir, uid, uid) != nil {
		return "cannot prepare private credential files"
	}
	cmd := command(t, uid, dir)
	if err := cmd.Start(); err != nil {
		return "cannot launch client"
	}
	log.Printf("[%s] starting", t.Name)
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	probe := healthClient(dir + "/health.sock")
	defer probe.CloseIdleConnections()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	previous := ""
	lastResponse := time.Now()
	for {
		select {
		case <-ctx.Done():
			terminate(cmd, done)
			return "stopped"
		case <-done:
			return "client exited"
		case <-timer.C:
			status, responding := check(ctx, probe)
			if responding {
				lastResponse = time.Now()
			}
			// Let the upstream client handle service outages and authentication backoff.
			if time.Since(lastResponse) > 2*time.Minute {
				terminate(cmd, done)
				return "local health check stalled"
			}
			if status != previous && ctx.Err() == nil {
				log.Printf("[%s] %s", t.Name, status)
				previous = status
			}
			interval := 5 * time.Second
			if status == "connected" {
				interval = 20 * time.Second
			}
			timer.Reset(interval)
		}
	}
}

func terminate(cmd *exec.Cmd, done <-chan struct{}) {
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

func healthClient(socket string) *http.Client {
	return &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}},
	}
}

// /readyz may succeed before the first authenticated poll, including on HTTP 401.
func check(ctx context.Context, client *http.Client) (string, bool) {
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://localhost/health/control-plane", nil)
	res, err := client.Do(req)
	if err != nil {
		return "waiting for local client", false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "health unavailable", false
	}
	return classify(io.LimitReader(res.Body, 32768))
}

func classify(r io.Reader) (string, bool) {
	var health struct {
		Version int    `json:"schema_version"`
		Status  string `json:"status"`
		Details struct {
			LastSuccess time.Time `json:"last_success"`
			Code        int       `json:"http_status"`
		} `json:"details"`
	}
	if json.NewDecoder(r).Decode(&health) != nil || health.Version != 1 {
		return "unrecognized health response", false
	}
	switch {
	case health.Status == "ok" && !health.Details.LastSuccess.IsZero():
		return "connected", true
	case health.Details.Code == 401 || health.Details.Code == 403:
		return "access denied by OpenAI. Check the runtime key and tunnel permissions", true
	case health.Status == "degraded":
		return "OpenAI connection degraded", true
	default:
		return "waiting for a successful poll", true
	}
}
