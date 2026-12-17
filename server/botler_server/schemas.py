"""受けた JSON を dataclass に直し、型と必須の項目を確かめる。"""

import base64
import json
from typing import Any

from .errors import InvalidRequestError
from .models import (
    ALL_TOOLS,
    MAX_FONT_SIZE,
    MAX_STEPS,
    MAX_TIMEOUT_MS,
    MAX_WAIT_MS,
    TOOL_CLICK_BUTTON,
    AgentMessage,
    CreateRunRequest,
    CreateTerminalRequest,
    ResultMessage,
    StepSpec,
    UpdateTerminalRequest,
)

MAX_NAME_LEN = 100


def _is_int(v: Any) -> bool:
    return isinstance(v, int) and not isinstance(v, bool)


def _check_click_button(where: str, args: dict[str, Any]) -> None:
    name = args.get("name")
    if not isinstance(name, str) or not name.strip():
        raise InvalidRequestError(f"{where}: click_button の arguments.name は文字列で必須")
    region = args.get("region")
    if region is not None:
        if not isinstance(region, dict):
            raise InvalidRequestError(f"{where}: click_button の arguments.region はオブジェクト")
        for k in ("x", "y", "width", "height"):
            v = region.get(k)
            if not _is_int(v) or v < (1 if k in ("width", "height") else 0):
                raise InvalidRequestError(
                    f"{where}: click_button の arguments.region.{k} は"
                    f"{' 1 以上' if k in ('width', 'height') else ' 0 以上'}の整数で必須"
                )
    font = args.get("font")
    if font is not None:
        if not isinstance(font, dict):
            raise InvalidRequestError(f"{where}: click_button の arguments.font はオブジェクト")
        family = font.get("family")
        if family is not None and (not isinstance(family, str) or not family):
            raise InvalidRequestError(f"{where}: click_button の arguments.font.family は文字列")
        size = font.get("size")
        if size is not None and (not _is_int(size) or not 1 <= size <= MAX_FONT_SIZE):
            raise InvalidRequestError(
                f"{where}: click_button の arguments.font.size は 1〜{MAX_FONT_SIZE} の整数"
            )
    timeout = args.get("timeout_ms")
    if timeout is not None and (not _is_int(timeout) or not 0 <= timeout <= MAX_TIMEOUT_MS):
        raise InvalidRequestError(
            f"{where}: click_button の arguments.timeout_ms は 0〜{MAX_TIMEOUT_MS} の整数"
        )


def _check_arguments(n: int, tool: str, args: dict[str, Any]) -> None:
    where = f"steps[{n}]"
    if tool == "click":
        for k in ("x", "y"):
            if not _is_int(args.get(k)):
                raise InvalidRequestError(f"{where}: click の arguments.{k} は整数で必須")
    elif tool == "press_key":
        has_key, has_name = "key" in args, "name" in args
        if "screen" in args:
            if not has_name or has_key:
                raise InvalidRequestError(
                    f"{where}: press_key の arguments.screen は name（キー名）と一緒にだけ送る"
                )
            if not isinstance(args["screen"], str) or not args["screen"]:
                raise InvalidRequestError(f"{where}: press_key の arguments.screen は文字列で必須")
        if has_key == has_name:
            raise InvalidRequestError(
                f"{where}: press_key の arguments は key（VK 文字列）か name（キー名）の"
                "どちらか一方を送る"
            )
        field = "key" if has_key else "name"
        if not isinstance(args[field], str) or not args[field]:
            raise InvalidRequestError(f"{where}: press_key の arguments.{field} は文字列で必須")
    elif tool == "focus_window":
        if not isinstance(args.get("title"), str) or not args["title"]:
            raise InvalidRequestError(f"{where}: focus_window の arguments.title は文字列で必須")
    elif tool == TOOL_CLICK_BUTTON:
        _check_click_button(where, args)
    elif tool == "wait":
        ms = args.get("ms")
        if not _is_int(ms) or not 0 <= ms <= MAX_WAIT_MS:
            raise InvalidRequestError(f"{where}: wait の arguments.ms は 0〜{MAX_WAIT_MS} の整数")


def _check_name(v: Any) -> str:
    if not isinstance(v, str) or not v.strip() or len(v) > MAX_NAME_LEN:
        raise InvalidRequestError(f"name は空でない {MAX_NAME_LEN} 文字までの文字列")
    return v


def _check_agent_url(v: Any) -> str:
    if not isinstance(v, str) or not v.startswith("http://") or len(v) <= len("http://"):
        raise InvalidRequestError("agent_url は http:// で始まる URL")
    return v.rstrip("/")


def _check_token(v: Any) -> str:
    if not isinstance(v, str) or len(v) < 16 or any(c.isspace() for c in v):
        raise InvalidRequestError("token は 16 文字以上で、空白なしの文字列")
    return v


def _check_app_settings_dir(v: Any) -> str:
    if not isinstance(v, str):
        raise InvalidRequestError("app_settings_dir は文字列（空でもよい）")
    return v


