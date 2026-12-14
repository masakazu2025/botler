import pytest

from botler_server.config import ConfigError, parse_config

GOOD = {
    "listen": "127.0.0.1:9000",
    "db_path": "botler.db",
    "step_timeout_s": 5,
}


def test_good():
    c = parse_config(GOOD)
    assert (c.host, c.port, c.db_path, c.step_timeout_s) == ("127.0.0.1", 9000, "botler.db", 5.0)


def test_agent_url_and_token_are_no_longer_settings():
    c = parse_config({**GOOD, "agent_url": "http://x", "token": "0123456789abcdef"})
    assert not hasattr(c, "agent_url") and not hasattr(c, "token")


@pytest.mark.parametrize("key", list(GOOD))
def test_missing(key):
    d = dict(GOOD)
    del d[key]
    with pytest.raises(ConfigError, match=key):
        parse_config(d)


@pytest.mark.parametrize(
    "key,value",
    [
        ("listen", "nohost"),
        ("listen", "h:99999"),
        ("listen", 9000),
        ("db_path", 1),
        ("db_path", " "),
        ("step_timeout_s", "5"),
        ("step_timeout_s", 0),
        ("step_timeout_s", True),
    ],
)
def test_bad(key, value):
    with pytest.raises(ConfigError, match=key):
        parse_config({**GOOD, key: value})


def test_click_button_defaults():
    cb = parse_config(GOOD).click_button
    assert cb.fonts[0] == "Yu Gothic UI" and len(cb.fonts) == 7
    assert (cb.size_min, cb.size_max, cb.timeout_ms) == (9, 24, 10000)
    assert 0 < cb.threshold <= 1


def test_click_button_override():
    click_button = {"fonts": ["A"], "size_max": 30, "threshold": 0.7}
    cb = parse_config({**GOOD, "click_button": click_button}).click_button
    assert cb.fonts == ("A",) and cb.size_max == 30 and cb.threshold == 0.7
    assert cb.size_min == 9


@pytest.mark.parametrize(
    "bad",
    [
        [],
        {"fonts": []},
        {"fonts": [1]},
        {"size_min": 20, "size_max": 10},
        {"threshold": 0},
        {"retry_interval_ms": -1},
        {"timeout_ms": "10"},
    ],
)
def test_click_button_bad(bad):
    with pytest.raises(ConfigError, match="click_button"):
        parse_config({**GOOD, "click_button": bad})
