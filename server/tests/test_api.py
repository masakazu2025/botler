import base64
import json

import pytest

from tests.conftest import AGENT_URL, TID, TOKEN, wait_until

STEPS = [
    {"tool": "focus_window", "arguments": {"title": "app"}},
    {"tool": "click", "arguments": {"x": 1, "y": 2}},
    {"tool": "wait", "arguments": {"ms": 300}},
    {"tool": "press_key", "arguments": {"key": "VK_A"}},
]


def done(client, run_id):
    return client.get(f"/api/runs/{run_id}").get_json()["state"] != "running"


def test_run_sends_in_order(client, agent):
    r = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS})
    assert r.status_code == 202
    run_id = r.get_json()["run_id"]
    assert wait_until(lambda: done(client, run_id))
    body = client.get(f"/api/runs/{run_id}").get_json()
    assert body["state"] == "succeeded"
    assert [s["state"] for s in body["steps"]] == ["succeeded"] * 4
    assert [s["index"] for s in body["steps"]] == [1, 2, 3, 4]
    assert body["steps"][0]["text"] == "{}"
    assert body["steps"][2]["error"] is None
    # wait は Agent に送らない。id は <run_id>-<NN>
    assert agent.sent == [
        (f"{run_id}-01", "focus_window", {"title": "app"}),
        (f"{run_id}-02", "click", {"x": 1, "y": 2}),
        (f"{run_id}-04", "press_key", {"key": "VK_A"}),
    ]


def test_wait_sleeps_on_server(make_service, agent, terminals):
    slept = []
    svc = make_service(sleep=slept.append)
    from botler_server.api import create_app

    c = create_app(svc, terminals).test_client()
    rid = c.post("/api/runs", json={"terminal_id": TID, "steps": [STEPS[2]]}).get_json()["run_id"]
    assert wait_until(lambda: done(c, rid))
    assert slept == [0.3]


def test_failure_stops_and_skips(client, agent):
    agent.error_result_tools.add("click")
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS}).get_json()["run_id"]
    assert wait_until(lambda: done(client, rid))
    body = client.get(f"/api/runs/{rid}").get_json()
    assert body["state"] == "failed"
    assert [s["state"] for s in body["steps"]] == ["succeeded", "failed", "skipped", "skipped"]
    assert body["steps"][1]["error"]
    assert len(agent.sent) == 2


def test_send_failure(client, agent):
    agent.fail_on["focus_window"] = "Agent につながらない"
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS}).get_json()["run_id"]
    assert wait_until(lambda: done(client, rid))
    body = client.get(f"/api/runs/{rid}").get_json()
    assert body["state"] == "failed"
    assert body["steps"][0]["error"] == "Agent につながらない"
    assert [s["state"] for s in body["steps"][1:]] == ["skipped"] * 3


def test_timeout(make_service, agent, terminals):
    from botler_server.api import create_app

    agent.silent_tools.add("click")
    c = create_app(make_service(step_timeout_s=0.2), terminals).test_client()
    rid = c.post("/api/runs", json={"terminal_id": TID, "steps": STEPS}).get_json()["run_id"]
    assert wait_until(lambda: done(c, rid))
    body = c.get(f"/api/runs/{rid}").get_json()
    assert body["state"] == "failed"
    assert body["steps"][1]["state"] == "failed"
    assert "秒以内" in body["steps"][1]["error"]
    assert body["steps"][2]["state"] == "skipped"


@pytest.mark.parametrize(
    "body",
    [
        None,
        [],
        {},
        {"steps": []},
        {"steps": "x"},
        {"steps": [1]},
        {"steps": [{"tool": "nope", "arguments": {}}]},
        {"steps": [{"tool": "click"}]},
        {"steps": [{"tool": "click", "arguments": {"x": 1}}]},
        {"steps": [{"tool": "click", "arguments": {"x": "1", "y": 2}}]},
        {"steps": [{"tool": "click", "arguments": {"x": True, "y": 2}}]},
        {"steps": [{"tool": "press_key", "arguments": {}}]},
        {"steps": [{"tool": "focus_window", "arguments": {"title": 1}}]},
        {"steps": [{"tool": "wait", "arguments": {"ms": 60001}}]},
        {"steps": [{"tool": "wait", "arguments": {"ms": -1}}]},
        {"steps": [{"tool": "wait", "arguments": {"ms": 1}}] * 101},
    ],
)
def test_bad_request(client, agent, body):
    if isinstance(body, dict):
        body = {"terminal_id": TID, **body}
    r = (
        client.post("/api/runs", json=body)
        if body is not None
        else client.post("/api/runs", data="not json", content_type="application/json")
    )
    assert r.status_code == 400
    err = r.get_json()["error"]
    assert err["code"] == "invalid_request" and err["message"]
    assert agent.sent == []


