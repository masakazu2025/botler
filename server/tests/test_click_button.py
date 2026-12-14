"""STEP click_button を、偽の Agent（screenshot に絵を返し、click を受ける）で流す。"""

import cv2
import pytest

from botler_server.api import create_app
from botler_server.button_finder import ButtonFinder
from botler_server.config import ClickButtonConfig
from tests.conftest import TID, wait_until
from tests.test_button_finder import FAMILIES, SIZES, center, fake_render, make_screen


class FakeClock:
    def __init__(self) -> None:
        self.now = 0.0

    def __call__(self) -> float:
        return self.now

    def sleep(self, s: float) -> None:
        self.now += s


def png(img) -> bytes:
    ok, buf = cv2.imencode(".png", img)
    assert ok
    return buf.tobytes()


@pytest.fixture
def clock():
    return FakeClock()


@pytest.fixture
def cfg():
    return ClickButtonConfig(
        fonts=tuple(FAMILIES),
        size_min=SIZES.start,
        size_max=SIZES.stop - 1,
        threshold=0.62,
        retry_interval_ms=200,
        timeout_ms=1000,
    )


@pytest.fixture
def client(make_service, clock, cfg, terminals):
    finder = ButtonFinder(fake_render, cfg.fonts, SIZES, cfg.threshold)
    svc = make_service(sleep=clock.sleep, clock=clock, finder=finder, click_button=cfg)
    return create_app(svc, terminals).test_client()


def run(client, steps):
    rid = client.post("/api/runs", json={"terminal_id": TID, "steps": steps}).get_json()["run_id"]
    assert wait_until(lambda: client.get(f"/api/runs/{rid}").get_json()["state"] != "running")
    return client.get(f"/api/runs/{rid}").get_json()


def cb(name, **kw):
    return {"tool": "click_button", "arguments": {"name": name, **kw}}


def sent_tools(agent):
    return [t for _, t, _ in agent.sent]


