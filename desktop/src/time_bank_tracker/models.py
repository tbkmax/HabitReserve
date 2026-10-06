from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
import math
import time
from typing import Any


RUNNING_MODES = frozenset({"working", "playing"})


def _utc_now() -> datetime:
    return datetime.now(timezone.utc)


def _as_utc(value: datetime) -> datetime:
    """Return an aware UTC datetime for safe elapsed-time arithmetic."""
    if value.tzinfo is None:
        return value.replace(tzinfo=timezone.utc)
    return value.astimezone(timezone.utc)


def _parse_server_time(value: Any) -> datetime | None:
    if not isinstance(value, str) or not value:
        return None
    try:
        return _as_utc(datetime.fromisoformat(value.replace("Z", "+00:00")))
    except ValueError:
        return None


@dataclass
class TimeBankState:
    """A server snapshot rendered with the web timer's live-counting rules."""

    balance_seconds: int = 0
    mode: str = "idle"
    activity_mode: str | None = None
    activity_elapsed_seconds: int = 0
    anchor_at: datetime | None = None
    version: int = 0
    server_now: datetime | None = None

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
        self.server_now = _as_utc(self.server_now) if self.server_now else None
        wall_elapsed = max(0.0, (_utc_now() - self.anchor_at).total_seconds())
        self._monotonic_anchor = time.monotonic() - wall_elapsed

    @classmethod
    def from_json(
        cls, payload: dict[str, Any], clock_offset: timedelta | None = None
    ) -> "TimeBankState":
        """Build a state from an API/SSE payload.

        Translate the server anchor into this process's monotonic clock. Use
        the measured server offset when available so response latency does not
        erase elapsed time; otherwise use the snapshot age at receipt.
        """
        balance = payload["balance_seconds"]
        mode = payload.get("mode", "idle")
        activity_mode = payload.get("activity_mode")
        activity_elapsed = payload.get("activity_elapsed_seconds", 0)
        version = payload.get("version", 0)
        server_anchor = _parse_server_time(payload.get("anchor_at"))
        server_now = _parse_server_time(payload.get("server_now"))
        if not isinstance(balance, (int, float)) or isinstance(balance, bool):
            raise TypeError("balance_seconds must be a number")
        if not isinstance(activity_elapsed, (int, float)) or isinstance(
            activity_elapsed, bool
        ):
            raise TypeError("activity_elapsed_seconds must be a number")
        if not isinstance(version, (int, float)) or isinstance(version, bool):
            raise TypeError("version must be a number")

        received_at = _utc_now()
        elapsed_at_snapshot = 0.0
        if server_anchor is not None and server_now is not None:
            elapsed_at_snapshot = max(0.0, (server_now - server_anchor).total_seconds())

        local_anchor = received_at - timedelta(seconds=elapsed_at_snapshot)
        if server_anchor is not None and clock_offset is not None:
            local_anchor = server_anchor - clock_offset

        return cls(
            balance_seconds=math.floor(balance),
            mode=mode if isinstance(mode, str) else "idle",
            activity_mode=activity_mode if isinstance(activity_mode, str) else None,
            activity_elapsed_seconds=max(0, math.floor(activity_elapsed)),
            anchor_at=local_anchor,
            version=math.floor(version),
            server_now=server_now,
        )

    def elapsed_since_anchor(self, now: datetime | None = None) -> int:
        """Return elapsed whole seconds, never counting a negative interval."""
        if now is None:
            elapsed = math.floor(time.monotonic() - self._monotonic_anchor)
        else:
            current = _as_utc(now)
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

    def preview_action(self, action: str, clicked_at: datetime) -> "TimeBankState":
        """Freeze or restart the display at the user's click boundary."""
        balance = self.live_balance(clicked_at)
        activity = self.live_activity(clicked_at)
        activity_mode = self.activity_mode
        mode = "idle"
        if action in {"work", "play"}:
            mode = "working" if action == "work" else "playing"
            if activity_mode != mode:
                activity_mode = mode
                activity = 0
        elif action == "reset_activity":
            if activity_mode == "working":
                balance -= activity
            elif activity_mode == "playing":
                balance += activity
            activity_mode = None
            activity = 0
        return TimeBankState(balance, mode, activity_mode, activity, clicked_at, self.version)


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
