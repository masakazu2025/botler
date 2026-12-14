"""Werkzeug の開発用サーバーで chunked の本文が読めることを、実際のソケットで確かめる。"""

import json
import socket
import threading

from werkzeug.serving import make_server

from botler_server.api import create_app
from botler_server.models import ResultMessage
from tests.conftest import TOKEN, wait_until


def test_chunked_multipart(service, agent, terminals):
    seen: list[ResultMessage] = []
    real = service.receive_result

    def spy(msg, bearer):
        seen.append(msg)
        return real(msg, bearer)

    service.receive_result = spy
    server = make_server("127.0.0.1", 0, create_app(service, terminals), threaded=True)
    t = threading.Thread(target=server.serve_forever, daemon=True)
    t.start()
    try:
        boundary = "BOUNDARY123"
        result = json.dumps(
            {
                "id": "abc-01",
                "tool": "click",
                "is_error": False,
                "text": "clicked",
                "shots": ["a.png"],
            }
        )
        body = (
            (
                f'--{boundary}\r\nContent-Disposition: form-data; name="result"\r\n'
                f"Content-Type: application/json\r\n\r\n{result}\r\n"
                f'--{boundary}\r\nContent-Disposition: form-data; name="shot"; filename="a.png"\r\n'
                "Content-Type: image/png\r\n\r\n"
            ).encode()
            + b"\x89PNG\r\n\x1a\n"
            + b"\x00" * 3000
            + f"\r\n--{boundary}--\r\n".encode()
        )
        head = (
            "POST /results HTTP/1.1\r\nHost: 127.0.0.1\r\n"
            f"Authorization: Bearer {TOKEN}\r\n"
            f"Content-Type: multipart/form-data; boundary={boundary}\r\n"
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
        assert seen[0].id == "abc-01" and seen[0].text == "clicked"
        assert seen[0].shot is not None and seen[0].shot.startswith(b"\x89PNG")
    finally:
        server.shutdown()
        t.join(timeout=5)
