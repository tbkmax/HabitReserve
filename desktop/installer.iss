#define AppName "Time Bank Tracker"
#ifndef AppVersion
#define AppVersion "0.1.0"
#endif
#ifndef OutputBaseFilename
#define OutputBaseFilename "TimeBankTracker-Setup"
#endif
#define AppExeName "TimeBankTracker.exe"

[Setup]
AppId={{86C3927A-54B9-4ED9-AF41-C06F51DD5997}
AppName={#AppName}
AppVersion={#AppVersion}
DefaultDirName={localappdata}\Programs\TimeBankTracker
DefaultGroupName={#AppName}
OutputDir=installer
OutputBaseFilename={#OutputBaseFilename}
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
UninstallDisplayIcon={app}\{#AppExeName}

[Files]
Source: "dist\{#AppExeName}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExeName}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional shortcuts:"

[Run]
Filename: "{app}\{#AppExeName}"; Description: "Launch {#AppName}"; Flags: nowait postinstall skipifsilent
