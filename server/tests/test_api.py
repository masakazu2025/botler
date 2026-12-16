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
    assert body["steps"][0]["text"] == "focus_window done"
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


def test_results_auth(client):
    for headers in ({}, {"Authorization": "Bearer wrong"}, {"Authorization": TOKEN}):
        r = client.post("/results", headers=headers, data={"result": "{}"})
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
    form = {"result": f'{{"id": "{rid}-01", "tool": "click", "is_error": false, "text": "x"}}'}
    # 別の端末の token では受けない（run は進まない）
    r = client.post("/results", headers={"Authorization": f"Bearer {other}"}, data=form)
    assert r.status_code == 401
    assert client.get(f"/api/runs/{rid}").get_json()["state"] == "running"
    # run の端末の token なら受ける
    r = client.post("/results", headers={"Authorization": f"Bearer {TOKEN}"}, data=form)
    assert r.status_code == 200 and r.get_json()["state"] == "accepted"
    assert wait_until(lambda: done(client, rid))


def test_results_unknown_id_is_2xx(client):
    r = client.post(
        "/results",
        headers={"Authorization": f"Bearer {TOKEN}"},
        data={
            "result": '{"id": "zzz", "tool": "click", "is_error": false, "text": "", "shots": []}'
        },
    )
    assert r.status_code == 200
    assert r.get_json()["state"] == "unknown"


def test_results_bad_body(client):
    r = client.post("/results", headers={"Authorization": f"Bearer {TOKEN}"}, data={"x": "1"})
    assert r.status_code == 400


STARTED = (
    '{"id": "agent-started-20261216-120000.000", "tool": "agent_started",'
    ' "is_error": false, "text": "started", "shots": []}'
)


def test_agent_started_is_logged(client, caplog):
    with caplog.at_level("INFO", logger="botler_server"):
        r = client.post(
            "/results", headers={"Authorization": f"Bearer {TOKEN}"}, data={"result": STARTED}
        )
    assert r.status_code == 200
    assert r.get_json() == {"id": "agent-started-20261216-120000.000", "state": "accepted"}
    assert any("の Agent が起動した" in m and TID in m for m in caplog.messages)


def test_agent_started_does_not_touch_waiting_step(client, agent):
    agent.silent_tools.add("click")
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": STEPS[1:2]}).get_json()[
        "run_id"
    ]
    assert wait_until(lambda: len(agent.sent) == 1)
    r = client.post(
        "/results", headers={"Authorization": f"Bearer {TOKEN}"}, data={"result": STARTED}
    )
    assert r.status_code == 200
    assert client.get(f"/api/runs/{rid}").get_json()["state"] == "running"
    form = {"result": f'{{"id": "{rid}-01", "tool": "click", "is_error": false, "text": "x"}}'}
    client.post("/results", headers={"Authorization": f"Bearer {TOKEN}"}, data=form)
    assert wait_until(lambda: done(client, rid))


def test_agent_started_wrong_token_is_401(client):
    r = client.post("/results", headers={"Authorization": "Bearer wrong"}, data={"result": STARTED})
    assert r.status_code == 401
