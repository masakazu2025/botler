"""キーマップ：mockapp の footer.csv の読み取り、端末の登録・更新、press_key の name。"""

import pytest

from botler_server.api import create_app
from botler_server.errors import KeymapReadError
from botler_server.keymap import to_vk
from botler_server.mockapp_keymap import MockappKeymapReader
from botler_server.models import UpdateTerminalRequest
from botler_server.terminal_repository import SqlTerminalRepository, create_sqlite_engine
from botler_server.terminal_service import TerminalService
from tests.conftest import AGENT_URL, TID, TOKEN, wait_until

HEADER = "screen,row,slot,button,key\n"


def read(tmp_path, text: str | None, raw: bytes | None = None):
    if raw is not None:
        (tmp_path / "footer.csv").write_bytes(raw)
    elif text is not None:
        (tmp_path / "footer.csv").write_text(text, encoding="utf-8")
    return {e.name: e for e in MockappKeymapReader().read(str(tmp_path)).keymap}


DEFAULT = {
    "新規": "VK_F1",
    "編集": "VK_F2",
    "削除": None,  # list は F3、edit は F4 で重なり
    "検索": "VK_SHIFT+VK_F5",
    "設定": "VK_SHIFT+VK_F12",
    "登録": "VK_F9",
    "取消": None,  # new は F2、edit は F8 で重なり
    "更新": "VK_F1",
    "戻る": "VK_F12",
}


def assert_default(km):
    assert {n: e.key for n, e in km.items()} == DEFAULT
    assert {n for n, e in km.items() if e.conflict} == {"削除", "取消"}


def test_to_vk():
    assert to_vk("F2") == "VK_F2"
    assert to_vk("Shift+F5") == "VK_SHIFT+VK_F5"
    assert to_vk("Shift+F12") == "VK_SHIFT+VK_F12"


def test_missing_file_is_default(tmp_path):
    assert_default(read(tmp_path, None))


def test_header_mismatch_is_default_for_all(tmp_path):
    assert_default(read(tmp_path, "screen,row,slot,name,key\nlist,1,1,新規,F5\n"))
    assert_default(read(tmp_path, ""))


def test_valid_file_and_bom(tmp_path):
    text = HEADER + "list,1,1,新規,F5\nlist,2,3,編集,Shift+F6\n"
    km = read(tmp_path, None, raw=b"\xef\xbb\xbf" + text.encode())
    assert km["新規"].key == "VK_F5" and km["編集"].key == "VK_SHIFT+VK_F6"
    # 残った行の画面（list）以外は既定
    assert km["登録"].key == "VK_F9"
    # list は 2 行だけ（削除・検索・設定は list の既定には入らない）
    assert "検索" not in km and "設定" not in km
    # 削除は edit だけ
    assert km["削除"].key == "VK_F4" and not km["削除"].conflict


@pytest.mark.parametrize(
    "line",
    [
        "foo,1,1,新規,F1",  # 知らない screen
        "list,1,1,登録,F1",  # その画面にない button
        "list,3,1,新規,F1",  # 範囲外の row
        "list,0,1,新規,F1",
        "list,1,13,新規,F1",  # 範囲外の slot
        "list,1,0,新規,F1",
        "list,1,x,新規,F1",
        "list,1,1,新規,F13",  # F1〜F12 でない
        "list,1,1,新規,Ctrl+F1",
        "list,1,1,新規,f1",
        "list,1,1,新規",  # 列が足りない
        "list,1,1,新規,F1,x",  # 列が多い
    ],
)
def test_invalid_row_is_dropped_and_screen_falls_back(tmp_path, line):
    # list の有効な行がなくなるので、list は既定の内容
    km = read(tmp_path, HEADER + line + "\n")
    assert_default(km)


def test_invalid_row_dropped_keeps_valid(tmp_path):
    km = read(tmp_path, HEADER + "list,1,1,新規,F5\nlist,1,2,編集,F13\n\nbad\n")
    assert km["新規"].key == "VK_F5"
    assert "編集" not in km  # 無効な行だけが捨てられ、list は 1 行


def test_overlap_in_screen_keeps_first(tmp_path):
    text = HEADER + (
        "list,1,1,新規,F1\n"
        "list,1,1,編集,F2\n"  # 同じ row・slot
        "list,1,2,編集,F1\n"  # 同じ key
        "list,1,3,新規,F4\n"  # 同じ button
        "list,1,4,削除,F3\n"
    )
    km = read(tmp_path, text)
    assert km["新規"].key == "VK_F1"
    assert km["削除"].conflict  # list の F3 と、既定の edit の F4
    assert "編集" not in km


def test_conflict_across_screens_and_same_key_is_not_conflict(tmp_path):
    text = HEADER + (
        "list,1,1,削除,F3\nedit,1,1,削除,F3\n"  # 同じキー：重なりでない
        "new,1,1,取消,F2\nedit,1,2,取消,F8\n"  # 違うキー：重なり
    )
    km = read(tmp_path, text)
    assert km["削除"].key == "VK_F3" and not km["削除"].conflict
    assert km["取消"].key is None and km["取消"].conflict


