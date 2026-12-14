"""Run only in the disposable, network-disabled smoke image. No real credentials."""
import json
import os
import signal
from pathlib import Path
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import subprocess
import threading
import time
from urllib.parse import parse_qs, urlsplit

COUNT = 100  # Per tunnel
TUNNELS = [
    dict(name=name, enabled=True, tunnel_id="tunnel_" + letter * 32,
         runtime_api_key="sk-" + letter * 50, mcp_server_url=url,
         mcp_access_token="ha-" + letter * 40)
    for name, letter, url in [
        ("one", "a", "http://homeassistant:8123/api/mcp/assist"),
        ("two", "b", "http://local-planner:8789/mcp"),
    ]
]

# Preserve the supervisor's actual argv, file-backed credentials and settings.
# Override only the two remote destinations in this throwaway image.
WRAPPER = """#!/usr/local/bin/python3
import os, sys
env = os.environ
idx = "ab".index(env["CONTROL_PLANE_TUNNEL_ID"][-1])
assert env["MCP_SERVER_URL"] == %r[idx]
assert os.getuid() == os.getgid() == 32000 + idx and not os.getgroups()
assert "SUPERVISOR_TOKEN" not in env
assert not os.access("/data/options.json", os.R_OK)
assert env["MCP_OAUTH_DISCOVERY"] == "disabled"
for key in ("runtime", "bearer"):
    secret = open(key).read()
    assert secret not in str(env) and secret not in str(sys.argv)
    assert os.stat(key).st_mode & 0o777 == 0o400
for item in os.scandir("/dev/shm"):
    if item.name.startswith("client-") and item.stat().st_uid != os.getuid():
        assert not os.access(item.path, os.R_OK | os.X_OK)
with open("test-pid", "w") as f:
    f.write(str(os.getpid()))
env["CONTROL_PLANE_BASE_URL"] = "http://127.0.0.1:9090"
env["MCP_SERVER_URL"] = env["CONTROL_PLANE_BASE_URL"] + "/" + str(idx) + "/mcp"
os.execv("/realclient", ["/realclient", *sys.argv[1:]])
""" % [t["mcp_server_url"] for t in TUNNELS]

lock = threading.Lock()
sent = [0, 0]
received = set()
errors = []
deny_first = threading.Event()
polls = [0, 0]
started = finished = None


def command(i, n):
    marker = f"{i}-{n}"
    return dict(request_id=marker, shard_token="fixture", command_type="jsonrpc",
                jsonrpc=dict(jsonrpc="2.0", id=n, method="tools/call",
                             params=dict(name="sample", arguments=dict(marker=marker))))


