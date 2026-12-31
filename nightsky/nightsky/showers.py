"""Major annual meteor showers.

Source: IMO Meteor Shower Calendar 2027, table 5 (imo.net). The peak is given by the solar
longitude (J2000), which repeats every year; the calendar date does not.
"""

from dataclasses import dataclass


@dataclass(frozen=True)
class Shower:
    name: str
    start: tuple[int, int]  # month, day
    end: tuple[int, int]
    solar_longitude: float
    right_ascension: float  # degrees
    declination: float
    zhr: int  # typical zenithal hourly rate at the peak

    def active_on(self, day) -> bool:
        today = (day.month, day.day)
        if self.start <= self.end:
            return self.start <= today <= self.end
        return today >= self.start or today <= self.end


SHOWERS = (
    Shower("Quadrantids", (12, 28), (1, 12), 283.15, 230, 49, 80),
    Shower("Lyrids", (4, 14), (4, 30), 32.32, 271, 34, 18),
    Shower("Eta Aquariids", (4, 19), (5, 28), 45.5, 338, -1, 50),
    Shower("Alpha Capricornids", (7, 3), (8, 15), 128, 307, -10, 5),
    Shower("Southern Delta Aquariids", (7, 12), (8, 23), 128, 340, -16, 25),
    Shower("Perseids", (7, 17), (8, 24), 140.0, 48, 58, 100),
    Shower("Orionids", (10, 2), (11, 7), 208, 95, 16, 20),
    Shower("Leonids", (11, 6), (11, 30), 235.27, 152, 22, 15),
    Shower("Geminids", (12, 4), (12, 20), 262.2, 112, 33, 150),
    Shower("Ursids", (12, 17), (12, 26), 270.7, 217, 76, 10),
)
