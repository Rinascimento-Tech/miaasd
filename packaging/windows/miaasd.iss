; MiaASD Windows One-Click Installer (Inno Setup)
[Setup]
AppName=MiaASD
AppVersion=1.0.0
AppPublisher=MiaASD Open Source
DefaultDirName={localappdata}\MiaASD
DefaultGroupName=MiaASD
UninstallDisplayIcon={app}\miaasd.exe
Compression=lzma2
SolidCompression=yes
PrivilegesRequired=lowest
OutputDir=..\..\dist
OutputBaseFilename=MiaASD-Setup-Windows-x64

[Languages]
Name: "italian"; MessagesFile: "compiler:Languages\Italian.isl"

[Tasks]
Name: "desktopicon"; Description: "Crea un collegamento sul Desktop"; GroupDescription: "Collegamenti:"
Name: "autostart"; Description: "Avvia MiaASD automaticamente all'accesso di Windows"; GroupDescription: "Avvio:"

[Files]
Source: "..\..\dist\miaasd-windows-amd64.exe"; DestDir: "{app}"; DestName: "miaasd.exe"; Flags: ignoreversion

[Icons]
Name: "{group}\MiaASD"; Filename: "{app}\miaasd.exe"
Name: "{autodesktop}\MiaASD"; Filename: "{app}\miaasd.exe"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "MiaASD"; ValueData: """{app}\miaasd.exe"""; Flags: uninsdeletevalue; Tasks: autostart

[Run]
Filename: "{app}\miaasd.exe"; Description: "Avvia MiaASD ora"; Flags: nowait postinstall skipifsilent
