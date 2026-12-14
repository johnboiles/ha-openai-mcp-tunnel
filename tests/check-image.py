"""Boot the exact production image in Docker with synthetic data and no network."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


platform, image = sys.argv[1:3]
with tempfile.TemporaryDirectory() as temp:
    options = Path(temp, "options.json")
    options.write_text(json.dumps({"tunnels": [{
        "name": "isolated",
        "enabled": True,
        "tunnel_id": "tunnel_" + "1" * 32,
        "runtime_api_key": "sk-" + "example" * 6,
        "mcp_server_url": "http://homeassistant:8123/api/mcp/assist",
        "mcp_access_token": "synthetic" * 5,
    }]}))
    options.chmod(0o600)
    cid = docker("run", "--platform", platform, "--detach", "--network", "none",
                 "--init", "--read-only", "--security-opt", "no-new-privileges",
                 "--cap-drop", "NET_RAW", "-v", f"{options}:/data/options.json:ro", image)
    try:
        time.sleep(3)
        logs = subprocess.check_output(["docker", "logs", cid], stderr=subprocess.STDOUT, text=True)
        if "[isolated] starting" not in logs or "Retrying" in logs or "connected" in logs:
            raise SystemExit("Unexpected offline startup state: " + logs[:240])
        processes = docker("top", cid, "-eo", "pid,uid,comm")
        if not any(line.split()[1] == "32000" and "tunnel-client" in line for line in processes.splitlines()):
            raise SystemExit("Missing non-root official client: " + processes)
        docker("stop", "-t", "10", cid)
        if docker("inspect", "-f", "{{.State.ExitCode}}", cid) != "0":
            raise SystemExit("Unclean shutdown")
        print(f"{platform} production image started offline with a non-root client and stopped cleanly")
    finally:
        docker("rm", "-f", cid)