def test_unreadable(tmp_path):
    with pytest.raises(KeymapReadError):
        MockappKeymapReader().read(str(tmp_path / "nope"))
    (tmp_path / "footer.csv").write_bytes(b"\xff\xfe\x00bad")
    with pytest.raises(KeymapReadError):
        MockappKeymapReader().read(str(tmp_path))


# --- 端末の登録・更新・取得 ---


@pytest.fixture
def tc(tmp_path):
    repo = SqlTerminalRepository(create_sqlite_engine(str(tmp_path / "t.db")))
    svc = TerminalService(repo, keymap_reader=MockappKeymapReader())
    return create_app(None, svc).test_client()  # type: ignore[arg-type]


def tbody(**kw):
    return {"name": "n1", "agent_url": "http://h:1", "token": "0123456789abcdef", **kw}


def test_create_builds_keymap_and_persists(tc, tmp_path):
    d = tmp_path / "app"
    d.mkdir()
    (d / "footer.csv").write_text(HEADER + "list,1,1,新規,F5\n", encoding="utf-8")
    t = tc.post("/api/terminals", json=tbody(app_settings_dir=str(d))).get_json()
    assert t["app_settings_dir"] == str(d)
    g = tc.get(f"/api/terminals/{t['terminal_id']}").get_json()
    assert g["keymap_error"] is None
    km = {e["name"]: e for e in g["keymap"]}
    assert km["新規"] == {"name": "新規", "key": "VK_F5", "conflict": False}
    assert "token" not in g
    assert "keymap" not in tc.get("/api/terminals").get_json()["terminals"][0]
    # 保存してあるので、ファイルを消しても GET は変わらない（流すたびには作らない）
    (d / "footer.csv").unlink()
    assert tc.get(f"/api/terminals/{t['terminal_id']}").get_json() == g


def test_update_rebuilds_keymap(tc, tmp_path):
    d = tmp_path / "app"
    d.mkdir()
    (d / "footer.csv").write_text(HEADER + "list,1,1,新規,F5\n", encoding="utf-8")
    t = tc.post("/api/terminals", json=tbody(app_settings_dir=str(d))).get_json()
    url = f"/api/terminals/{t['terminal_id']}"
    (d / "footer.csv").write_text(HEADER + "list,1,1,新規,F6\n", encoding="utf-8")
    assert tc.put(url, json={"name": "n2"}).status_code == 200  # 設定先はそのまま、作り直す
    km = {e["name"]: e for e in tc.get(url).get_json()["keymap"]}
    assert km["新規"]["key"] == "VK_F6"
    # 空にすると、キーマップも空
    r = tc.put(url, json={"app_settings_dir": ""})
    assert r.get_json()["app_settings_dir"] == ""
    assert tc.get(url).get_json()["keymap"] == []


def test_empty_dir_gives_empty_keymap(tc):
    t = tc.post("/api/terminals", json=tbody()).get_json()
    g = tc.get(f"/api/terminals/{t['terminal_id']}").get_json()
    assert g["keymap"] == [] and g["keymap_error"] is None


def test_unreadable_dir_succeeds_with_error(tc, tmp_path):
    r = tc.post("/api/terminals", json=tbody(app_settings_dir=str(tmp_path / "nope")))
    assert r.status_code == 201
    g = tc.get(f"/api/terminals/{r.get_json()['terminal_id']}").get_json()
    assert g["keymap"] == [] and "nope" in g["keymap_error"]


def test_app_settings_dir_must_be_string(tc):
    assert tc.post("/api/terminals", json=tbody(app_settings_dir=1)).status_code == 400


# --- press_key の name ---


@pytest.fixture
def run_env(terminals, make_service, tmp_path):
    d = tmp_path / "app"
    d.mkdir()
    (d / "footer.csv").write_text(
        HEADER + "list,1,1,新規,F5\nlist,2,1,検索,Shift+F5\nnew,1,2,取消,F2\nedit,1,1,取消,F8\n",
        encoding="utf-8",
    )
    t = terminals.update(TID, UpdateTerminalRequest(app_settings_dir=str(d)))
    assert t.app_settings_dir == str(d)
    service = make_service()
    return create_app(service, terminals).test_client()


def post(c, args):
    return c.post(
        "/api/runs", json={"terminal_id": TID, "steps": [{"tool": "press_key", "arguments": args}]}
    )


def test_press_key_name_is_resolved(run_env, agent):
    r = post(run_env, {"name": "検索"})
    assert r.status_code == 202
    assert wait_until(lambda: len(agent.sent) == 1)
    assert agent.sent[0][1:] == ("press_key", {"key": "VK_SHIFT+VK_F5"})
    assert agent.sent_to[0] == (AGENT_URL, TOKEN)
    run = run_env.get(f"/api/runs/{r.get_json()['run_id']}").get_json()
    assert run["steps"][0]["arguments"] == {"key": "VK_SHIFT+VK_F5"}


