from __future__ import annotations

import ctypes

from PySide6.QtCore import QPoint, QSettings, Qt, QTimer, Signal
from PySide6.QtGui import QCursor, QMouseEvent
from PySide6.QtWidgets import QApplication, QHBoxLayout, QLabel, QPushButton, QVBoxLayout, QWidget

from .models import TimeBankState, format_duration

GWL_EXSTYLE = -20
WS_EX_TRANSPARENT = 0x20


class TimerOverlay(QWidget):
    action_requested = Signal(str)

    def __init__(self, settings: QSettings):
        super().__init__()
        self.settings = settings
        self.state = TimeBankState()
        self.drag_offset: QPoint | None = None
        self.click_through = False
        self.setWindowTitle("Time Bank Timer")
        self.setWindowFlags(Qt.WindowType.FramelessWindowHint | Qt.WindowType.WindowStaysOnTopHint | Qt.WindowType.Tool)
        self.setAttribute(Qt.WidgetAttribute.WA_TranslucentBackground)
        self.setFixedSize(310, 148)

        self.mode_label = QLabel("IDLE")
        self.mode_label.setObjectName("mode")
        self.time_label = QLabel("00:00:00")
        self.time_label.setObjectName("timer")
        controls = QHBoxLayout()
        for label, action in (("▶ WORK", "work"), ("■ STOP", "stop"), ("▶ PLAY", "play")):
            button = QPushButton(label)
            button.clicked.connect(lambda _checked=False, value=action: self.action_requested.emit(value))
            controls.addWidget(button)
        layout = QVBoxLayout(self)
        layout.addWidget(self.mode_label, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addWidget(self.time_label, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addLayout(controls)

        self.setStyleSheet("""
            QWidget { background: #0a0a0a; color: #ffffff; border: 1px solid #212327; border-radius: 8px; }
            QLabel { border: 0; }
            QLabel#mode { color: #7d8187; font: 12px 'Consolas'; letter-spacing: 2px; }
            QLabel#timer { font: 36px 'Consolas'; }
            QPushButton { background: #0a0a0a; border: 1px solid #363a3f; border-radius: 14px; padding: 6px 10px; font: 11px 'Consolas'; }
            QPushButton:hover { border-color: #ffffff; }
        """)
        position = settings.value("overlay/position")
        if isinstance(position, QPoint):
            self.move(position)
        self.timer = QTimer(self)
        self.timer.timeout.connect(self._tick)
        self.timer.start(100)

    def set_state(self, state: TimeBankState) -> None:
        self.state = state
        self._tick()

    def _tick(self) -> None:
        mode = self.state.mode
        self.mode_label.setText(mode.upper())
        self.time_label.setText(format_duration(self.state.live_activity()))
        color = "#a0c3ec" if mode == "working" else "#ff6b62" if mode == "playing" else "#ffffff"
        self.time_label.setStyleSheet(f"color: {color}; border: 0;")
        hovering = self.frameGeometry().contains(QCursor.pos())
        ctrl = bool(QApplication.keyboardModifiers() & Qt.KeyboardModifier.ControlModifier)
        should_pass = hovering and not ctrl
        if should_pass != self.click_through:
            self._set_click_through(should_pass)
        opacity = float(self.settings.value("overlay/hover_opacity", 0.22)) if should_pass else 1.0
        self.setWindowOpacity(opacity)

    def _set_click_through(self, enabled: bool) -> None:
        self.click_through = enabled
        hwnd = int(self.winId())
        get_style = ctypes.windll.user32.GetWindowLongPtrW
        set_style = ctypes.windll.user32.SetWindowLongPtrW
        style = get_style(hwnd, GWL_EXSTYLE)
        set_style(hwnd, GWL_EXSTYLE, style | WS_EX_TRANSPARENT if enabled else style & ~WS_EX_TRANSPARENT)

    def mousePressEvent(self, event: QMouseEvent) -> None:
        if event.button() == Qt.MouseButton.LeftButton and event.modifiers() & Qt.KeyboardModifier.ControlModifier:
            self.drag_offset = event.globalPosition().toPoint() - self.frameGeometry().topLeft()

    def mouseMoveEvent(self, event: QMouseEvent) -> None:
        if self.drag_offset is not None:
            self.move(event.globalPosition().toPoint() - self.drag_offset)

    def mouseReleaseEvent(self, _event: QMouseEvent) -> None:
        if self.drag_offset is not None:
            self.settings.setValue("overlay/position", self.pos())
            self.drag_offset = None
