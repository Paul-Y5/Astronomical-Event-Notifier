import pytest

from nightsky.night import _sky


@pytest.fixture(scope="session", autouse=True)
def close_ephemeris():
    yield
    _sky()[1].close()