class Mock(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    disable_nagle_algorithm = True

    def log_message(self, *args):
        pass

    def do_GET(self):
        try:
            status, body = self.handle_call()
        except Exception as error:
            errors.append(type(error).__name__)
            status, body = 400, None
        payload = json.dumps(body).encode() if body is not None else b""
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        if payload:
            self.wfile.write(payload)

    do_POST = do_GET

    def handle_call(self):
        url = urlsplit(self.path)
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        for i, tunnel in enumerate(TUNNELS):
            root = "/v1/tunnels/" + tunnel["tunnel_id"]
            if url.path == f"/{i}/mcp":
                assert self.headers.get_all("Authorization") == ["Bearer " + tunnel["mcp_access_token"]]
                return self.mcp(i, body)
            if url.path == root or url.path.startswith(root + "/"):
                assert self.headers.get_all("Authorization") == ["Bearer " + tunnel["runtime_api_key"]]
                if url.path == root:
                    return 200, dict(id=tunnel["tunnel_id"], name=tunnel["name"])
                if url.path == root + "/poll":
                    polls[i] += 1
                    if i == 0 and deny_first.is_set():
                        return 401, {"error": {"message": "fixture-private-detail"}}
                    limit = int(parse_qs(url.query)["limit"][0])
                    return self.poll(i, min(5, limit))
                if url.path == root + "/response":
                    return self.deliver(i, body)
        raise ValueError("Unexpected destination")

    def mcp(self, i, body):
        if self.command == "GET":
            return 405, None
        method = body["method"]
        if method == "server/discover":
            return 400, None  # Exercise legacy initialization
        if method == "initialize":
            result = dict(protocolVersion=body["params"]["protocolVersion"],
                          capabilities=dict(tools={}), serverInfo=dict(name="mock", version="1"))
        elif method == "notifications/initialized":
            return 202, None
        elif method == "tools/list":
            result = dict(tools=[dict(name="sample", inputSchema=dict(type="object"))])
        else:
            assert method == "tools/call" and body["params"]["name"] == "sample"
            marker = body["params"]["arguments"]["marker"]
            assert marker.startswith(f"{i}-")
            result = dict(content=[dict(type="text", text="reply-" + marker)])
        return 200, dict(jsonrpc="2.0", id=body["id"], result=result)

    def poll(self, i, limit):
        global started
        with lock:
            if sent[i] < COUNT:
                started = started or time.monotonic()
                first = sent[i]
                sent[i] = min(first + limit, COUNT)
                return 200, dict(commands=[command(i, n) for n in range(first, sent[i])])
        time.sleep(0.25)
        return 204, None

    def deliver(self, i, body):
        global finished
        rpc = body["resp_json"]
        marker = f'{i}-{rpc["id"]}'
        assert body["request_id"] == marker and body["resp_code"] == 200
        assert rpc["result"]["content"][0]["text"] == "reply-" + marker
        with lock:
            assert 0 <= rpc["id"] < sent[i] and marker not in received
            received.add(marker)
            if len(received) == COUNT * 2:
                finished = time.monotonic()
        return 200, None


def workers():
    return {p.stat().st_uid: int(p.read_text()) for p in Path("/dev/shm").glob("client-*/test-pid")}


def recovery(logs):
    # Simulate a client crash and an upstream auth failure during restart.
    original = workers()
    assert set(original) == {32000, 32001}
    before = polls[1]
    deny_first.set()
    os.kill(original[32000], signal.SIGKILL)
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        if any("[one] access denied" in line for line in logs):
            break
        time.sleep(0.05)
    else:
        raise AssertionError("Missing access denied diagnostic")
    assert workers()[32000] != original[32000]
    assert workers()[32001] == original[32001] and polls[1] > before
    assert sum("[one] connected" in line for line in logs) == 1


def run_supervisor():
    logs = []
    with subprocess.Popen(["/supervisor"], env={"SUPERVISOR_TOKEN": "fake-supervisor-secret"},
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          text=True) as process:
        reader = threading.Thread(target=lambda: logs.extend(process.stdout), daemon=True)
        reader.start()
        try:
            deadline = time.monotonic() + 30
            while process.poll() is None and not errors and time.monotonic() < deadline:
                if finished and sum("connected" in line for line in logs) >= len(TUNNELS):
                    recovery(logs)
                    break
                time.sleep(0.05)
        finally:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                raise
            reader.join(timeout=2)
    output = "".join(logs)
    assert "fixture-private-detail" not in output and "fake-supervisor-secret" not in output
    assert not list(Path("/dev/shm").glob("client-*")), "Stale runtime folders"
    for tunnel in TUNNELS:
        for field in ("mcp_access_token", "runtime_api_key", "mcp_server_url", "tunnel_id"):
            assert tunnel[field] not in output, "Credential found in supervisor log"
    assert not errors, f"Local test server errors: {errors[:3]}"
    assert process.returncode == 0, f"Supervisor exit {process.returncode}"
    assert finished, f"Received {len(received)} of {2 * COUNT} replies"
    assert all(any(t["name"] in line and "connected" in line for line in logs)
               for t in TUNNELS), "Missing connection status"
    assert any("[one] access denied" in line for line in logs)
    elapsed = finished - started
    print(f"{len(received)} verified loopback calls in {elapsed:.3f}s "
          f"({len(received) / elapsed:.1f} calls/s), restart, auth refusal, clean shutdown")


def main():
    # Docker Desktop can include dormant tunnel interfaces even with --network none.
    up = {p.parent.name for p in Path("/sys/class/net").glob("*/flags")
          if int(p.read_text(), 16) & 1}
    if not __debug__ or up != {"lo"} or not Path("/.dockerenv").is_file():
        raise SystemExit("Requires disposable Docker smoke image, --network none and assertions")
    data = Path("/data")
    data.mkdir(exist_ok=True)
    if any(data.iterdir()) or Path("/realclient").exists():
        raise SystemExit("Requires empty test image")
    options = data / "options.json"
    client = Path("/tunnel-client-runtime")
    with ThreadingHTTPServer(("127.0.0.1", 9090), Mock) as server:
        server.request_queue_size = 128
        server.socket.listen(128)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        client.rename("/realclient")
        try:
            client.write_text(WRAPPER)
            client.chmod(0o755)
            with options.open("x") as f:
                options.chmod(0o600)
                json.dump({"tunnels": TUNNELS}, f)
            run_supervisor()
        finally:
            server.shutdown()
            Path("/realclient").replace(client)
            options.unlink(missing_ok=True)


if __name__ == "__main__":
    main()
