from __future__ import annotations

import ctypes
from ctypes import wintypes

from PySide6.QtCore import QAbstractNativeEventFilter, QObject, Signal

from .shortcuts import parse_hotkey

WM_HOTKEY = 0x0312


class WindowsHotkeys(QObject, QAbstractNativeEventFilter):
    activated = Signal(str)

    def __init__(self) -> None:
        QObject.__init__(self)
        QAbstractNativeEventFilter.__init__(self)
        self._actions: dict[int, str] = {}

    def register(self, work: str, play: str) -> None:
        self.clear()
        for identifier, (action, sequence) in enumerate((("work", work), ("play", play)), 1):
            modifiers, key = parse_hotkey(sequence)
            if not ctypes.windll.user32.RegisterHotKey(None, identifier, modifiers, key):
                self.clear()
                raise ValueError(f"Shortcut {sequence} is already in use")
            self._actions[identifier] = action

    def clear(self) -> None:
        for identifier in self._actions:
            ctypes.windll.user32.UnregisterHotKey(None, identifier)
        self._actions.clear()

    def nativeEventFilter(self, event_type, message):
        if event_type in {b"windows_generic_MSG", b"windows_dispatcher_MSG"}:
            event = wintypes.MSG.from_address(int(message))
            if event.message == WM_HOTKEY and int(event.wParam) in self._actions:
                self.activated.emit(self._actions[int(event.wParam)])
                return True, 0
        return False, 0
