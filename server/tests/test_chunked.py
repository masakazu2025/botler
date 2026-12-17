"""Werkzeug の開発用サーバーで chunked の本文が読めることを、実際のソケットで確かめる。"""

import base64
import json
import socket
import threading

from werkzeug.serving import make_server

from botler_server.api import create_app
from botler_server.models import AgentMessage
from tests.conftest import TOKEN, wait_until


def test_chunked_json(service, agent, terminals):
    seen: list[AgentMessage] = []
    real = service.receive_result

    def spy(msg, bearer):
        seen.append(msg)
        return real(msg, bearer)

    service.receive_result = spy
    server = make_server("127.0.0.1", 0, create_app(service, terminals), threaded=True)
    t = threading.Thread(target=server.serve_forever, daemon=True)
    t.start()
    try:
        png = b"\x89PNG\r\n\x1a\n" + b"\x00" * 3000
        payload = json.dumps(
            {
                "type": "result",
                "sent_at": "2026-12-17T12:00:05.123+09:00",
                "agent": {"version": "0.1.0"},
                "body": {
                    "id": "abc-01",
                    "tool": "screenshot",
                    "ok": True,
                    "data": {"taken_at": "t", "png": base64.b64encode(png).decode()},
                },
            }
        ).encode()
        body = payload
        head = (
            "POST /results HTTP/1.1\r\nHost: 127.0.0.1\r\n"
            f"Authorization: Bearer {TOKEN}\r\n"
            "Content-Type: application/json\r\n"
            "Transfer-Encoding: chunked\r\nConnection: close\r\n\r\n"
        ).encode()
        chunks = b""
        for i in range(0, len(body), 700):
            c = body[i : i + 700]
            chunks += f"{len(c):x}\r\n".encode() + c + b"\r\n"
        chunks += b"0\r\n\r\n"
        with socket.create_connection(("127.0.0.1", server.server_port), timeout=5) as s:
            s.sendall(head + chunks)
            resp = b""
            while data := s.recv(4096):
                resp += data
        assert resp.startswith(b"HTTP/1.1 200")
        assert wait_until(lambda: len(seen) == 1)
        res = seen[0].result
        assert res is not None and res.id == "abc-01" and res.shot == png
    finally:
        server.shutdown()
        t.join(timeout=5)
