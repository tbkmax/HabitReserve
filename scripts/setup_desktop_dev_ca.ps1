[CmdletBinding()]
param(
    [string]$RemoteHost = "",
    [string]$RemoteProjectPath = "~/projects/go_server_template",
    [switch]$Trust,
    [switch]$Untrust,
    [switch]$CheckOnly
)

$ErrorActionPreference = "Stop"
$RepositoryRoot = Split-Path -Parent $PSScriptRoot
$DestinationDirectory = Join-Path $RepositoryRoot "deploy\nginx\certs"
$Destination = Join-Path $DestinationDirectory "dev-ca.crt"

function Find-OpenSshExecutable {
    param([Parameter(Mandatory = $true)][string]$Name)

    $Command = Get-Command "$Name.exe" -CommandType Application -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if ($null -ne $Command) {
        return $Command.Source
    }

    $Candidates = @(
        (Join-Path $env:WINDIR "System32\OpenSSH\$Name.exe"),
        (Join-Path $env:WINDIR "Sysnative\OpenSSH\$Name.exe"),
        (Join-Path $env:ProgramFiles "Git\usr\bin\$Name.exe")
    )
    foreach ($Candidate in $Candidates) {
        if (Test-Path -LiteralPath $Candidate -PathType Leaf) {
            return $Candidate
        }
    }
    return $null
}

$SshExecutable = Find-OpenSshExecutable "ssh"
$ScpExecutable = Find-OpenSshExecutable "scp"
if ($CheckOnly) {
    if ($null -eq $SshExecutable -or $null -eq $ScpExecutable) {
        throw "OpenSSH tools were not found. Install Windows OpenSSH Client or Git for Windows."
    }
    Write-Host "ssh: $SshExecutable"
    Write-Host "scp: $ScpExecutable"
    return
}

if ($Trust -and $Untrust) {
    throw "Choose either -Trust or -Untrust, not both."
}
if ($Untrust) {
    if (-not (Test-Path -LiteralPath $Destination)) {
        throw "The local development CA was not found: $Destination"
    }
    $LocalCertificate = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new($Destination)
    $TrustedCertificatePath = "Cert:\CurrentUser\Root\$($LocalCertificate.Thumbprint)"
    if (Test-Path -LiteralPath $TrustedCertificatePath) {
        Remove-Item -LiteralPath $TrustedCertificatePath
        Write-Host "Removed the development CA from the current Windows user's Trusted Root store."
    } else {
        Write-Host "This development CA is not trusted in the current Windows user's Root store."
    }
    return
}

if ([string]::IsNullOrWhiteSpace($RemoteHost)) {
    throw "RemoteHost is required, for example user@server1."
}
if ($RemoteHost -notmatch '^[A-Za-z0-9._@-]+$') {
    throw "RemoteHost may contain only a user, hostname, dots, underscores, @, and hyphens."
}
if ($RemoteProjectPath -notmatch '^[A-Za-z0-9_./~-]+$') {
    throw "RemoteProjectPath contains unsupported characters."
}
if ($null -eq $SshExecutable -or $null -eq $ScpExecutable) {
    throw "OpenSSH tools were not found. Install Windows OpenSSH Client from Settings > Optional features, or run as Administrator: Add-WindowsCapability -Online -Name OpenSSH.Client~~~~0.0.1.0"
}

$RemoteCertificatePath = "$($RemoteProjectPath.TrimEnd('/'))/deploy/nginx/certs/dev-ca.crt"
$TemporaryDirectory = Join-Path ([IO.Path]::GetTempPath()) ("time-bank-ca-" + [Guid]::NewGuid().ToString("N"))
$TemporaryCertificate = Join-Path $TemporaryDirectory "dev-ca.crt"

try {
    New-Item -ItemType Directory -Path $TemporaryDirectory | Out-Null
    New-Item -ItemType Directory -Path $DestinationDirectory -Force | Out-Null

    Write-Host "Copying the public development CA from $RemoteHost."
    & $ScpExecutable "$RemoteHost`:$RemoteCertificatePath" $TemporaryCertificate
    if ($LASTEXITCODE -ne 0) {
        throw "SCP failed. Confirm the SSH host, project path, and VM certificate exist."
    }

    $RemoteHashOutput = & $SshExecutable $RemoteHost "sha256sum -- $RemoteCertificatePath"
    if ($LASTEXITCODE -ne 0) {
        throw "Could not calculate the VM certificate hash."
    }
    $RemoteHash = (($RemoteHashOutput | Select-Object -First 1) -split '\s+')[0].ToLowerInvariant()
    $LocalHash = (Get-FileHash -LiteralPath $TemporaryCertificate -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($RemoteHash -notmatch '^[0-9a-f]{64}$' -or $RemoteHash -ne $LocalHash) {
        throw "The copied certificate hash does not match the VM certificate hash."
    }

    $Certificate = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new($TemporaryCertificate)
    $BasicConstraints = $Certificate.Extensions | Where-Object {
        $_ -is [System.Security.Cryptography.X509Certificates.X509BasicConstraintsExtension]
    } | Select-Object -First 1
    if ($null -eq $BasicConstraints -or -not $BasicConstraints.CertificateAuthority) {
        throw "The downloaded file is not a CA certificate."
    }

    Copy-Item -LiteralPath $TemporaryCertificate -Destination $Destination -Force
    Write-Host "Saved public development CA: $Destination"
    Write-Host "SHA256: $LocalHash"
    Write-Host "Subject: $($Certificate.Subject)"

    if ($Trust) {
        Import-Certificate -FilePath $Destination -CertStoreLocation "Cert:\CurrentUser\Root" | Out-Null
        Write-Host "Trusted the development CA for the current Windows user."
        Write-Warning "Remove this development CA from the Current User Trusted Root store when this environment is retired."
    } else {
        Write-Host "The CA is stored in the server checkout. The separate desktop checkout uses the current-user trust store or HABITRESERVE_TLS_CA_FILE."
        Write-Host "Run the trust target only if this is your VM and you also want Edge/Chrome to trust it."
    }
} finally {
    if (Test-Path -LiteralPath $TemporaryDirectory) {
        Remove-Item -LiteralPath $TemporaryDirectory -Recurse -Force
    }
}
