param(
    [string]$ServerUrl = "",
    [string]$Version = "",
    [switch]$Release,
    [string]$SigningCertificateThumbprint = "",
    [string]$TimestampUrl = "http://timestamp.digicert.com",
    [switch]$AllowUnsigned
)

$ErrorActionPreference = "Stop"
$DesktopRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$StartingLocation = (Get-Location).Path

try {
Set-Location -LiteralPath $DesktopRoot

function Assert-LastCommandSucceeded {
    param([string]$Description)
    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

function Invoke-CodeSign {
    param([string]$Path)
    & signtool.exe sign /sha1 $SigningCertificateThumbprint /fd SHA256 /tr $TimestampUrl /td SHA256 $Path
    Assert-LastCommandSucceeded "Signing $Path"
}

$VirtualEnvironmentPython = Join-Path $DesktopRoot ".venv\Scripts\python.exe"
if (-not (Test-Path -LiteralPath $VirtualEnvironmentPython)) {
    $PythonCommand = Get-Command python.exe -ErrorAction SilentlyContinue
    $PythonArguments = @()
    if ($null -eq $PythonCommand) {
        $PythonCommand = Get-Command py.exe -ErrorAction SilentlyContinue
        $PythonArguments = @("-3.12")
    }
    if ($null -eq $PythonCommand) {
        throw "Python 3.12 or newer is required. Install it before building the desktop client."
    }
    & $PythonCommand.Source @PythonArguments -m venv (Join-Path $DesktopRoot ".venv")
    Assert-LastCommandSucceeded "Creating the desktop Python virtual environment"
}
$Python = $VirtualEnvironmentPython
& $Python -c "import sys; raise SystemExit(0 if sys.version_info >= (3, 12) else 1)"
if ($LASTEXITCODE -ne 0) {
    throw "The desktop virtual environment must use Python 3.12 or newer. Delete desktop/.venv and run the build again after installing a supported Python."
}

if ($Release -and [string]::IsNullOrWhiteSpace($ServerUrl)) {
    throw "A release build requires -ServerUrl https://your-production-domain."
}
if ($Release -and [string]::IsNullOrWhiteSpace($Version)) {
    throw "A release build requires -Version, for example 1.0.0."
}
if (-not [string]::IsNullOrWhiteSpace($Version) -and $Version -notmatch '^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$') {
    throw "Version must be a semantic version such as 1.0.0 or 1.0.0-rc.1."
}

if ([string]::IsNullOrWhiteSpace($ServerUrl)) {
    $ServerUrl = "https://localhost"
}
$ParsedServerUrl = $null
if (-not [Uri]::TryCreate($ServerUrl, [UriKind]::Absolute, [ref]$ParsedServerUrl) -or
    $ParsedServerUrl.Scheme -ne "https" -or
    [string]::IsNullOrWhiteSpace($ParsedServerUrl.Host) -or
    -not [string]::IsNullOrEmpty($ParsedServerUrl.UserInfo) -or
    -not [string]::IsNullOrEmpty($ParsedServerUrl.Query) -or
    -not [string]::IsNullOrEmpty($ParsedServerUrl.Fragment) -or
    $ParsedServerUrl.AbsolutePath -ne "/") {
    throw "ServerUrl must be an HTTPS origin only, for example https://time.example.com."
}
$ServerUrl = $ParsedServerUrl.GetLeftPart([UriPartial]::Authority)
if ($Release -and $ParsedServerUrl.Host -in @("localhost", "127.0.0.1", "::1")) {
    throw "A release build cannot use a localhost server URL."
}

if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = "0.1.0"
}
if ($Release -and -not $AllowUnsigned) {
    $SigningCertificateThumbprint = $SigningCertificateThumbprint -replace '\s', ''
    if ([string]::IsNullOrWhiteSpace($SigningCertificateThumbprint)) {
        throw "A production release requires -SigningCertificateThumbprint. Use -AllowUnsigned only for a private test build."
    }
    if ($SigningCertificateThumbprint -notmatch '^[0-9A-Fa-f]{40}$') {
        throw "SigningCertificateThumbprint must be the certificate's 40-character SHA-1 thumbprint."
    }
    if (-not (Get-Command signtool.exe -ErrorAction SilentlyContinue)) {
        throw "signtool.exe was not found. Install the Windows SDK and run from a shell where SignTool is on PATH."
    }
}

$BuildConfigDirectory = Join-Path ([IO.Path]::GetTempPath()) ("time-bank-build-" + [Guid]::NewGuid().ToString("N"))
$BuildConfigPath = Join-Path $BuildConfigDirectory "_time_bank_build.json"
$PreviousBuildConfig = $env:TIME_BANK_BUILD_CONFIG

try {
    New-Item -ItemType Directory -Path $BuildConfigDirectory | Out-Null
    $BuildConfigJson = @{
        server_url = $ServerUrl
        version = $Version
        release = [bool]$Release
    } | ConvertTo-Json
    [IO.File]::WriteAllText($BuildConfigPath, $BuildConfigJson, [Text.UTF8Encoding]::new($false))
    $env:TIME_BANK_BUILD_CONFIG = $BuildConfigPath

    & $Python -m pip install -e ".[dev]"
    Assert-LastCommandSucceeded "Installing desktop build dependencies"
    & $Python -m pytest
    Assert-LastCommandSucceeded "Desktop tests"
    & $Python -m PyInstaller --clean --noconfirm TimeBankTracker.spec
    Assert-LastCommandSucceeded "PyInstaller"

    $PortableSource = Join-Path $DesktopRoot "dist\TimeBankTracker.exe"
    if ($Release -and -not $AllowUnsigned) {
        Invoke-CodeSign $PortableSource
    }

    $InnoSetup = Join-Path ${env:ProgramFiles(x86)} "Inno Setup 6\ISCC.exe"
    if ($Release -and -not (Test-Path -LiteralPath $InnoSetup)) {
        throw "Inno Setup 6 is required for a release build."
    }
    if (Test-Path -LiteralPath $InnoSetup) {
        & $InnoSetup "/DAppVersion=$Version" "/DOutputBaseFilename=TimeBankTracker-Setup-$Version" installer.iss
        Assert-LastCommandSucceeded "Inno Setup"
    }

    if ($Release) {
        $ArtifactDirectory = Join-Path $DesktopRoot "installer"
        New-Item -ItemType Directory -Path $ArtifactDirectory -Force | Out-Null
        $PortableArtifact = Join-Path $ArtifactDirectory "TimeBankTracker-$Version.exe"
        Copy-Item -LiteralPath $PortableSource -Destination $PortableArtifact -Force
        $InstallerArtifact = Join-Path $ArtifactDirectory "TimeBankTracker-Setup-$Version.exe"
        if (-not (Test-Path -LiteralPath $InstallerArtifact)) {
            throw "The expected installer was not created: $InstallerArtifact"
        }

        if (-not $AllowUnsigned) {
            Invoke-CodeSign $InstallerArtifact
        }

        $ChecksumPath = Join-Path $ArtifactDirectory "SHA256SUMS-$Version.txt"
        @($PortableArtifact, $InstallerArtifact) | ForEach-Object {
            $Hash = Get-FileHash -LiteralPath $_ -Algorithm SHA256
            "$($Hash.Hash.ToLowerInvariant())  $([IO.Path]::GetFileName($_))"
        } | Set-Content -LiteralPath $ChecksumPath -Encoding ASCII

        Write-Host "Built release artifacts in $ArtifactDirectory"
        Write-Host "Embedded server origin: $ServerUrl"
        if ($AllowUnsigned) {
            Write-Warning "These artifacts are unsigned private test builds and must not be published."
        }
    } elseif (Test-Path -LiteralPath $InnoSetup) {
        Write-Host "Built $DesktopRoot\installer\TimeBankTracker-Setup-$Version.exe"
    } else {
        Write-Host "Built portable app $PortableSource"
        Write-Host "Install Inno Setup 6 and run this script again to also build the installer."
    }
} finally {
    $env:TIME_BANK_BUILD_CONFIG = $PreviousBuildConfig
    if (Test-Path -LiteralPath $BuildConfigDirectory) {
        Remove-Item -LiteralPath $BuildConfigDirectory -Recurse -Force
    }
}
} finally {
    Set-Location -LiteralPath $StartingLocation
}
