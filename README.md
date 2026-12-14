# Private MCP Tunnels for Home Assistant

Connect a private MCP server to ChatGPT or another supported OpenAI client from Home Assistant OS. The app runs [OpenAI’s official runtime](https://github.com/openai/tunnel-client) on the machine you already leave on. It needs outbound HTTPS and access to the selected MCP servers. You can leave your router’s inbound ports closed.

**Community preview · 0.1.1 · ARM64 and AMD64.** Independent project. Tested with synthetic traffic in Docker. The app installed and started with no tunnels configured on Home Assistant OS. End-to-end verification with a live OpenAI workspace is pending.

## Two servers, two connections

For example, set up one connection for Home Assistant device control and a second for a household planner. Give each its own tunnel ID, runtime key and server token. You can disable either entry and restart the app without deleting the other configuration.

```text
OpenAI tunnel A  ← outbound HTTPS ←  runtime A  →  Home Assistant MCP
OpenAI tunnel B  ← outbound HTTPS ←  runtime B  →  Planner MCP
```

A small Go supervisor starts each client under a separate Linux user. The client sends MCP traffic directly to the configured endpoint. The supervisor handles restarts and reads health information over private Unix sockets. It never parses tool arguments or responses.

## Install

1. In Home Assistant, open **Settings → Apps → Install app** and choose **Repositories** in the overflow menu.
2. Add `https://github.com/johnboiles/ha-openai-mcp-tunnel` and install **Private MCP Tunnels**. Home Assistant builds it locally.
3. Follow the [setup guide](openai_mcp_tunnel/DOCS.md) to configure one private server, verify a read-only request and add a second tunnel.

**Before connecting**, restrict the OpenAI workspace and server permissions. Anyone authorized to use a tunnel can potentially act as the configured server account. Read the [security model](SECURITY.md) before enabling actions that change a device or data.

## Scope

- One to eight independent OpenAI tunnels to Streamable HTTP MCP endpoints with static bearer authentication. Empty configuration starts no clients.
- No exposed host ports, Home Assistant administrator proxy, Docker socket, optional host mounts or remote admin UI. The app needs no extra privileged capabilities.
- The runtime version and SHA-256 digests are pinned in the [Dockerfile](openai_mcp_tunnel/Dockerfile). The production image contains the supervisor, the runtime, CA certificates and notices.
- Servers that only speak stdio need their own HTTP adapter. A REST API, dashboard or ingress URL alone cannot serve MCP requests.

[Build and test](CONTRIBUTING.md) · [Release notes](openai_mcp_tunnel/CHANGELOG.md) · [MIT license](LICENSE)