def test_press_key_key_still_works(run_env, agent):
    assert post(run_env, {"key": "VK_F2"}).status_code == 202
    assert wait_until(lambda: len(agent.sent) == 1)
    assert agent.sent[0][2] == {"key": "VK_F2"}


@pytest.mark.parametrize(
    "args",
    [{}, {"key": "VK_F2", "name": "新規"}, {"name": ""}, {"name": 1}, {"key": ""}],
)
def test_press_key_needs_exactly_one(run_env, args):
    assert post(run_env, args).status_code == 400


def test_press_key_unknown_name_and_conflict_are_400(run_env, agent):
    r = post(run_env, {"name": "ない"})
    assert r.status_code == 400 and "キーマップにない" in r.get_json()["error"]["message"]
    r = post(run_env, {"name": "取消"})
    assert r.status_code == 400 and "重なり" in r.get_json()["error"]["message"]
    assert agent.sent == []


# --- 画面ごとの割り当て・press_key の screen ---

SCREEN_FOOTER = HEADER + "list,1,3,削除,F3\nlist,2,1,検索,Shift+F5\nedit,1,1,削除,F4\n"


def test_reader_returns_screen_keymap(tmp_path):
    (tmp_path / "footer.csv").write_text(SCREEN_FOOTER, encoding="utf-8")
    data = MockappKeymapReader().read(str(tmp_path))
    sk = [(e.screen, e.name, e.key) for e in data.screen_keymap]
    assert sk[:3] == [
        ("list", "削除", "VK_F3"),
        ("list", "検索", "VK_SHIFT+VK_F5"),
        ("new", "登録", "VK_F9"),  # 行のない画面は既定
    ]
    assert ("edit", "削除", "VK_F4") in sk


def test_get_terminal_has_screen_keymap_and_persists(tc, tmp_path):
    d = tmp_path / "app"
    d.mkdir()
    (d / "footer.csv").write_text(SCREEN_FOOTER, encoding="utf-8")
    t = tc.post("/api/terminals", json=tbody(app_settings_dir=str(d))).get_json()
    url = f"/api/terminals/{t['terminal_id']}"
    g = tc.get(url).get_json()
    assert g["screen_keymap"][0] == {"screen": "list", "name": "削除", "key": "VK_F3"}
    assert {"screen": "edit", "name": "削除", "key": "VK_F4"} in g["screen_keymap"]
    listed = tc.get("/api/terminals").get_json()["terminals"][0]
    assert "keymap" in g and "screen_keymap" not in listed
    (d / "footer.csv").unlink()
    assert tc.get(url).get_json()["screen_keymap"] == g["screen_keymap"]


@pytest.fixture
def screen_env(terminals, make_service, tmp_path):
    d = tmp_path / "app"
    d.mkdir()
    (d / "footer.csv").write_text(SCREEN_FOOTER, encoding="utf-8")
    terminals.update(TID, UpdateTerminalRequest(app_settings_dir=str(d)))
    return create_app(make_service(), terminals).test_client()


def test_press_key_with_screen_resolves_conflict(screen_env, agent):
    assert post(screen_env, {"name": "削除", "screen": "edit"}).status_code == 202
    assert wait_until(lambda: len(agent.sent) == 1)
    assert agent.sent[0][1:] == ("press_key", {"key": "VK_F4"})
    assert post(screen_env, {"name": "削除", "screen": "list"}).status_code == 202
    assert wait_until(lambda: len(agent.sent) == 2)
    assert agent.sent[1][2] == {"key": "VK_F3"}


def test_press_key_conflict_without_screen_asks_for_screen(screen_env, agent):
    r = post(screen_env, {"name": "削除"})
    assert r.status_code == 400 and "arguments.screen" in r.get_json()["error"]["message"]
    assert agent.sent == []


def test_press_key_unknown_screen_or_name_in_screen_is_400(screen_env, agent):
    r = post(screen_env, {"name": "削除", "screen": "nope"})
    assert r.status_code == 400 and "nope" in r.get_json()["error"]["message"]
    r = post(screen_env, {"name": "新規", "screen": "edit"})
    assert r.status_code == 400 and "新規" in r.get_json()["error"]["message"]
    assert agent.sent == []


@pytest.mark.parametrize(
    "args",
    [
        {"key": "VK_F2", "screen": "list"},
        {"name": "削除", "screen": ""},
        {"name": "削除", "screen": 1},
        {"key": "VK_F2", "name": "削除", "screen": "list"},
    ],
)
def test_press_key_screen_needs_name_and_string(screen_env, args):
    assert post(screen_env, args).status_code == 400
