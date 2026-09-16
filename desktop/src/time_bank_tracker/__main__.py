import sys

from PySide6.QtWidgets import QApplication

from .app import TimeBankApplication


def main() -> int:
    application = QApplication(sys.argv)
    application.setApplicationName("Time Bank Tracker")
    application.setOrganizationName("Time Bank")
    application.setQuitOnLastWindowClosed(False)
    tracker = TimeBankApplication(application)
    tracker.start()
    return application.exec()


if __name__ == "__main__":
    raise SystemExit(main())