def test_finds_and_clicks_center(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB", (250, 120): "CD"}))]
    body = run(client, [cb("CD")])
    assert body["state"] == "succeeded"
    assert sent_tools(agent) == ["screenshot", "click"]
    x, y = center("CD", 250, 120)
    assert agent.sent[1][2] == {"x": x, "y": y}
    text = body["steps"][0]["text"]
    assert f"clicked ({x}, {y})" in text
    for key in ("score:", "shots: 1", "found_ms:", "font: F2 13px", "font_decide_ms:"):
        assert key in text


def test_retries_until_the_button_appears(client, agent):
    blank = make_screen({})
    agent.screens = [png(blank), png(blank), png(make_screen({(30, 40): "AB"}))]
    body = run(client, [cb("AB")])
    assert body["state"] == "succeeded"
    assert sent_tools(agent) == ["screenshot"] * 3 + ["click"]
    assert "shots: 3" in body["steps"][0]["text"]


def test_not_found_fails_after_timeout_and_stops_run(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB"}))]
    body = run(client, [cb("ZZ", timeout_ms=600), {"tool": "press_key", "arguments": {"key": "A"}}])
    assert body["state"] == "failed"
    assert [s["state"] for s in body["steps"]] == ["failed", "skipped"]
    assert "ZZ" in body["steps"][0]["error"] and "最高点" in body["steps"][0]["error"]
    assert "click" not in sent_tools(agent)
    assert sent_tools(agent).count("screenshot") >= 2
    assert "not found" in body["steps"][0]["text"] and "shots:" in body["steps"][0]["text"]


def test_timeout_zero_tries_once(client, agent):
    agent.screens = [png(make_screen({}))]
    body = run(client, [cb("AB", timeout_ms=0)])
    assert body["state"] == "failed"
    assert sent_tools(agent) == ["screenshot"]


def test_region_limits_the_search(client, agent):
    # 同じ名前が左右にある。右半分を region にすると右が押される
    agent.screens = [png(make_screen({(20, 40): "AB", (300, 40): "AB"}))]
    body = run(client, [cb("AB", region={"x": 200, "y": 0, "width": 200, "height": 240})])
    assert body["state"] == "succeeded"
    x, y = center("AB", 300, 40)
    assert agent.sent[-1][2] == {"x": x, "y": y}


def test_region_excludes_the_button(client, agent):
    agent.screens = [png(make_screen({(20, 40): "AB"}))]
    body = run(
        client, [cb("AB", region={"x": 200, "y": 0, "width": 200, "height": 240}, timeout_ms=0)]
    )
    assert body["state"] == "failed"
    assert "click" not in sent_tools(agent)


def test_region_outside_the_screen(client, agent):
    agent.screens = [png(make_screen({(20, 40): "AB"}))]
    body = run(client, [cb("AB", region={"x": 5000, "y": 0, "width": 10, "height": 10})])
    assert body["state"] == "failed"
    assert "region" in body["steps"][0]["error"]


def test_font_is_remembered_within_a_run(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB", (250, 120): "CD"}))]
    body = run(client, [cb("AB"), cb("CD")])
    assert body["state"] == "succeeded"
    assert "font_decide_ms" in body["steps"][0]["text"]
    assert "font_decide_ms" not in body["steps"][1]["text"]
    assert "font: F2 13px" in body["steps"][1]["text"]
    # 次の run では覚えていない
    body2 = run(client, [cb("CD")])
    assert "font_decide_ms" in body2["steps"][0]["text"]


def test_given_font_skips_the_search(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB"}))]
    body = run(client, [cb("AB", font={"family": "F2", "size": 13})])
    assert body["state"] == "succeeded"
    assert "font_decide_ms" not in body["steps"][0]["text"]
    assert "font: F2 13px" in body["steps"][0]["text"]


def test_given_family_only_searches_the_size(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB"}))]
    body = run(client, [cb("AB", font={"family": "F2"})])
    assert body["state"] == "succeeded"
    assert "font: F2 13px" in body["steps"][0]["text"]


def test_wrong_given_font_is_not_found(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB"}))]
    body = run(client, [cb("AB", font={"family": "F1", "size": 13}, timeout_ms=0)])
    assert body["state"] == "failed"


def test_screenshot_without_image_fails(client, agent):
    body = run(client, [cb("AB")])  # agent.screens が空なので画像が付かない
    assert body["state"] == "failed"
    assert "画像" in body["steps"][0]["error"]


def test_click_failure_fails_step(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB"}))]
    agent.error_result_tools.add("click")
    body = run(client, [cb("AB")])
    assert body["state"] == "failed"
    assert "clicked" in body["steps"][0]["text"]


def test_not_available_without_finder(make_service, terminals):
    svc = make_service()
    c = create_app(svc, terminals).test_client()
    body = run(c, [cb("AB")])
    assert body["state"] == "failed"


@pytest.mark.parametrize(
    "args",
    [
        {},
        {"name": ""},
        {"name": 1},
        {"name": "AB", "region": {"x": 0, "y": 0, "width": 0, "height": 5}},
        {"name": "AB", "region": {"x": -1, "y": 0, "width": 5, "height": 5}},
        {"name": "AB", "region": {"x": 0, "y": 0, "width": 5}},
        {"name": "AB", "region": [1, 2, 3, 4]},
        {"name": "AB", "font": {"size": 0}},
        {"name": "AB", "font": {"family": ""}},
        {"name": "AB", "font": "Meiryo"},
        {"name": "AB", "timeout_ms": -1},
        {"name": "AB", "timeout_ms": "5"},
    ],
)
def test_invalid_arguments(client, args):
    r = client.post(
        "/api/runs",
        json={"terminal_id": TID, "steps": [{"tool": "click_button", "arguments": args}]},
    )
    assert r.status_code == 400
    assert "click_button" in r.get_json()["error"]["message"]


def test_valid_arguments_accepted(client, agent):
    agent.screens = [png(make_screen({(30, 40): "AB"}))]
    full = cb(
        "AB",
        region={"x": 0, "y": 0, "width": 400, "height": 240},
        font={"family": "F2", "size": 13},
        timeout_ms=500,
    )
    assert run(client, [full])["state"] == "succeeded"
