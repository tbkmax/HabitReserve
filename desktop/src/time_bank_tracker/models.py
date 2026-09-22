from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import math
from typing import Any


RUNNING_MODES = frozenset({"working", "playing"})


def _utc_now() -> datetime:
    return datetime.now(timezone.utc)


def _as_utc(value: datetime) -> datetime:
    """Return an aware UTC datetime for safe elapsed-time arithmetic."""
    if value.tzinfo is None:
        return value.replace(tzinfo=timezone.utc)
    return value.astimezone(timezone.utc)


@dataclass
class TimeBankState:
    """A server snapshot rendered with the web timer's live-counting rules."""

    balance_seconds: int = 0
    mode: str = "idle"
    activity_mode: str | None = None
    activity_elapsed_seconds: int = 0
    anchor_at: datetime | None = None
    version: int = 0

    def __post_init__(self) -> None:
        self.balance_seconds = math.floor(self.balance_seconds)
        self.mode = self.mode if self.mode in RUNNING_MODES else "idle"
        self.activity_mode = (
            self.activity_mode if self.activity_mode in RUNNING_MODES else None
        )
        self.activity_elapsed_seconds = max(
            0, math.floor(self.activity_elapsed_seconds)
        )
        self.anchor_at = _as_utc(self.anchor_at) if self.anchor_at else _utc_now()
        self.version = math.floor(self.version)

    @classmethod
    def from_json(cls, payload: dict[str, Any]) -> "TimeBankState":
        """Build a state from an API/SSE payload.

        The web client treats the received balance as authoritative and starts
        its local counter at receipt time. It does not count from the server's
        serialized anchor, so request/response latency is not added locally.
        """
        balance = payload["balance_seconds"]
        mode = payload.get("mode", "idle")
        activity_mode = payload.get("activity_mode")
        activity_elapsed = payload.get("activity_elapsed_seconds", 0)
        version = payload.get("version", 0)
        if not isinstance(balance, (int, float)) or isinstance(balance, bool):
            raise TypeError("balance_seconds must be a number")
        if not isinstance(activity_elapsed, (int, float)) or isinstance(
            activity_elapsed, bool
        ):
            raise TypeError("activity_elapsed_seconds must be a number")
        if not isinstance(version, (int, float)) or isinstance(version, bool):
            raise TypeError("version must be a number")

        return cls(
            balance_seconds=math.floor(balance),
            mode=mode if isinstance(mode, str) else "idle",
            activity_mode=activity_mode if isinstance(activity_mode, str) else None,
            activity_elapsed_seconds=max(0, math.floor(activity_elapsed)),
            anchor_at=_utc_now(),
            version=math.floor(version),
        )

    def elapsed_since_anchor(self, now: datetime | None = None) -> int:
        """Return elapsed whole seconds, never counting a negative interval."""
        current = _as_utc(now) if now else _utc_now()
        elapsed = math.floor((current - self.anchor_at).total_seconds())
        return max(0, elapsed)

    def live_balance(self, now: datetime | None = None) -> int:
        """Calculate the current balance without mutating the snapshot."""
        elapsed = self.elapsed_since_anchor(now)
        if self.mode == "working":
            return self.balance_seconds + elapsed
        if self.mode == "playing":
            return self.balance_seconds - elapsed
        return self.balance_seconds

    def live_activity(self, now: datetime | None = None) -> int:
        """Calculate the displayed activity timer without mutating the snapshot."""
        if self.mode not in RUNNING_MODES:
            return self.activity_elapsed_seconds
        return self.activity_elapsed_seconds + self.elapsed_since_anchor(now)


def format_duration(total_seconds: int | float, signed: bool = False) -> str:
    """Format seconds as the web timer does: ``HH:MM:SS``.

    Negative balances retain their minus sign when ``signed`` is requested;
    activity durations remain unsigned.
    """
    seconds_value = math.floor(total_seconds)
    negative = seconds_value < 0
    seconds = abs(seconds_value)
    hours, remainder = divmod(seconds, 3600)
    minutes, seconds = divmod(remainder, 60)
    prefix = "-" if negative and signed else ""
    return f"{prefix}{hours:02d}:{minutes:02d}:{seconds:02d}"


def format_duration_parts(
    total_seconds: int | float,
    *,
    signed: bool = False,
    show_hours: bool = True,
    show_minutes: bool = True,
    show_seconds: bool = True,
) -> str:
    """Format only the selected clock fields while keeping each field stable."""
    seconds_value = math.floor(total_seconds)
    negative = seconds_value < 0
    seconds = abs(seconds_value)
    hours, remainder = divmod(seconds, 3600)
    minutes, seconds = divmod(remainder, 60)
    parts = (
        (show_hours, hours),
        (show_minutes, minutes),
        (show_seconds, seconds),
    )
    prefix = "-" if negative and signed else ""
    return prefix + ":".join(f"{value:02d}" for visible, value in parts if visible)