def test_unknown_run(client):
    r = client.get("/api/runs/nope")
    assert r.status_code == 404
    assert r.get_json()["error"]["code"] == "not_found"


def envelope(rtype="result", **body):
    d = {"type": rtype, "sent_at": "2026-12-17T12:00:00.000+09:00", "agent": {"version": "0.1.0"}}
    if body:
        d["body"] = body
    return d


def ok_body(rid, tool="click", data=None):
    return envelope(id=rid, tool=tool, ok=True, data=data if data is not None else {})


def auth(token=TOKEN):
    return {"Authorization": f"Bearer {token}"}


def test_results_auth(client):
    for headers in ({}, {"Authorization": "Bearer wrong"}, {"Authorization": TOKEN}):
        r = client.post("/results", headers=headers, json=ok_body("x"))
        assert r.status_code == 401


def test_run_requires_terminal_id(client, agent):
    for body in (
        {"steps": STEPS},
        {"terminal_id": "", "steps": STEPS},
        {"terminal_id": 1, "steps": STEPS},
    ):
        r = client.post("/api/runs", json=body)
        assert r.status_code == 400
    assert agent.sent == []


def test_run_with_unknown_terminal(client, agent):
    r = client.post("/api/runs", json={"terminal_id": "t-nope", "steps": STEPS})
    assert r.status_code == 404
    assert r.get_json()["error"]["code"] == "not_found"
    assert agent.sent == []


def test_run_sends_to_the_terminal_given(client, agent):
    other = "ffffffffffff-other-token"
    t2 = client.post(
        "/api/terminals",
        json={"name": "term-b", "agent_url": "http://agent-b:9000/", "token": other},
    ).get_json()["terminal_id"]
    ra = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS[:2]}).get_json()
    assert wait_until(lambda: done(client, ra["run_id"]))
    rb = client.post("/api/runs", json={"terminal_id": t2, "steps": STEPS[:2]}).get_json()
    assert wait_until(lambda: done(client, rb["run_id"]))
    assert agent.sent_to[:2] == [(AGENT_URL, TOKEN)] * 2
    assert agent.sent_to[2:] == [("http://agent-b:9000", other)] * 2
    body = client.get(f"/api/runs/{rb['run_id']}").get_json()
    assert body["terminal_id"] == t2 and body["state"] == "succeeded"


def test_results_need_the_token_of_the_runs_terminal(client, agent, terminals):
    from botler_server.models import CreateTerminalRequest

    other = "ffffffffffff-other-token"
    terminals.create(CreateTerminalRequest("term-b", "http://agent-b:9000", other))
    agent.silent_tools.add("click")  # 結果は自分で送る
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS[1:2]}).get_json()[
        "run_id"
    ]
    assert wait_until(lambda: len(agent.sent) == 1)
    form = ok_body(f"{rid}-01")
    # 別の端末の token では受けない（run は進まない）
    r = client.post("/results", headers=auth(other), json=form)
    assert r.status_code == 401
    assert client.get(f"/api/runs/{rid}").get_json()["state"] == "running"
    # run の端末の token なら受ける
    r = client.post("/results", headers=auth(), json=form)
    assert r.status_code == 200 and r.get_json()["state"] == "accepted"
    assert wait_until(lambda: done(client, rid))


def test_results_unknown_id_is_2xx(client):
    r = client.post("/results", headers=auth(), json=ok_body("zzz"))
    assert r.status_code == 200
    assert r.get_json() == {"id": "zzz", "state": "unknown"}