def parse_create_terminal(body: Any) -> CreateTerminalRequest:
    if not isinstance(body, dict):
        raise InvalidRequestError("本文は JSON のオブジェクトで送る")
    for k in ("name", "agent_url", "token"):
        if k not in body:
            raise InvalidRequestError(f"{k} は必須")
    return CreateTerminalRequest(
        _check_name(body["name"]),
        _check_agent_url(body["agent_url"]),
        _check_token(body["token"]),
        _check_app_settings_dir(body.get("app_settings_dir", "")),
    )


def parse_update_terminal(body: Any) -> UpdateTerminalRequest:
    if not isinstance(body, dict):
        raise InvalidRequestError("本文は JSON のオブジェクトで送る")
    if not any(k in body for k in ("name", "agent_url", "token", "app_settings_dir")):
        raise InvalidRequestError("name・agent_url・token・app_settings_dir のどれかを送る")
    return UpdateTerminalRequest(
        _check_name(body["name"]) if "name" in body else None,
        _check_agent_url(body["agent_url"]) if "agent_url" in body else None,
        _check_token(body["token"]) if "token" in body else None,
        _check_app_settings_dir(body["app_settings_dir"]) if "app_settings_dir" in body else None,
    )


def parse_create_run(body: Any) -> CreateRunRequest:
    if not isinstance(body, dict):
        raise InvalidRequestError("本文は JSON のオブジェクトで送る")
    terminal_id = body.get("terminal_id")
    if not isinstance(terminal_id, str) or not terminal_id:
        raise InvalidRequestError("terminal_id は文字列で必須")
    steps = body.get("steps")
    if not isinstance(steps, list):
        raise InvalidRequestError("steps は配列で必須")
    if not 1 <= len(steps) <= MAX_STEPS:
        raise InvalidRequestError(f"steps は 1〜{MAX_STEPS} 個")
    out: list[StepSpec] = []
    for n, s in enumerate(steps, start=1):
        if not isinstance(s, dict):
            raise InvalidRequestError(f"steps[{n}] はオブジェクトで書く")
        tool = s.get("tool")
        if tool not in ALL_TOOLS:
            raise InvalidRequestError(f"steps[{n}]: tool は {', '.join(ALL_TOOLS)} のどれか")
        args = s.get("arguments")
        if not isinstance(args, dict):
            raise InvalidRequestError(f"steps[{n}]: arguments はオブジェクトで必須")
        _check_arguments(n, tool, args)
        out.append(StepSpec(tool, args))
    return CreateRunRequest(terminal_id, out)


def _str_field(d: dict[str, Any], key: str, where: str) -> str:
    v = d.get(key)
    if not isinstance(v, str):
        raise InvalidRequestError(f"{where}{key} は文字列で必須")
    return v


def _data_text(data: dict[str, Any], png: bytes | None) -> str:
    shown = data
    if png is not None:
        shown = {**data, "png": f"<png {len(png)} bytes>"}
    return json.dumps(shown, ensure_ascii=False)


def _parse_result_body(body: Any) -> ResultMessage:
    if not isinstance(body, dict):
        raise InvalidRequestError("body はオブジェクトで必須")
    rid = _str_field(body, "id", "body.")
    tool = _str_field(body, "tool", "body.")
    ok = body.get("ok")
    if not isinstance(ok, bool):
        raise InvalidRequestError("body.ok は真偽値で必須")
    if ok:
        data = body.get("data")
        if not isinstance(data, dict):
            raise InvalidRequestError("ok が true のとき body.data はオブジェクトで必須")
        png: bytes | None = None
        if tool == "screenshot":
            raw = data.get("png")
            if not isinstance(raw, str):
                raise InvalidRequestError("screenshot の data.png は文字列で必須")
            try:
                png = base64.b64decode(raw, validate=True)
            except ValueError as e:
                raise InvalidRequestError("screenshot の data.png が base64 でない") from e
        return ResultMessage(rid, tool, True, data, shot=png, text=_data_text(data, png))
    err = body.get("error")
    if not isinstance(err, dict):
        raise InvalidRequestError("ok が false のとき body.error はオブジェクトで必須")
    code = _str_field(err, "code", "body.error.")
    message = _str_field(err, "message", "body.error.")
    edata = err.get("data")
    if edata is not None and not isinstance(edata, dict):
        raise InvalidRequestError("body.error.data はオブジェクト")
    return ResultMessage(rid, tool, False, {}, code, message, edata, text=f"{code}: {message}")


def parse_result(body: Any) -> AgentMessage:
    if not isinstance(body, dict):
        raise InvalidRequestError("本文は JSON のオブジェクトで送る")
    mtype = body.get("type")
    if mtype not in ("result", "started"):
        raise InvalidRequestError("type は result か started")
    sent_at = _str_field(body, "sent_at", "")
    agent = body.get("agent")
    if not isinstance(agent, dict):
        raise InvalidRequestError("agent はオブジェクトで必須")
    version = _str_field(agent, "version", "agent.")
    if mtype == "started":
        return AgentMessage(mtype, sent_at, version)
    return AgentMessage(mtype, sent_at, version, _parse_result_body(body.get("body")))
