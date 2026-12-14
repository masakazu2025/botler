"""HTTP の口。JSON を確かめ、service を呼び、結果を JSON にして返すだけ。"""

import hmac
import logging
from dataclasses import asdict
from typing import Any

from flask import Flask, jsonify, request

from .errors import InvalidRequestError, NotFoundError, ServiceError
from .schemas import parse_create_run, parse_result
from .service import RunService

log = logging.getLogger("botler_server")


def _error(status: int, code: str, message: str):
    return jsonify({"error": {"code": code, "message": message}}), status


def create_app(service: RunService, token: str) -> Flask:
    app = Flask(__name__)

    @app.errorhandler(ServiceError)
    def _service_error(e: ServiceError):
        status = (
            400
            if isinstance(e, InvalidRequestError)
            else 404
            if isinstance(e, NotFoundError)
            else 500
        )
        return _error(status, e.code, e.message)

    @app.errorhandler(404)
    def _not_found(_e: Any):
        return _error(404, "not_found", "知らない URL")

    @app.errorhandler(405)
    def _bad_method(_e: Any):
        return _error(405, "method_not_allowed", "このメソッドは使えない")

    @app.post("/api/runs")
    def post_run():
        body = request.get_json(silent=True)
        if body is None:
            raise InvalidRequestError("本文が JSON でない")
        res = service.start_run(parse_create_run(body))
        return jsonify(asdict(res)), 202

    @app.get("/api/runs/<run_id>")
    def get_run(run_id: str):
        return jsonify(asdict(service.get_run(run_id)))

    @app.post("/results")
    def post_results():
        auth = request.headers.get("Authorization", "")
        expected = f"Bearer {token}"
        if not hmac.compare_digest(auth.encode(), expected.encode()):
            return _error(401, "unauthorized", "トークンが違う")
        shots = request.files.getlist("shot")
        shot = shots[0].read() if shots else None  # 最初の 1 枚だけ使う
        msg = parse_result(request.form.get("result"), shot)
        known = service.receive_result(msg)
        return jsonify({"id": msg.id, "state": "accepted" if known else "unknown"}), 200

    return app
