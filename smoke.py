"""Client for smoke.sh. Its stdout is a private pipe, never a diagnostic log."""
import hashlib
import json
import secrets
import sys
import time
import urllib.error
import urllib.request

space, = sys.argv[1:]
replicas = [f"http://{space}-{suffix}:8080" for suffix in ("a", "b")]
writer, reader = secrets.token_hex(32), secrets.token_hex(32)
note = dict(space=space, page="page", block="a")


def call(url, path, body=None, token=None, status=200):
    headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(url + path, data, headers)
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            assert response.status == status
            raw = response.read()
            return raw if path == "/metrics" else json.loads(raw or "null")
    except urllib.error.HTTPError as error:
        assert error.code == status


def http(url, action, token, status=200, **extra):
    return call(url, "/v1/knowledge", dict(note, action=action, **extra), token, status)


def mcp(url, action, token, *, denied=False, status=200, **extra):
    params = dict(name="knowledge_" + action, arguments={**note, **extra})
    req = dict(jsonrpc="2.0", id=1, method="tools/call", params=params)
    response = call(url, "/mcp", req, token, status)
    if status == 200:
        result = response["result"]
        assert result.get("isError", False) == denied
        text = result["content"][0]["text"]
        if denied:
            assert "access denied" in text
        return text


def guide(url, token):
    params = dict(protocolVersion="2025-06-18", capabilities={}, clientInfo=dict(name="smoke", version="1"))
    req = dict(jsonrpc="2.0", id=1, method="initialize", params=params)
    return call(url, "/mcp", req, token)["result"]["instructions"]


def snapshot(url):
    return http(url, "read", reader)["current"], http(url, "history", reader)["events"]


# Wait only for startup. No retries after an administrative change.
for url in replicas:
    for _ in range(100):
        try:
            call(url, "/readyz", status=204)
            break
        except urllib.error.URLError:
            time.sleep(.1)
    else:
        raise RuntimeError("replica did not start")
    http(url, "read", writer, 401)

for token in (writer, reader):
    print(hashlib.sha256(token.encode()).hexdigest(), flush=True)

assert input() == "write"
for url in replicas:
    # The second replica must replay the first request.
    mcp(url, "append", writer, op="one", text="mémoire")
    assert f"`{space}` (lecture et écriture)" in guide(url, writer)
    assert f"`{space}` (lecture)" in guide(url, reader)
    assert "\npage (1 note)\n- a (" in mcp(url, "index", reader, block="")
    assert f'\nmnemosyne_space_bytes{{space="{space}"}} '.encode() in call(url, "/metrics")
original = snapshot(replicas[0])
current, events = original
assert current["text"] == "mémoire" and current["author"] == space + "-writer"
assert len(events) == 1 and events[0]["id"] == current["id"]

for phase in ("read", "revoked", "restored", "disabled"):
    print("ok", flush=True)
    assert input() == phase
    for url in replicas:
        if phase in ("read", "restored"):
            assert f"`{space}` (lecture)" in guide(url, writer)
            assert http(url, "read", writer)["current"] == current
            mcp(url, "read", writer)
            http(url, "append", writer, 403, op="two", text="refused")
            mcp(url, "append", writer, denied=True, op="three", text="refused")
        elif phase == "revoked":
            assert space not in guide(url, writer)
            http(url, "read", writer, 403)
            mcp(url, "read", writer, denied=True)
        else:
            http(url, "read", writer, 401)
            mcp(url, "read", writer, status=401)
        assert snapshot(url) == original
