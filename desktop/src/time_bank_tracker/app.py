from __future__ import annotations

import os
import threading
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone

from PySide6.QtCore import QObject, QSettings, Qt, QTimer, Signal
from PySide6.QtGui import QAction, QCloseEvent, QColor, QMouseEvent
from PySide6.QtWidgets import (
    QApplication, QCheckBox, QColorDialog, QComboBox, QFormLayout, QFrame, QHBoxLayout,
    QLabel, QLineEdit, QMainWindow, QMessageBox, QPushButton, QSlider, QSystemTrayIcon,
    QTabWidget, QVBoxLayout, QWidget, QMenu, QStackedWidget, QStyle,
)

from .api import APIError, TimeBankAPI, TokenPair
from .auth import BrowserLogin, clear_refresh_token, open_registration, save_refresh_token, saved_refresh_token
from .hotkeys import WindowsHotkeys
from .models import TimeBankState, format_duration
from .overlay import TimerOverlay

STYLE = """
QWidget { background: #0a0a0a; color: #dadbdf; font: 14px 'Segoe UI'; }
QMainWindow, QWidget#windowRoot { border: 1px solid #212327; }
QWidget#titleBar { border: 0; border-bottom: 1px solid #15171a; }
QPushButton#windowControl { min-width: 46px; max-width: 46px; min-height: 34px; max-height: 34px; padding: 0; border: 0; border-radius: 0; color: #aeb0b5; font: 18px 'Segoe UI'; }
QPushButton#windowControl:hover { background: #1a1c20; color: #ffffff; }
QPushButton#closeControl { min-width: 46px; max-width: 46px; min-height: 34px; max-height: 34px; padding: 0; border: 0; border-radius: 0; color: #aeb0b5; font: 20px 'Segoe UI'; }
QPushButton#closeControl:hover { background: #da373c; color: #ffffff; }
QTabWidget::pane { border: 0; border-top: 1px solid #212327; }
QTabBar::tab { padding: 10px 18px; color: #7d8187; }
QTabBar::tab:selected { color: #ffffff; border-bottom: 1px solid #ffffff; }
QPushButton { background: #0a0a0a; color: #ffffff; border: 1px solid #363a3f; border-radius: 17px; padding: 7px 15px; }
QPushButton:hover { border-color: #ffffff; }
QPushButton#primary { background: #ffffff; color: #0a0a0a; border-color: #ffffff; }
QLineEdit { background: #1a1c20; border: 1px solid #212327; border-radius: 8px; padding: 9px; }
QComboBox { background: #1a1c20; border: 1px solid #212327; border-radius: 8px; padding: 7px 10px; }
QLabel#eyebrow { color: #7d8187; font: 12px 'Consolas'; letter-spacing: 2px; }
QWidget#homeCard { background: #191919; border: 1px solid #212327; border-radius: 8px; }
QLabel#metricLabel { color: #7d8187; font: 11px 'Consolas'; letter-spacing: 1px; }
QLabel#balance { color: #ffffff; font: 44px 'Consolas'; }
QLabel#activity { font: 23px 'Consolas'; }
QFrame#divider { background: #2a2c30; border: 0; max-height: 1px; }
QPushButton#workButton { color: #a0c3ec; border-color: rgba(160, 195, 236, 90); }
QPushButton#playButton { color: #ffc285; border-color: rgba(255, 194, 133, 90); }
QPushButton#stopButton { color: #a5a7ac; border-color: #2a2c30; }
QLabel#loginTitle { color: #ffffff; font: 32px 'Segoe UI'; }
"""


class Bridge(QObject):
    succeeded = Signal(object)
    failed = Signal(str, int)
    live_state = Signal(object)


