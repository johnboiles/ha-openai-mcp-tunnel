# Security model

This community app makes selected MCP tools available through [OpenAI Secure MCP Tunnel](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels). Before enabling a tunnel, review the server, the tools it offers, the account it uses and everyone who can invoke it. Treat tool results as potentially sensitive and untrusted. Tool requests and replies cross the OpenAI service.

## Trust boundaries

- A tunnel is a network path. The app uses **one shared service identity per target**. Give each tunnel a different restricted OpenAI runtime key and a different MCP server account or token. Restrict access to the associated organizations, workspaces and plugins. Anyone who can use the tunnel may be able to invoke tools with that account’s authority. The app cannot enforce per-user approvals or prevent a server from offering new tools later.
- The MCP server enforces permissions. For Home Assistant, start with a non-admin user, a read-only main URL and a short list of devices. Consider the effect of scripts, scenes and indirect actions. Keep door controls, cameras and administrative tools out of broad access. Review grants again after updating a server.
- Configure trusted endpoints only. The app accepts HTTPS hostnames with normal certificate verification. Plain HTTP is restricted to the documented internal hostname and path formats. Hostname checks do not authenticate a server. Other apps and infrastructure with network access must be trusted for HTTP. Use HTTPS if you need transport protection on the internal hop.
- Static bearer mode disables OAuth discovery. [OpenAI's runtime](https://github.com/openai/tunnel-client/blob/v0.0.23/docs/architecture.md) can give connector-supplied authorization headers precedence. Use the documented connector settings. Do not assume this app enforces a fixed identity against every caller or provides an OAuth policy engine.
- Separate IDs let you revoke, route and diagnose the tunnels independently. They share one container, operating system and privileged supervisor. Workspaces and Platform roles can cover multiple tunnels. Use separate hosts or containers if you need stronger isolation.

## How the app limits exposure

The app requests no Home Assistant or Supervisor API access, privileged mode, host networking, Docker socket, host ports or optional shared volumes. The small supervisor runs as root to read the private options and launch each worker under a different numeric UID and GID with supplementary groups cleared. The client environment is built from an allowlist. No inherited Supervisor token, custom command, proxy, tracing or debug options are passed through. Health checks use per-worker Unix sockets.

Supervisor stores configuration and its backups can contain credentials. Password fields mask values in the UI. Protect the host, its administrators and its backups accordingly. The launcher requires owner-only options. It stages credentials in fresh per-process directories under the container’s memory-backed `/dev/shm`, with mode 0700 directories and 0400 files, and removes those directories on exit. The client receives paths to the files. Secrets still exist in process memory and are accessible to trusted administrators.

Only validated labels and fixed status messages are logged. Labels are public. The app suppresses raw client output because remote errors may include identifiers or sensitive data. Never post real options, tokens, endpoints, IDs, screenshots of settings or unredacted logs in a public issue.

## Supply chain and incident response

The Dockerfile pins build image digests and checks each platform's runtime ZIP against a SHA-256 digest. Verify changes to the repository before installing updates. No runtime downloads or automatic client upgrades take place. Rebuild from a reviewed app release for security updates.

If a credential may have leaked, stop the app, revoke both affected credentials at their issuers and remove the affected plugin or tunnel. Review server and account activity before reconnecting with new keys.

For sensitive findings, use GitHub's **Report a vulnerability** option under **Security** when available. Otherwise open a minimal issue asking the maintainer for a private reporting channel. Leave sensitive details out of the public issue.
