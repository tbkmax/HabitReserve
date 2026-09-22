from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone


@dataclass(frozen=True)
class TimeBankState:
    balance_seconds: int = 0
    mode: str = "idle"
    activity_mode: str = ""
    activity_elapsed_seconds: int = 0
    anchor_at: datetime | None = None
    version: int = 0

    @classmethod
    def from_json(cls, value: dict) -> "TimeBankState":
        mode = str(value.get("mode", "idle"))
        server_anchor = value.get("anchor_at")
        # The server settles the state before sending it. Starting the local
        # display from the server timestamp would count the response latency
        # a second time. The browser starts its clock when it receives the
        # state, so the desktop client does the same.
        anchor = datetime.now(timezone.utc) if mode in {"working", "playing"} and server_anchor else None
        return cls(
            balance_seconds=int(value.get("balance_seconds", 0)),
            mode=mode,
            activity_mode=str(value.get("activity_mode", "")),
            activity_elapsed_seconds=int(value.get("activity_elapsed_seconds", 0)),
            anchor_at=anchor,
            version=int(value.get("version", 0)),
        )

    def elapsed_since_anchor(self, now: datetime | None = None) -> int:
        if self.mode not in {"working", "playing"} or self.anchor_at is None:
            return 0
        current = now or datetime.now(timezone.utc)
        anchor = self.anchor_at.astimezone(timezone.utc)
        return max(0, int((current - anchor).total_seconds()))

    def live_balance(self, now: datetime | None = None) -> int:
        elapsed = self.elapsed_since_anchor(now)
        if self.mode == "working":
            return self.balance_seconds + elapsed
        if self.mode == "playing":
            return self.balance_seconds - elapsed
        return self.balance_seconds

    def live_activity(self, now: datetime | None = None) -> int:
        return self.activity_elapsed_seconds + self.elapsed_since_anchor(now)

def format_duration(seconds: int, signed: bool = False) -> str:
    sign = "-" if seconds < 0 else "+" if signed and seconds > 0 else ""
    value = abs(seconds)
    hours, remainder = divmod(value, 3600)
    minutes, secs = divmod(remainder, 60)
    return f"{sign}{hours:02d}:{minutes:02d}:{secs:02d}"
