# Development and verification

The app is built locally from `openai_mcp_tunnel/`. The Go supervisor uses the standard library. The pinned OpenAI runtime handles polling, MCP transport, retries and responses. Keep HTTP forwarding out of the supervisor.

## Repeat the tests

Use a recent Docker installation with BuildKit and Python 3.11 or later on the host. The first build downloads pinned public images and archives. No Home Assistant instance, workspace, tokens or running MCP server are needed. Run from the repository root.

```sh
sh tests/test.sh
```

The script builds for the Docker server's native architecture. To check each target on a machine that can run both architectures, use

```sh
sh tests/test.sh arm64
sh tests/test.sh amd64
```

The production image boots read-only with a temporary synthetic options file, no network and no new privileges. The smoke image copies the same binaries into a disposable Python test container. It redirects both remote addresses to loopback fixtures and runs with Docker networking disabled. It checks two distinct worker identities, authentication on both hops, response routing for 200 calls, independent recovery after a process crash, an HTTP 401, credential redaction, shutdown and temporary file cleanup.

Throughput covers the interval from the first batch to the last response. It includes the local Python fixtures. These figures vary with hardware and emulation and do not predict OpenAI latency or Raspberry Pi throughput.

For a separate race detector and static check, use a Linux Go toolchain with cgo enabled in the app directory, or run this from the repository root.

```sh
docker run --rm --network none -v "$PWD/openai_mcp_tunnel:/src:ro" -w /src \
  golang:1.26-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff \
  sh -ec 'go test -race -count=1 ./... && go vet ./...'
```

## Changes and releases

1. Review [upstream releases](https://github.com/openai/tunnel-client/releases) and the [Home Assistant app configuration](https://contributors.home-assistant.io/apps/reference/configuration/). Check the platform-specific runtime ZIPs and verify their exact digests before changing the Dockerfile. Retain license files and notices.
2. Update the app version and changelog, run `gofmt`, both architecture tests, the race detector, `go vet` and the [Home Assistant app linter](https://github.com/frenck/action-app-linter). Review changes for credentials and unexpected permissions.
3. For live acceptance, use an isolated installation and a dedicated test workspace. Verify a read-only tool result, a second independent connection, recovery across a restart, and revocation. Record that result separately from the offline checks. Keep live configuration outside this repository.
