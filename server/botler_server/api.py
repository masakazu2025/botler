"""HTTP の口。JSON を確かめ、service を呼び、結果を JSON にして返すだけ。"""

import logging
from dataclasses import asdict
from typing import Any

from flask import Flask, jsonify, request

from .errors import (
    ConflictError,
    InvalidRequestError,
    NotFoundError,
    ServiceError,
    UnauthorizedError,
)
from .schemas import (
    parse_create_run,
    parse_create_terminal,
    parse_result,
    parse_update_terminal,
)
from .service import RunService
from .terminal_service import TerminalService

log = logging.getLogger("botler_server")


def _error(status: int, code: str, message: str):
    return jsonify({"error": {"code": code, "message": message}}), status


_STATUS: tuple[tuple[type[ServiceError], int], ...] = (
    (InvalidRequestError, 400),
    (UnauthorizedError, 401),
    (NotFoundError, 404),
    (ConflictError, 409),
)


def _json_body() -> Any:
    body = request.get_json(silent=True)
    if body is None:
        raise InvalidRequestError("本文が JSON でない")
    return body


def create_app(service: RunService, terminals: TerminalService) -> Flask:
    app = Flask(__name__)

    @app.errorhandler(ServiceError)
    def _service_error(e: ServiceError):
        status = next((s for cls, s in _STATUS if isinstance(e, cls)), 500)
        return _error(status, e.code, e.message)

    @app.errorhandler(404)
    def _not_found(_e: Any):
        return _error(404, "not_found", "知らない URL")

    @app.errorhandler(405)
    def _bad_method(_e: Any):
        return _error(405, "method_not_allowed", "このメソッドは使えない")

    @app.post("/api/terminals")
    def post_terminal():
        res = terminals.create(parse_create_terminal(_json_body()))
        return jsonify(asdict(res)), 201

    @app.get("/api/terminals")
    def list_terminals():
        return jsonify(asdict(terminals.list_all()))

    @app.get("/api/terminals/<terminal_id>")
    def get_terminal(terminal_id: str):
        return jsonify(asdict(terminals.get(terminal_id)))

    @app.put("/api/terminals/<terminal_id>")
    def put_terminal(terminal_id: str):
        res = terminals.update(terminal_id, parse_update_terminal(_json_body()))
        return jsonify(asdict(res))

    @app.delete("/api/terminals/<terminal_id>")
    def delete_terminal(terminal_id: str):
        terminals.delete(terminal_id)
        return "", 204

    @app.post("/api/runs")
    def post_run():
        res = service.start_run(parse_create_run(_json_body()))
        return jsonify(asdict(res)), 202

    @app.get("/api/runs/<run_id>")
    def get_run(run_id: str):
        return jsonify(asdict(service.get_run(run_id)))

    @app.post("/results")
    def post_results():
        auth = request.headers.get("Authorization", "")
        bearer = auth[len("Bearer ") :] if auth.startswith("Bearer ") else ""
        if not bearer or not service.authenticate_results(bearer):
            return _error(401, "unauthorized", "トークンが違う")
        shots = request.files.getlist("shot")
        shot = shots[0].read() if shots else None  # 最初の 1 枚だけ使う
        msg = parse_result(request.form.get("result"), shot)
        known = service.receive_result(msg, bearer)
        return jsonify({"id": msg.id, "state": "accepted" if known else "unknown"}), 200

    return app
