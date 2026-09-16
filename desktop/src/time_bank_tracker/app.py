from __future__ import annotations

import os
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone

from PySide6.QtCore import QObject, QSettings, Qt, QTimer, Signal
from PySide6.QtGui import QAction, QCloseEvent
from PySide6.QtWidgets import (
    QApplication, QCheckBox, QFormLayout, QHBoxLayout, QLabel, QLineEdit,
    QMainWindow, QMessageBox, QPushButton, QSlider, QSystemTrayIcon, QTabWidget,
    QVBoxLayout, QWidget, QMenu, QStyle,
)

from .api import APIError, TimeBankAPI, TokenPair
from .auth import BrowserLogin, clear_refresh_token, save_refresh_token, saved_refresh_token
from .hotkeys import WindowsHotkeys
from .models import TimeBankState, format_duration
from .overlay import TimerOverlay

STYLE = """
QWidget { background: #0a0a0a; color: #dadbdf; font: 14px 'Segoe UI'; }
QMainWindow, QTabWidget::pane { border: 1px solid #212327; }
QTabBar::tab { padding: 10px 18px; color: #7d8187; }
QTabBar::tab:selected { color: #ffffff; border-bottom: 1px solid #ffffff; }
QPushButton { background: #0a0a0a; color: #ffffff; border: 1px solid #363a3f; border-radius: 17px; padding: 7px 15px; }
QPushButton:hover { border-color: #ffffff; }
QPushButton#primary { background: #ffffff; color: #0a0a0a; border-color: #ffffff; }
QLineEdit { background: #1a1c20; border: 1px solid #212327; border-radius: 8px; padding: 9px; }
QLabel#eyebrow { color: #7d8187; font: 12px 'Consolas'; letter-spacing: 2px; }
QLabel#balance { color: #ffffff; font: 42px 'Consolas'; }
QLabel#activity { font: 25px 'Consolas'; }
"""


class Bridge(QObject):
    succeeded = Signal(object)
    failed = Signal(str, int)


