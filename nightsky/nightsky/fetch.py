"""One way to read JSON from a service, with every network failure as an OSError."""

import json
from http.client import HTTPException
from urllib.error import HTTPError

TIMEOUT = 10  # seconds


def read_json(url: str, open_url):
    try:
        with open_url(url, timeout=TIMEOUT) as response:
            return json.load(response)
    except HTTPError as error:
        error.close()  # it holds the connection open
        raise ConnectionError(f"HTTP {error.code} {error.reason}") from None
    except HTTPException as error:  # such as a reply cut short
        raise ConnectionError(f"incomplete reply: {error}") from error
