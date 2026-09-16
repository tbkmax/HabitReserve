# Build from the desktop directory with: pyinstaller TimeBankTracker.spec
from PyInstaller.utils.hooks import collect_submodules

hiddenimports = collect_submodules("keyring.backends")

a = Analysis(
    ["src/time_bank_tracker/__main__.py"],
    pathex=["src"],
    hiddenimports=hiddenimports,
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
    target_arch="x86_64",
)
