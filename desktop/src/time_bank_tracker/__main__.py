import sys
from pathlib import Path

if __name__ == "__main__" and not __package__:
    pkg_dir = Path(__file__).resolve().parent
    parent_dir = str(pkg_dir.parent)
    if parent_dir not in sys.path:
        sys.path.insert(0, parent_dir)

from PySide6.QtWidgets import QApplication

from time_bank_tracker.app import TimeBankApplication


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
