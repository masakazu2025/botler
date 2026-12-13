"""Agent の REST を呼ぶ（flask に依存しない。service には差し替え可能な形で渡す）。"""

from typing import Any

import requests

from .errors import AgentError


class HttpAgentClient:
    def __init__(self, agent_url: str, token: str, timeout_s: float = 10.0) -> None:
        self._url = agent_url.rstrip("/") + "/commands"
        self._headers = {"Authorization": f"Bearer {token}"}
        self._timeout_s = timeout_s

    def send(self, command_id: str, tool: str, arguments: dict[str, Any]) -> None:
        body = {"id": command_id, "tool": tool, "arguments": arguments}
        try:
            r = requests.post(self._url, json=body, headers=self._headers, timeout=self._timeout_s)
        except requests.RequestException as e:
            raise AgentError(f"Agent につながらない: {e}") from e
        if r.status_code != 202:
            raise AgentError(f"Agent が {r.status_code} を返した: {r.text[:200]}")