class TitleBar(QWidget):
    def __init__(self, window: "MainWindow"):
        super().__init__()
        self.window = window
        self.drag_offset = None
        self.setObjectName("titleBar")
        self.setFixedHeight(35)
        layout = QHBoxLayout(self)
        layout.setContentsMargins(0, 0, 0, 0)
        layout.setSpacing(0)
        layout.addStretch()
        minimize = QPushButton("\u2014")
        minimize.setObjectName("windowControl")
        minimize.setAccessibleName("Minimize")
        minimize.setToolTip("Minimize")
        minimize.clicked.connect(window.showMinimized)
        close = QPushButton("\u00d7")
        close.setObjectName("closeControl")
        close.setAccessibleName("Close")
        close.setToolTip("Close to system tray")
        close.clicked.connect(window.close)
        layout.addWidget(minimize)
        layout.addWidget(close)

    def mousePressEvent(self, event: QMouseEvent) -> None:
        if event.button() == Qt.MouseButton.LeftButton:
            self.drag_offset = event.globalPosition().toPoint() - self.window.frameGeometry().topLeft()
            event.accept()

    def mouseMoveEvent(self, event: QMouseEvent) -> None:
        if self.drag_offset is not None and event.buttons() & Qt.MouseButton.LeftButton:
            self.window.move(event.globalPosition().toPoint() - self.drag_offset)
            event.accept()

    def mouseReleaseEvent(self, event: QMouseEvent) -> None:
        self.drag_offset = None
        event.accept()