@pytest.mark.parametrize(
    "body",
    [
        None,
        [],
        {},
        {"type": "other", "sent_at": "t", "agent": {"version": "1"}},
        {"type": "started", "agent": {"version": "1"}},
        {"type": "started", "sent_at": 1, "agent": {"version": "1"}},
        {"type": "started", "sent_at": "t"},
        {"type": "started", "sent_at": "t", "agent": {"version": 1}},
        {"type": "result", "sent_at": "t", "agent": {"version": "1"}},
        {"type": "result", "sent_at": "t", "agent": {"version": "1"}, "body": []},
        {"type": "result", "sent_at": "t", "agent": {"version": "1"}, "body": {"tool": "c"}},
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": 1, "tool": "c"},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "c", "ok": "yes"},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "c", "ok": True},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "c", "ok": True, "data": []},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "c", "ok": False},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "c", "ok": False, "error": {"code": "internal"}},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "c", "ok": False, "error": {"code": 1, "message": "m"}},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "screenshot", "ok": True, "data": {}},
        },
        {
            "type": "result",
            "sent_at": "t",
            "agent": {"version": "1"},
            "body": {"id": "a", "tool": "screenshot", "ok": True, "data": {"png": "!!!"}},
        },
    ],
)
def test_results_bad_envelope(client, body):
    r = client.post("/results", headers=auth(), json=body)
    assert r.status_code == 400
    assert r.get_json()["error"]["code"] == "invalid_request"


def test_results_not_json(client):
    r = client.post("/results", headers=auth(), data={"x": "1"})
    assert r.status_code == 400


STARTED = envelope("started")


def test_agent_started_is_logged(client, caplog):
    with caplog.at_level("INFO", logger="botler_server"):
        r = client.post("/results", headers=auth(), json=STARTED)
    assert r.status_code == 200
    assert r.get_json() == {"state": "accepted"}
    assert any("の Agent が起動した" in m and TID in m for m in caplog.messages)


def test_agent_started_does_not_touch_waiting_step(client, agent):
    agent.silent_tools.add("click")
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS[1:2]}).get_json()[
        "run_id"
    ]
    assert wait_until(lambda: len(agent.sent) == 1)
    r = client.post("/results", headers=auth(), json=STARTED)
    assert r.status_code == 200
    assert client.get(f"/api/runs/{rid}").get_json()["state"] == "running"
    client.post("/results", headers=auth(), json=ok_body(f"{rid}-01"))
    assert wait_until(lambda: done(client, rid))


def test_agent_started_wrong_token_is_401(client):
    r = client.post("/results", headers=auth("wrong"), json=STARTED)
    assert r.status_code == 401


def test_results_error_fails_the_step(client, agent):
    agent.silent_tools.add("click")
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS[1:2]}).get_json()[
        "run_id"
    ]
    assert wait_until(lambda: len(agent.sent) == 1)
    body = envelope(
        id=f"{rid}-01",
        tool="click",
        ok=False,
        error={"code": "invalid_argument", "message": "x が範囲外"},
    )
    r = client.post("/results", headers=auth(), json=body)
    assert r.status_code == 200 and r.get_json()["state"] == "accepted"
    assert wait_until(lambda: done(client, rid))
    run = client.get(f"/api/runs/{rid}").get_json()
    step = run["steps"][0]
    assert run["state"] == "failed" and step["state"] == "failed"
    assert step["error"] == "invalid_argument: x が範囲外"
    assert step["text"] == "invalid_argument: x が範囲外"


def test_results_data_becomes_step_text(client, agent):
    agent.silent_tools.add("click")
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS[1:2]}).get_json()[
        "run_id"
    ]
    assert wait_until(lambda: len(agent.sent) == 1)
    client.post("/results", headers=auth(), json=ok_body(f"{rid}-01", data={"title": "メモ帳"}))
    assert wait_until(lambda: done(client, rid))
    step = client.get(f"/api/runs/{rid}").get_json()["steps"][0]
    assert json.loads(step["text"]) == {"title": "メモ帳"}


def test_results_screenshot_png_is_decoded(client, service):
    raw = b"\x89PNG\r\n\x1a\n" + b"\x00" * 20
    seen = []
    real = service.receive_result
    service.receive_result = lambda msg, bearer: (seen.append(msg), real(msg, bearer))[1]
    data = {"taken_at": "2026-12-17T12:00:05.100+09:00", "png": base64.b64encode(raw).decode()}
    r = client.post("/results", headers=auth(), json=ok_body("s-1", "screenshot", data))
    assert r.status_code == 200
    res = seen[0].result
    assert res.shot == raw
    assert json.loads(res.text) == {**data, "png": f"<png {len(raw)} bytes>"}
