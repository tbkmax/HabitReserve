import sys
from pathlib import Path

if __name__ == "__main__" and not __package__:
    pkg_dir = Path(__file__).resolve().parent
    parent_dir = str(pkg_dir.parent)
    if parent_dir not in sys.path:
        sys.path.insert(0, parent_dir)

from PySide6.QtWidgets import QApplication
from PySide6.QtGui import QIcon

from time_bank_tracker.app import TimeBankApplication
from time_bank_tracker.assets import asset_path


def main() -> int:
    application = QApplication(sys.argv)
    application.setApplicationName("Time Bank Tracker")
    application.setOrganizationName("Time Bank")
    application.setWindowIcon(QIcon(str(asset_path("time-bank-tracker.svg"))))
    application.setQuitOnLastWindowClosed(False)
    tracker = TimeBankApplication(application)
    tracker.start()
    return application.exec()


if __name__ == "__main__":
    raise SystemExit(main())
