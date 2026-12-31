"""Current location of this computer, estimated from its IP address.

It is approximate (city level) and wrong behind a VPN. In ZE the phone's GPS should fill in the
`Location`; this function is only for running on a computer.
"""

from urllib.request import urlopen

from nightsky.fetch import read_json
from nightsky.night import Location

SERVICE = "https://ipinfo.io/json"


class LocationUnavailable(Exception):
    """The current location is unknown. It is never replaced by a default place."""


def location_from_ip(open_url=urlopen) -> Location:
    try:
        data = read_json(SERVICE, open_url)
        latitude, longitude = (float(v) for v in data["loc"].split(","))
        return Location(latitude, longitude, data["timezone"], data.get("city"), approximate=True)
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as error:
        raise LocationUnavailable("could not get the current location") from error
