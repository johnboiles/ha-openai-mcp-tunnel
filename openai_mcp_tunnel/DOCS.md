# Connect a private MCP server

Start with one server. You can add the other entries after the first read succeeds. Each entry needs an independent OpenAI tunnel, an OpenAI runtime key, a private MCP URL and a server token.

## 1. Choose what to expose

For [Home Assistant’s MCP server](https://www.home-assistant.io/integrations/mcp_server/), enable the integration and review **Settings → System → AI**. Create a dedicated non-administrator user. Sign in as that user and create a long-lived access token under **Profile → Security**.

- For a read-only pilot, select **Device control** alone on the main URL, permit the non-admin user and turn on **Read-only**. Review any existing integrations using that URL before changing its settings. Use `http://homeassistant:8123/api/mcp` with a standard internal HTTP installation.
- For selected device actions, `http://homeassistant:8123/api/mcp/assist` exposes devices made available to Assist. **The individual Assist URL ignores the main URL’s read-only setting.** Check which entities and scripts are exposed before using it.
- If Home Assistant requires TLS, use a reachable HTTPS hostname with a trusted certificate and the appropriate MCP path. Certificate verification stays enabled.

Avoid using an administrator token. A Home Assistant long-lived token inherits that user's permissions, even when the selected MCP route exposes fewer tools.

## 2. Create a tunnel

In [OpenAI Platform tunnel settings](https://platform.openai.com/settings/organization/tunnels), create a tunnel associated with the intended ChatGPT workspace or API organization. Use a dedicated, restricted runtime key with **Tunnels Read + Use**. Tunnel management permissions belong to whoever sets up the tunnel. Review [OpenAI’s access requirements](https://developers.openai.com/api/docs/guides/secure-mcp-tunnels) if the tunnel doesn't appear in the intended workspace.

## 3. Configure the app

Open the app’s **Configuration** tab and add a tunnel. The following values are placeholders. Replace every credential and ID locally. Keep the key, token and saved options out of screenshots, chat, issues and Git.

```yaml
tunnels:
  - name: home
    enabled: true
    tunnel_id: "REPLACE_WITH_TUNNEL_ID"
    runtime_api_key: "REPLACE_WITH_OPENAI_RUNTIME_KEY"
    mcp_server_url: "http://homeassistant:8123/api/mcp"
    mcp_access_token: "REPLACE_WITH_SERVER_TOKEN"
```

- Choose a short public log label of 1–32 lowercase letters, digits or hyphens. Start with a letter or digit.
- Copy the complete ID from OpenAI, including any namespace. It starts with `tunnel_` and ends with 32 lowercase ASCII letters or digits. Some IDs include a four-character namespace followed by an underscore between the prefix and the final 32 characters.
- Use a runtime key starting with `sk-`. Enter the server’s bare token without a `Bearer ` prefix. The app reserves `sk-` for OpenAI keys.
- Use an HTTPS hostname with a simple path. No embedded credentials, encoded characters, query, fragment or trailing slash. For plain HTTP, only the two standard Home Assistant URLs above and internal app hosts such as `http://local-planner:8789/mcp` or `http://12ab34cd-planner:8789/mcp` are accepted. The latter are examples for a separate server that already supports MCP. HTTP is unencrypted inside the app network.
- Save and start the app. Enable **Start on boot**. Changes require a restart, which briefly interrupts all entries.

## 4. Verify the connection

1. Look for `[home] connected` in the app log. This confirms a successful OpenAI poll. The MCP endpoint still needs an end-to-end test.
2. In [ChatGPT Plugins](https://chatgpt.com/plugins), add a custom MCP server. Choose **Tunnel** and select this tunnel. For this shared-account configuration use **No authentication** on the connector side. The local runtime supplies the bearer header. Restrict who can use this plugin before enabling it.
3. Review the tool list. Ask for a harmless reading from one exposed sensor. Compare the answer with Home Assistant and confirm that tools you intended to exclude are absent.
4. To add a planner, append another entry under `tunnels`. Use a new ID, runtime key and token, select the planner’s MCP endpoint and create a separate plugin. Test both before enabling writes.

## Troubleshooting

| Log message | What to check |
| --- | --- |
| No enabled tunnels | Add an entry or enable one, save and restart. |
| Entry validation error | Check the numbered entry. The entire configuration is validated before launching any clients. |
| Waiting for a successful poll | The first long poll can take time. Check DNS, outbound HTTPS and server availability. |
| Access denied by OpenAI | Verify the runtime key’s permissions, organization and tunnel ID. |
| Connected, but tools fail | Check the MCP path, server token, local connectivity and account permissions. A working tunnel cannot supply missing MCP support. |
| Client exited or health check stalled | Check the server and app version. Repeated crashes back off independently. Other workers keep running. |

To retire a connection, revoke its runtime key and server credential, disable or remove its entry and restart the app. Remove the plugin and tunnel in the relevant OpenAI workspace and Platform settings. Disabled entries still retain their saved settings.
