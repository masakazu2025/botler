import pytest

from botler_server.config import ConfigError, parse_config

GOOD = {
    "listen": "127.0.0.1:9000",
    "agent_url": "http://127.0.0.1:8750/",
    "token": "0123456789abcdef",
    "step_timeout_s": 5,
}


def test_good():
    c = parse_config(GOOD)
    assert (c.host, c.port, c.agent_url, c.step_timeout_s) == (
        "127.0.0.1",
        9000,
        "http://127.0.0.1:8750",
        5.0,
    )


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
        ("agent_url", "https://x"),
        ("token", "short"),
        ("token", "has space 0123456789"),
        ("step_timeout_s", "5"),
        ("step_timeout_s", 0),
        ("step_timeout_s", True),
    ],
)
def test_bad(key, value):
    with pytest.raises(ConfigError, match=key):
        parse_config({**GOOD, key: value})
