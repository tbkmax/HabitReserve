from __future__ import annotations

import ctypes

from PySide6.QtCore import QPoint, QSettings, Qt, QTimer, Signal
from PySide6.QtGui import QCursor, QIcon, QMouseEvent
from PySide6.QtWidgets import QApplication, QHBoxLayout, QLabel, QPushButton, QVBoxLayout, QWidget

from .assets import asset_path
from .models import TimeBankState, format_duration

GWL_EXSTYLE = -20
WS_EX_TRANSPARENT = 0x20
VK_CONTROL = 0x11


class TimerOverlay(QWidget):
    action_requested = Signal(str)

    def __init__(self, settings: QSettings):
        super().__init__()
        self.settings = settings
        self.state = TimeBankState()
        self.drag_offset: QPoint | None = None
        self.click_through = False
        self.setWindowTitle("Time Bank Timer")
        self.setWindowIcon(QIcon(str(asset_path("time-bank-tracker.svg"))))
        self.setWindowFlags(Qt.WindowType.FramelessWindowHint | Qt.WindowType.WindowStaysOnTopHint | Qt.WindowType.Tool)
        self.setAttribute(Qt.WidgetAttribute.WA_TranslucentBackground)
        self.setObjectName("overlayRoot")
        self.setFixedSize(250, 104)

        self.time_label = QLabel("00:00:00")
        self.time_label.setObjectName("timer")
        controls = QHBoxLayout()
        for label, action in (("▶", "work"), ("■", "stop"), ("▶", "play")):
            button = QPushButton(label)
            button.setObjectName(action)
            button.setAccessibleName(action.capitalize())
            button.setToolTip(action.capitalize())
            button.clicked.connect(lambda _checked=False, value=action: self.action_requested.emit(value))
            controls.addWidget(button)
        layout = QVBoxLayout(self)
        layout.setContentsMargins(8, 6, 8, 6)
        layout.addWidget(self.time_label, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addLayout(controls)

        self.setStyleSheet("""
            QWidget#overlayRoot { background: transparent; border: 0; }
            QLabel { background: transparent; border: 0; }
            QLabel#timer { font: 36px 'Consolas'; }
            QPushButton { background: transparent; border: 0; border-radius: 14px; padding: 5px 12px; font: 15px 'Consolas'; }
            QPushButton#work { color: #a0c3ec; }
            QPushButton#stop { color: #ffffff; }
            QPushButton#play { color: #ff6b62; }
            QPushButton:hover { background: rgba(255, 255, 255, 28); }
            QPushButton:pressed { background: rgba(255, 255, 255, 55); }
        """)
        position = settings.value("overlay/position")
        if isinstance(position, QPoint):
            self.move(position)
        self.timer = QTimer(self)
        self.timer.timeout.connect(self._tick)
        self.timer.start(16)

    def set_state(self, state: TimeBankState) -> None:
        self.state = state
        self._tick()

    def _tick(self) -> None:
        mode = self.state.mode
        time_display = str(self.settings.value("overlay/time_display", "activity"))
        seconds = self.state.live_balance() if time_display == "balance" else self.state.live_activity()
        self.time_label.setText(format_duration(seconds, signed=time_display == "balance"))
        display_mode = mode if mode in {"working", "playing"} else self.state.activity_mode
        work_color = str(self.settings.value("overlay/work_color", "#a0c3ec"))
        play_color = str(self.settings.value("overlay/play_color", "#ff6b62"))
        color = work_color if display_mode == "working" else play_color if display_mode == "playing" else "#ffffff"
        self.time_label.setStyleSheet(f"color: {color}; border: 0;")
        hovering = self.frameGeometry().contains(QCursor.pos())
        ctrl = self._control_is_pressed()
        should_pass = hovering and not ctrl
        if should_pass != self.click_through:
            self._set_click_through(should_pass)
        opacity = float(self.settings.value("overlay/hover_opacity", 0.22)) if should_pass else 1.0
        self.setWindowOpacity(opacity)

    @staticmethod
    def _control_is_pressed() -> bool:
        # Qt only reliably reports modifiers delivered to this process. The
        # overlay is normally click-through and unfocused, so query Windows'
        # global key state to make Ctrl take effect wherever the cursor entered.
        try:
            return bool(ctypes.windll.user32.GetAsyncKeyState(VK_CONTROL) & 0x8000)
        except AttributeError:
            return bool(QApplication.keyboardModifiers() & Qt.KeyboardModifier.ControlModifier)

    def _set_click_through(self, enabled: bool) -> None:
        self.click_through = enabled
        hwnd = int(self.winId())
        get_style = ctypes.windll.user32.GetWindowLongPtrW
        set_style = ctypes.windll.user32.SetWindowLongPtrW
        style = get_style(hwnd, GWL_EXSTYLE)
        set_style(hwnd, GWL_EXSTYLE, style | WS_EX_TRANSPARENT if enabled else style & ~WS_EX_TRANSPARENT)

    def mousePressEvent(self, event: QMouseEvent) -> None:
        if event.button() == Qt.MouseButton.LeftButton and self._control_is_pressed():
            self.drag_offset = event.globalPosition().toPoint() - self.frameGeometry().topLeft()

    def mouseMoveEvent(self, event: QMouseEvent) -> None:
        if self.drag_offset is not None:
            self.move(event.globalPosition().toPoint() - self.drag_offset)

    def mouseReleaseEvent(self, _event: QMouseEvent) -> None:
        if self.drag_offset is not None:
            self.settings.setValue("overlay/position", self.pos())
            self.drag_offset = None
