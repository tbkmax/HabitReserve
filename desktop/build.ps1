$ErrorActionPreference = "Stop"
$DesktopRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location -LiteralPath $DesktopRoot

python -m pip install -e ".[dev]"
python -m pytest
python -m PyInstaller --clean --noconfirm TimeBankTracker.spec

$InnoSetup = Join-Path ${env:ProgramFiles(x86)} "Inno Setup 6\ISCC.exe"
if (Test-Path -LiteralPath $InnoSetup) {
    & $InnoSetup installer.iss
    Write-Host "Built $DesktopRoot\installer\TimeBankTracker-Setup.exe"
} else {
    Write-Host "Built portable app $DesktopRoot\dist\TimeBankTracker.exe"
    Write-Host "Install Inno Setup 6 and run this script again to also build the installer."
}
