import io
from urllib.error import HTTPError

import pytest
from helpers import cut_short, fails, replies

from nightsky.fetch import read_json


def test_reads_json():
    assert read_json("https://example.org", replies({"a": 1})) == {"a": 1}


def test_an_error_reply_is_closed():
    body = io.BytesIO(b"slow down")

    def refused(url, timeout):
        raise HTTPError(url, 429, "Too Many Requests", None, body)

    with pytest.raises(OSError, match="429"):
        read_json("https://example.org", refused)
    assert body.closed


@pytest.mark.parametrize("open_url", [fails, cut_short])
def test_every_network_failure_is_an_oserror(open_url):
    with pytest.raises(OSError):
        read_json("https://example.org", open_url)


def test_text_that_is_not_json_is_a_valueerror():
    with pytest.raises(ValueError):
        read_json("https://example.org", replies("hello"))