class MainWindow(QMainWindow):
    def __init__(self, owner: "TimeBankApplication"):
        super().__init__()
        self.owner = owner
        self.setWindowTitle("Time Bank Tracker")
        self.setWindowFlag(Qt.WindowType.FramelessWindowHint)
        self.setFixedSize(680, 520)
        self.pages = QStackedWidget()
        self.login_page = self._login()
        self.application_page = self._application()
        self.pages.addWidget(self.login_page)
        self.pages.addWidget(self.application_page)
        root = QWidget()
        root.setObjectName("windowRoot")
        root_layout = QVBoxLayout(root)
        root_layout.setContentsMargins(0, 0, 0, 0)
        root_layout.setSpacing(0)
        root_layout.addWidget(TitleBar(self))
        root_layout.addWidget(self.pages)
        self.setCentralWidget(root)

    def _login(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        eyebrow = QLabel("TIME BANK / DESKTOP")
        eyebrow.setObjectName("eyebrow")
        title = QLabel("Sign in to continue")
        title.setObjectName("loginTitle")
        description = QLabel("Connect your Time Bank account before using the timer, shortcuts, or settings.")
        description.setWordWrap(True)
        description.setAlignment(Qt.AlignmentFlag.AlignCenter)
        self.login_status = QLabel("Use your browser to sign in securely.")
        self.login_status.setWordWrap(True)
        self.login_status.setAlignment(Qt.AlignmentFlag.AlignCenter)
        self.login_button = QPushButton("Log in with browser")
        self.login_button.setObjectName("primary")
        self.login_button.clicked.connect(self.owner.browser_login)
        self.register_button = QPushButton("Create an account")
        self.register_button.clicked.connect(self.owner.open_registration)
        layout.addWidget(eyebrow)
        layout.addStretch()
        layout.addWidget(title, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addWidget(description, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addSpacing(12)
        layout.addWidget(self.login_button, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addWidget(self.register_button, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addWidget(self.login_status, alignment=Qt.AlignmentFlag.AlignCenter)
        layout.addStretch()
        return page

    def _application(self) -> QWidget:
        tabs = QTabWidget()
        tabs.addTab(self._home(), "HOME")
        tabs.addTab(self._overlay_settings(), "ON-TOP TIMER")
        tabs.addTab(self._settings(), "SETTINGS")
        return tabs

    def show_logged_out(self, message: str, busy: bool = False) -> None:
        self.login_status.setText(message)
        self.login_button.setDisabled(busy)
        self.register_button.setDisabled(busy)
        self.pages.setCurrentWidget(self.login_page)

    def show_authenticated(self) -> None:
        self.login_button.setEnabled(True)
        self.register_button.setEnabled(True)
        self.pages.setCurrentWidget(self.application_page)

    def _home(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        layout.setContentsMargins(38, 24, 38, 30)
        layout.setSpacing(14)
        eyebrow = QLabel("TIME BANK / LIVE")
        eyebrow.setObjectName("eyebrow")
        eyebrow.setAlignment(Qt.AlignmentFlag.AlignCenter)
        card = QWidget()
        card.setObjectName("homeCard")
        card_layout = QVBoxLayout(card)
        card_layout.setContentsMargins(34, 24, 34, 24)
        card_layout.setSpacing(10)
        balance_label = QLabel("AVAILABLE BALANCE")
        balance_label.setObjectName("metricLabel")
        balance_label.setAlignment(Qt.AlignmentFlag.AlignCenter)
        self.balance = QLabel("00:00:00")
        self.balance.setObjectName("balance")
        self.balance.setAlignment(Qt.AlignmentFlag.AlignCenter)
        activity_label = QLabel("CURRENT ACTIVITY")
        activity_label.setObjectName("metricLabel")
        activity_label.setAlignment(Qt.AlignmentFlag.AlignCenter)
        self.activity = QLabel("00:00:00")
        self.activity.setObjectName("activity")
        self.activity.setAlignment(Qt.AlignmentFlag.AlignCenter)
        divider = QFrame()
        divider.setObjectName("divider")
        divider.setFrameShape(QFrame.Shape.HLine)
        controls = QHBoxLayout()
        controls.setSpacing(10)
        for label, action in (("Start work", "work"), ("Stop", "stop"), ("Start play", "play")):
            button = QPushButton(label)
            button.setObjectName(f"{action}Button")
            button.clicked.connect(lambda _checked=False, value=action: self.owner.request_action(value))
            controls.addWidget(button)
        self.status = QLabel("Loading your Time Bank…")
        self.status.setAlignment(Qt.AlignmentFlag.AlignCenter)
        self.status.setStyleSheet("color: #7d8187; font-size: 12px;")
        card_layout.addWidget(balance_label)
        card_layout.addWidget(self.balance)
        card_layout.addSpacing(4)
        card_layout.addWidget(activity_label)
        card_layout.addWidget(self.activity)
        card_layout.addSpacing(4)
        card_layout.addWidget(divider)
        card_layout.addSpacing(4)
        card_layout.addLayout(controls)
        layout.addWidget(eyebrow)
        layout.addWidget(card)
        layout.addWidget(self.status)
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
        timer_display = QComboBox()
        timer_display.addItem("Current activity time", "activity")
        timer_display.addItem("Total Time Bank balance", "balance")
        selected_display = str(self.owner.settings.value("overlay/time_display", "activity"))
        timer_display.setCurrentIndex(max(0, timer_display.findData(selected_display)))
        timer_display.currentIndexChanged.connect(
            lambda _index: self.owner.settings.setValue("overlay/time_display", timer_display.currentData())
        )
        work_color = QPushButton(str(self.owner.settings.value("overlay/work_color", "#a0c3ec")))
        play_color = QPushButton(str(self.owner.settings.value("overlay/play_color", "#ff6b62")))
        work_color.clicked.connect(lambda: self._choose_overlay_color("work", work_color))
        play_color.clicked.connect(lambda: self._choose_overlay_color("play", play_color))
        layout.addWidget(self.overlay_enabled)
        layout.addWidget(hint)
        layout.addWidget(QLabel("Hover opacity"))
        layout.addWidget(opacity)
        layout.addWidget(QLabel("Timer displays"))
        layout.addWidget(timer_display)
        layout.addWidget(QLabel("Work timer color"))
        layout.addWidget(work_color)
        layout.addWidget(QLabel("Play timer color"))
        layout.addWidget(play_color)
        layout.addStretch()
        return page

    def _choose_overlay_color(self, mode: str, button: QPushButton) -> None:
        default = "#a0c3ec" if mode == "work" else "#ff6b62"
        current = QColor(str(self.owner.settings.value(f"overlay/{mode}_color", default)))
        color = QColorDialog.getColor(current, self, f"Choose {mode} timer color")
        if color.isValid():
            value = color.name()
            self.owner.settings.setValue(f"overlay/{mode}_color", value)
            button.setText(value)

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
        activity_mode = state.mode if state.mode in {"working", "playing"} else state.activity_mode
        self.activity.setText(format_duration(state.live_activity()))
        color = "#a0c3ec" if activity_mode == "working" else "#ffc285" if activity_mode == "playing" else "#ffffff"
        self.activity.setStyleSheet(f"color: {color};")
        self.status.setText("Synced with Time Bank")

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
        self.bridge.live_state.connect(self._accept_state)
        self.live_stop = threading.Event()
        self.live_thread: threading.Thread | None = None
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
        self.overlay.hide()
        token = saved_refresh_token()
        if token:
            self.refresh_token = token
            self.window.show_logged_out("Restoring your session…", busy=True)
            self._submit(lambda: self.api.refresh(token), "tokens")
        else:
            self.window.show_logged_out("Use your browser to sign in securely.")

    def browser_login(self) -> None:
        self.window.show_logged_out("Complete sign-in in your browser…", busy=True)
        self._submit(lambda: BrowserLogin(self.api).run(), "tokens")

    def open_registration(self) -> None:
        open_registration(self.api)
        self.window.show_logged_out("Create your account in the browser, then return here to log in.")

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
        self.live_stop.set()
        token = self.refresh_token
        if token:
            self.executor.submit(lambda: self.api.logout(token))
        clear_refresh_token()
        self.refresh_token = ""
        self.api.access_token = ""
        self.hotkeys.clear()
        self.state = TimeBankState()
        self.overlay.set_state(self.state)
        self.overlay.hide()
        self.window.show_logged_out("Logged out of this device.")

    def update_settings(self, server: str, work: str, play: str) -> None:
        if not server.startswith(("http://", "https://")):
            raise ValueError("Server URL must begin with http:// or https://")
        self.hotkeys.register(work, play)
        self.settings.setValue("server/url", server.rstrip("/"))
        self.settings.setValue("hotkeys/work", work)
        self.settings.setValue("hotkeys/play", play)
        self.api.server_url = server.rstrip("/")
        if self.api.access_token:
            self._start_live_updates()

    def set_overlay_visible(self, visible: bool) -> None:
        self.settings.setValue("overlay/enabled", visible)
        self.overlay.setVisible(visible and bool(self.api.access_token))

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
            self._start_live_updates()
            self.window.show_authenticated()
            try:
                self.hotkeys.register(
                    str(self.settings.value("hotkeys/work", "Ctrl+Alt+W")),
                    str(self.settings.value("hotkeys/play", "Ctrl+Alt+P")),
                )
            except ValueError as error:
                self.window.status.setText(str(error))
            self.set_overlay_visible(self.settings.value("overlay/enabled", True, bool))
            self.refresh_state()
        elif kind == "state" and isinstance(result, TimeBankState):
            self._accept_state(result)

    def _accept_state(self, state: TimeBankState) -> None:
        if state.version < self.state.version:
            return
        self.state = state
        self.overlay.set_state(state)
        self._render()

    def _start_live_updates(self) -> None:
        self.live_stop.set()
        self.live_stop = threading.Event()
        stop = self.live_stop

        def listen() -> None:
            while not stop.is_set() and self.api.access_token:
                try:
                    for state in self.api.events(stop):
                        self.bridge.live_state.emit(state)
                except APIError as error:
                    if error.status == 401:
                        return
                stop.wait(2)

        self.live_thread = threading.Thread(target=listen, name="time-bank-live", daemon=True)
        self.live_thread.start()

    def _task_failed(self, message: str, status: int) -> None:
        if status == 401:
            clear_refresh_token()
            self.refresh_token = ""
            self.api.access_token = ""
            self.hotkeys.clear()
            self.overlay.hide()
            self.window.show_logged_out("Your session ended. Log in again to continue.")
            return
        if self.api.access_token:
            self.window.status.setText(message)
        else:
            self.window.show_logged_out(message)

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
