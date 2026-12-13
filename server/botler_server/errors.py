"""service が投げる自前の例外。api が HTTP の状態に直す。"""


class ServiceError(Exception):
    code = "internal_error"

    def __init__(self, message: str) -> None:
        super().__init__(message)
        self.message = message


class InvalidRequestError(ServiceError):
    code = "invalid_request"


class NotFoundError(ServiceError):
    code = "not_found"


class AgentError(Exception):
    """Agent を呼べなかった・断られた。"""