class MainWindow(QMainWindow):
    def __init__(self, owner: "TimeBankApplication"):
        super().__init__()
        self.owner = owner
        self.setWindowTitle("Time Bank Tracker")
        self.resize(620, 440)
        tabs = QTabWidget()
        tabs.addTab(self._home(), "HOME")
        tabs.addTab(self._overlay_settings(), "ON-TOP TIMER")
        tabs.addTab(self._settings(), "SETTINGS")
        self.setCentralWidget(tabs)

    def _home(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        eyebrow = QLabel("TIME BANK / LIVE")
        eyebrow.setObjectName("eyebrow")
        self.balance = QLabel("00:00:00")
        self.balance.setObjectName("balance")
        self.activity = QLabel("IDLE · 00:00:00")
        self.activity.setObjectName("activity")
        controls = QHBoxLayout()
        for label, action in (("Start work", "work"), ("Stop", "stop"), ("Start play", "play")):
            button = QPushButton(label)
            if action == "work": button.setObjectName("primary")
            button.clicked.connect(lambda _checked=False, value=action: self.owner.request_action(value))
            controls.addWidget(button)
        self.status = QLabel("Connect your account to start.")
        self.login_button = QPushButton("Log in with browser")
        self.login_button.clicked.connect(self.owner.browser_login)
        layout.addWidget(eyebrow)
        layout.addStretch()
        layout.addWidget(self.balance, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addWidget(self.activity, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addLayout(controls)
        layout.addWidget(self.status, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addWidget(self.login_button, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addStretch()
        return page

    def _overlay_settings(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        self.overlay_enabled = QCheckBox("Show the always-on-top timer")
        self.overlay_enabled.setChecked(self.owner.settings.value("overlay/enabled", True, bool))
        self.overlay_enabled.toggled.connect(self.owner.set_overlay_visible)
        hint = QLabel("Move the timer by holding Ctrl while dragging. Without Ctrl, hovering makes it click-through.")
        hint.setWordWrap(True)
        opacity = QSlider(Qt.Orientation.Horizontal)
        opacity.setRange(5, 80)
        opacity.setValue(int(float(self.owner.settings.value("overlay/hover_opacity", 0.22)) * 100))
        opacity.valueChanged.connect(lambda value: self.owner.settings.setValue("overlay/hover_opacity", value / 100))
        layout.addWidget(self.overlay_enabled)
        layout.addWidget(hint)
        layout.addWidget(QLabel("Hover opacity"))
        layout.addWidget(opacity)
        layout.addStretch()
        return page

    def _settings(self) -> QWidget:
        page = QWidget()
        layout = QFormLayout(page)
        self.server = QLineEdit(self.owner.api.server_url)
        self.work_shortcut = QLineEdit(str(self.owner.settings.value("hotkeys/work", "Ctrl+Alt+W")))
        self.play_shortcut = QLineEdit(str(self.owner.settings.value("hotkeys/play", "Ctrl+Alt+P")))
        save = QPushButton("Save local settings")
        save.clicked.connect(self._save_settings)
        logout = QPushButton("Log out of this device")
        logout.clicked.connect(self.owner.logout)
        layout.addRow("Server URL", self.server)
        layout.addRow("Work shortcut", self.work_shortcut)
        layout.addRow("Play shortcut", self.play_shortcut)
        layout.addRow(save)
        layout.addRow(logout)
        return page

    def _save_settings(self) -> None:
        try:
            self.owner.update_settings(self.server.text(), self.work_shortcut.text(), self.play_shortcut.text())
            self.status.setText("Settings saved.")
        except ValueError as error:
            QMessageBox.warning(self, "Shortcut unavailable", str(error))

    def render(self, state: TimeBankState) -> None:
        self.balance.setText(format_duration(state.live_balance(), signed=True))
        self.activity.setText(f"{state.mode.upper()} · {format_duration(state.live_activity())}")
        color = "#a0c3ec" if state.mode == "working" else "#ff6b62" if state.mode == "playing" else "#ffffff"
        self.activity.setStyleSheet(f"color: {color};")
        self.status.setText("Synced with Time Bank")
        self.login_button.hide()

    def closeEvent(self, event: QCloseEvent) -> None:
        event.ignore()
        self.hide()


class TimeBankApplication:
    def __init__(self, application: QApplication):
        self.application = application
        self.application.setStyleSheet(STYLE)
        self.settings = QSettings()
        default_url = os.environ.get("TIME_BANK_SERVER_URL", "http://localhost:8080")
        self.api = TimeBankAPI(str(self.settings.value("server/url", default_url)))
        self.state = TimeBankState()
        self.executor = ThreadPoolExecutor(max_workers=2, thread_name_prefix="time-bank")
        self.bridge = Bridge()
        self.bridge.succeeded.connect(self._task_succeeded)
        self.bridge.failed.connect(self._task_failed)
        self.overlay = TimerOverlay(self.settings)
        self.overlay.action_requested.connect(self.request_action)
        self.window = MainWindow(self)
        self.hotkeys = WindowsHotkeys()
        self.hotkeys.activated.connect(self.request_action)
        self.application.installNativeEventFilter(self.hotkeys)
        self.access_expires_at = datetime.min.replace(tzinfo=timezone.utc)
        self.refresh_token = ""
        self.refresh_timer = QTimer()
        self.refresh_timer.timeout.connect(self.refresh_state)
        self.refresh_timer.start(30_000)
        self.display_timer = QTimer()
        self.display_timer.timeout.connect(self._render)
        self.display_timer.start(250)
        self._create_tray()

    def start(self) -> None:
        self.window.show()
        self.set_overlay_visible(self.settings.value("overlay/enabled", True, bool))
        try:
            self.hotkeys.register(str(self.settings.value("hotkeys/work", "Ctrl+Alt+W")), str(self.settings.value("hotkeys/play", "Ctrl+Alt+P")))
        except ValueError as error:
            self.window.status.setText(str(error))
        token = saved_refresh_token()
        if token:
            self.refresh_token = token
            self._submit(lambda: self.api.refresh(token), "tokens")

    def browser_login(self) -> None:
        self.window.status.setText("Complete sign-in in your browser…")
        self._submit(lambda: BrowserLogin(self.api).run(), "tokens")

    def request_action(self, action: str) -> None:
        if not self.api.access_token:
            self.browser_login()
            return
        effective = "stop" if action in {"work", "play"} and self.state.mode == {"work": "working", "play": "playing"}[action] else action
        self._submit(lambda: self.api.action(effective), "state")

    def refresh_state(self) -> None:
        if not self.refresh_token:
            return
        if datetime.now(timezone.utc) >= self.access_expires_at - timedelta(minutes=2):
            self._submit(lambda: self.api.refresh(self.refresh_token), "tokens")
        else:
            self._submit(self.api.state, "state")

    def logout(self) -> None:
        token = self.refresh_token
        if token:
            self.executor.submit(lambda: self.api.logout(token))
        clear_refresh_token()
        self.refresh_token = ""
        self.api.access_token = ""
        self.window.login_button.show()
        self.window.status.setText("Logged out of this device.")

    def update_settings(self, server: str, work: str, play: str) -> None:
        if not server.startswith(("http://", "https://")):
            raise ValueError("Server URL must begin with http:// or https://")
        self.hotkeys.register(work, play)
        self.settings.setValue("server/url", server.rstrip("/"))
        self.settings.setValue("hotkeys/work", work)
        self.settings.setValue("hotkeys/play", play)
        self.api.server_url = server.rstrip("/")

    def set_overlay_visible(self, visible: bool) -> None:
        self.settings.setValue("overlay/enabled", visible)
        self.overlay.setVisible(visible)

    def _submit(self, function, kind: str) -> None:
        future = self.executor.submit(function)
        def completed(result):
            try:
                self.bridge.succeeded.emit((kind, result.result()))
            except APIError as error:
                self.bridge.failed.emit(str(error), error.status)
            except Exception as error:
                self.bridge.failed.emit(str(error), 0)
        future.add_done_callback(completed)

    def _task_succeeded(self, value: tuple[str, object]) -> None:
        kind, result = value
        if kind == "tokens" and isinstance(result, TokenPair):
            self.api.access_token = result.access_token
            self.refresh_token = result.refresh_token
            save_refresh_token(result.refresh_token)
            self.access_expires_at = datetime.now(timezone.utc) + timedelta(seconds=result.expires_in)
            self.refresh_state()
        elif kind == "state" and isinstance(result, TimeBankState):
            if result.version < self.state.version:
                return
            self.state = result
            self.overlay.set_state(result)
            self._render()

    def _task_failed(self, message: str, status: int) -> None:
        if status == 401:
            clear_refresh_token()
            self.refresh_token = ""
            self.api.access_token = ""
            self.window.login_button.show()
        self.window.status.setText(message)

    def _render(self) -> None:
        self.window.render(self.state) if self.api.access_token else None
        self.overlay.set_state(self.state)

    def _create_tray(self) -> None:
        self.tray = QSystemTrayIcon(self.application.style().standardIcon(QStyle.StandardPixmap.SP_ComputerIcon))
        menu = QMenu()
        show = QAction("Open Time Bank Tracker", menu)
        show.triggered.connect(self.window.show)
        quit_action = QAction("Quit", menu)
        quit_action.triggered.connect(self.application.quit)
        menu.addAction(show)
        menu.addAction(quit_action)
        self.tray.setContextMenu(menu)
        self.tray.activated.connect(lambda reason: self.window.show() if reason == QSystemTrayIcon.ActivationReason.Trigger else None)
        self.tray.show()
