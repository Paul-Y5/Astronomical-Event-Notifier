"""One way to read from a service, with every network failure as an OSError."""

import json
from http.client import HTTPException
from urllib.error import HTTPError

TIMEOUT = 10  # seconds


def read_bytes(url: str, open_url) -> bytes:
    try:
        with open_url(url, timeout=TIMEOUT) as response:
            return response.read()
    except HTTPError as error:
        error.close()  # it holds the connection open
        raise ConnectionError(f"HTTP {error.code} {error.reason}") from None
    except HTTPException as error:  # such as a reply cut short
        raise ConnectionError(f"incomplete reply: {error}") from error


def read_json(url: str, open_url):
    return json.loads(read_bytes(url, open_url))
