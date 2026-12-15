"""端末の登録・一覧・取得・更新・削除と、sqlite に残ること。"""

import pytest

from botler_server.api import create_app
from botler_server.models import CreateTerminalRequest
from botler_server.terminal_repository import SqlTerminalRepository, create_sqlite_engine
from botler_server.terminal_service import TerminalService

TOKEN_A = "0123456789abcdef"
TOKEN_B = "fedcba9876543210"


def body(**kw):
    return {"name": "n1", "agent_url": "http://10.0.0.5:8750", "token": TOKEN_A, **kw}


@pytest.fixture
def tc(tmp_path):
    repo = SqlTerminalRepository(create_sqlite_engine(str(tmp_path / "t.db")))
    return create_app(None, TerminalService(repo)).test_client()  # type: ignore[arg-type]


def test_create_and_get_without_token(tc):
    r = tc.post("/api/terminals", json=body(agent_url="http://10.0.0.5:8750/"))
    assert r.status_code == 201
    t = r.get_json()
    assert t["terminal_id"] and t["name"] == "n1"
    assert t["agent_url"] == "http://10.0.0.5:8750"  # 末尾の / は落とす
    assert "token" not in t
    assert t["app_settings_dir"] == ""
    g = tc.get(f"/api/terminals/{t['terminal_id']}")
    assert g.status_code == 200
    assert g.get_json() == {**t, "keymap": [], "keymap_error": None, "screen_keymap": []}


def test_list(tc):
    assert tc.get("/api/terminals").get_json() == {"terminals": []}
    a = tc.post("/api/terminals", json=body(name="b")).get_json()
    b = tc.post("/api/terminals", json=body(name="a")).get_json()
    got = tc.get("/api/terminals").get_json()["terminals"]
    assert got == [b, a]  # name 順
    assert all("token" not in t for t in got)


def test_update_changes_only_given_fields(tc):
    t = tc.post("/api/terminals", json=body()).get_json()
    url = f"/api/terminals/{t['terminal_id']}"
    r = tc.put(url, json={"name": "n2"})
    assert r.status_code == 200
    assert r.get_json() == {**t, "name": "n2"}
    r = tc.put(url, json={"agent_url": "http://h:1", "token": TOKEN_B})
    assert r.get_json() == {**t, "name": "n2", "agent_url": "http://h:1"}
    extra = {"keymap": [], "keymap_error": None, "screen_keymap": []}
    assert tc.get(url).get_json() == {**r.get_json(), **extra}


def test_delete(tc):
    t = tc.post("/api/terminals", json=body()).get_json()
    url = f"/api/terminals/{t['terminal_id']}"
    assert tc.delete(url).status_code == 204
    assert tc.get(url).status_code == 404
    assert tc.delete(url).status_code == 404
    assert tc.get("/api/terminals").get_json() == {"terminals": []}


def test_duplicate_name_is_conflict(tc):
    tc.post("/api/terminals", json=body())
    r = tc.post("/api/terminals", json=body(agent_url="http://other:1"))
    assert r.status_code == 409 and r.get_json()["error"]["code"] == "conflict"
    other = tc.post("/api/terminals", json=body(name="n2")).get_json()
    r = tc.put(f"/api/terminals/{other['terminal_id']}", json={"name": "n1"})
    assert r.status_code == 409
    # 自分の name のままの更新は重なりではない
    assert tc.put(f"/api/terminals/{other['terminal_id']}", json={"name": "n2"}).status_code == 200


@pytest.mark.parametrize(
    "bad",
    [
        {"name": ""},
        {"name": "  "},
        {"name": 1},
        {"name": "x" * 101},
        {"agent_url": "https://h:1"},
        {"agent_url": "http://"},
        {"agent_url": "h:1"},
        {"agent_url": 1},
        {"token": "short"},
        {"token": "has space 0123456789"},
        {"token": 1},
    ],
)
def test_bad_values_are_400(tc, bad):
    r = tc.post("/api/terminals", json=body(**bad))
    assert r.status_code == 400 and r.get_json()["error"]["code"] == "invalid_request"
    t = tc.post("/api/terminals", json=body(name="ok")).get_json()
    r = tc.put(f"/api/terminals/{t['terminal_id']}", json=bad)
    assert r.status_code == 400


@pytest.mark.parametrize("missing", ["name", "agent_url", "token"])
def test_missing_field_is_400(tc, missing):
    b = body()
    del b[missing]
    assert tc.post("/api/terminals", json=b).status_code == 400


def test_bad_bodies(tc):
    assert tc.post("/api/terminals", data="x", content_type="application/json").status_code == 400
    assert tc.post("/api/terminals", json=[]).status_code == 400
    t = tc.post("/api/terminals", json=body()).get_json()
    assert tc.put(f"/api/terminals/{t['terminal_id']}", json={}).status_code == 400


def test_unknown_terminal_id_is_404(tc):
    for r in (
        tc.get("/api/terminals/nope"),
        tc.put("/api/terminals/nope", json={"name": "x"}),
        tc.delete("/api/terminals/nope"),
    ):
        assert r.status_code == 404 and r.get_json()["error"]["code"] == "not_found"


def test_terminals_survive_a_new_server(tmp_path):
    path = str(tmp_path / "t.db")
    engine = create_sqlite_engine(path)
    first = TerminalService(SqlTerminalRepository(engine))
    made = first.create(CreateTerminalRequest("n1", "http://h:1", TOKEN_A))
    engine.dispose()

    second = TerminalService(SqlTerminalRepository(create_sqlite_engine(path)))
    got = second.get(made.terminal_id)
    assert (got.terminal_id, got.name, got.agent_url) == (
        made.terminal_id,
        made.name,
        made.agent_url,
    )
    assert second.list_all().terminals == [made]
    assert second.get_terminal(made.terminal_id).token == TOKEN_A  # token も残る
