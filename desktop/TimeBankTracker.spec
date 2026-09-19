# Build from the desktop directory with: pyinstaller TimeBankTracker.spec
from PyInstaller.utils.hooks import collect_submodules

hiddenimports = collect_submodules("keyring.backends")

a = Analysis(
    ["src/time_bank_tracker/__main__.py"],
    pathex=["src"],
    hiddenimports=hiddenimports,
    datas=[("assets/icons/time-bank-tracker.svg", "assets/icons")],
)
pyz = PYZ(a.pure)
exe = EXE(
    pyz,
    a.scripts,
    a.binaries,
    a.datas,
    [],
    name="TimeBankTracker",
    console=False,
    onefile=True,
    icon="assets/icons/time-bank-tracker.ico",
    target_arch="x86_64",
)
