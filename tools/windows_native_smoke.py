"""Windows-only native executable smoke on a disposable CI runner.
No host changes, forced failures, log creation, external destinations or raw telemetry output.
"""
import json
import os
import platform
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

if sys.platform != "win32":
    raise SystemExit("Windows runtime required")
if os.environ.get("NEXVANTA_NATIVE_WINDOWS_CI") != "1":
    raise SystemExit("Explicit disposable Windows CI opt-in required")

binary = str(Path(sys.argv[1]).resolve())
print(f"NATIVE_ENV os={platform.system()} release={platform.release()} build={platform.version()} arch={platform.machine()} logical_cpus={os.cpu_count()}", flush=True)

with tempfile.TemporaryDirectory(prefix="nexvanta-native-") as directory:
    root = Path(directory)
    lab, agent = root / "lab", root / "agent"

    def cli(command, *args, timeout=60):
        start = time.monotonic()
        try:
            result = subprocess.run(
                [binary, command, *map(str, args)],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                timeout=timeout, check=False,
            )
        except subprocess.TimeoutExpired:
            raise RuntimeError(f"{command}: exceeded runtime bound") from None
        elapsed = time.monotonic() - start
        print(f"NATIVE_COMMAND command={command} exit={result.returncode} wall_seconds={elapsed:.3f}", flush=True)
        if result.returncode:
            raise RuntimeError(f"{command}: failed (raw collector output suppressed)")

    cli("init", lab)
    context = ssl.create_default_context(cafile=str(lab / "server-ca.pem"))
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=context)
    )
    import base64
    header = "Basic " + base64.b64encode(
        ("lab-admin:" + (lab / "admin-password").read_text()).encode()
    ).decode()

    def start_server():
        p = subprocess.Popen([binary, "serve", str(lab)],
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            until = time.monotonic() + 20
            while time.monotonic() < until:
                if p.poll() is not None:
                    raise RuntimeError("local server exited")
                try:
                    request = urllib.request.Request(
                        "https://127.0.0.1:8443/lab/assets",
                        headers={"Authorization": header},
                    )
                    with opener.open(request, timeout=2) as r:
                        if r.status == 200:
                            return p
                except OSError:
                    time.sleep(.2)
            raise RuntimeError("local server readiness timeout")
        except BaseException:
            stop_server(p)
            raise

    def stop_server(p):
        if p.poll() is None:
            p.terminate()
            try:
                p.wait(timeout=10)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait(timeout=10)

    def read_device():
        state = json.loads((lab / "state.json").read_text(encoding="utf-8"))
        identity = (agent / "device-id").read_text()
        if set(state["devices"]) != {identity}:
            raise RuntimeError("unexpected enrollment state")
        return state["devices"][identity]

    p = start_server()
    try:
        cli("enroll", lab, agent)
        cli("heartbeat", agent)
        for command in ("collect-reliability", "collect-application", "collect-inventory",
                        "collect-drivers", "collect-software", "collect-performance",
                        "collect-performance"):
            cli(command, agent)
    finally:
        stop_server(p)

    d = read_device()
    if not d.get("last_seen"):
        raise RuntimeError("heartbeat not persisted")
    expected = {
        "reliability": "windows_system_snapshot",
        "application": "windows_application_snapshot",
        "inventory": "windows_inventory_snapshot",
        "drivers": "windows_pnp_driver_snapshot",
        "software": "windows_machine_software_snapshot",
        "performance": "windows_performance_snapshot",
    }
    for name, source in expected.items():
        row = d.get(name)
        if not row or not row.get("received_at") or row["snapshot"]["source"] != source:
            raise RuntimeError(f"{name}: missing native persisted snapshot")
        snap = row["snapshot"]
        if not snap.get("collected_at"):
            raise RuntimeError(f"{name}: missing collection time")
        if name in ("reliability", "application"):
            if len(snap["events"]) > 100 or not isinstance(snap["truncated"], bool):
                raise RuntimeError(f"{name}: invalid event coverage")
            print(f"NATIVE_STREAM stream={name} records={len(snap['events'])} truncated={snap['truncated']}", flush=True)
        elif name in ("drivers", "software"):
            limit = 200 if name == "drivers" else 100
            if len(snap[name]) > limit or not isinstance(snap["complete"], bool):
                raise RuntimeError(f"{name}: invalid inventory coverage")
            print(f"NATIVE_STREAM stream={name} tuples={len(snap[name])} complete={snap['complete']}", flush=True)
        elif name == "inventory":
            if min(snap["process_visible_logical_cpus"], snap["os_visible_ram_bytes"], snap["os_volume_caller_total_bytes"]) <= 0:
                raise RuntimeError("invalid hardware counters")
            print("NATIVE_STREAM stream=inventory positive_counters=true", flush=True)
        else:
            samples = snap["samples"]
            if len(samples) != 2 or not samples[0]["at"] < samples[1]["at"]:
                raise RuntimeError("performance history not retained")
            for sample in samples:
                if not all(0 <= sample[k] <= 10000 for k in ("cpu_bp", "ram_bp", "os_volume_used_bp")):
                    raise RuntimeError("performance counter out of range")
            print("NATIVE_STREAM stream=performance samples=2 counters_in_range=true", flush=True)

    # Restart local server and verify native state can still be read and updated.
    p = start_server()
    try:
        cli("heartbeat", agent)
    finally:
        stop_server(p)
    restored = read_device()
    if any(restored.get(name) != d.get(name) for name in expected):
        raise RuntimeError("native snapshot changed during heartbeat-only restart")
    if not restored.get("last_seen"):
        raise RuntimeError("post-restart heartbeat missing")
    if (agent / "collection.lock").exists():
        raise RuntimeError("collection lock retained after clean command")
    print("NATIVE_RESULT enrollment=true heartbeat=true streams=6 persisted_restart=true", flush=True)
