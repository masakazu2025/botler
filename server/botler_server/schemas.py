"""受けた JSON を dataclass に直し、型と必須の項目を確かめる。"""

import json
from typing import Any

from .errors import InvalidRequestError
from .models import (
    ALL_TOOLS,
    MAX_STEPS,
    MAX_WAIT_MS,
    CreateRunRequest,
    ResultMessage,
    StepSpec,
)


def _is_int(v: Any) -> bool:
    return isinstance(v, int) and not isinstance(v, bool)


def _check_arguments(n: int, tool: str, args: dict[str, Any]) -> None:
    where = f"steps[{n}]"
    if tool == "click":
        for k in ("x", "y"):
            if not _is_int(args.get(k)):
                raise InvalidRequestError(f"{where}: click の arguments.{k} は整数で必須")
    elif tool == "press_key":
        if not isinstance(args.get("key"), str) or not args["key"]:
            raise InvalidRequestError(f"{where}: press_key の arguments.key は文字列で必須")
    elif tool == "focus_window":
        if not isinstance(args.get("title"), str) or not args["title"]:
            raise InvalidRequestError(f"{where}: focus_window の arguments.title は文字列で必須")
    elif tool == "wait":
        ms = args.get("ms")
        if not _is_int(ms) or not 0 <= ms <= MAX_WAIT_MS:
            raise InvalidRequestError(f"{where}: wait の arguments.ms は 0〜{MAX_WAIT_MS} の整数")


def parse_create_run(body: Any) -> CreateRunRequest:
    if not isinstance(body, dict):
        raise InvalidRequestError("本文は JSON のオブジェクトで送る")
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
    return CreateRunRequest(out)


def parse_result(text: str | None) -> ResultMessage:
    if not text:
        raise InvalidRequestError("result パートがない")
    try:
        d = json.loads(text)
    except ValueError as e:
        raise InvalidRequestError("result パートが JSON でない") from e
    if not isinstance(d, dict) or not isinstance(d.get("id"), str):
        raise InvalidRequestError("result の id は文字列で必須")
    if not isinstance(d.get("is_error"), bool):
        raise InvalidRequestError("result の is_error は真偽値で必須")
    t = d.get("text", "")
    if not isinstance(t, str):
        raise InvalidRequestError("result の text は文字列")
    tool = d.get("tool", "")
    return ResultMessage(d["id"], tool if isinstance(tool, str) else "", d["is_error"], t)
