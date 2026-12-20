; Inno Setup script for DuckLens Windows Installer
; Build with: ISCC.exe /DAppVersion=0.4.0 /DBinaryPath=dist\ducklens.exe packaging\desktop\ducklens.iss

#ifndef AppVersion
  #define AppVersion "__VERSION__"
#endif

#ifndef BinaryPath
  #define BinaryPath "..\..\dist\ducklens.exe"
#endif

#define AppName "DuckLens"
#define AppPublisher "AppSysLab"
#define AppURL "https://github.com/appsyslab/ducklens"
#define AppExeName "ducklens.exe"

[Setup]
AppId={{8F3B6D8E-4A2C-4E1B-9F7A-2D5C8E1A4B60}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
ChangesAssociations=yes
OutputDir=..\..\dist
OutputBaseFilename=DuckLens-{#AppVersion}-windows-amd64-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
PrivilegesRequiredOverridesAllowed=dialog

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked
Name: "addtopath"; Description: "Add DuckLens to PATH"; GroupDescription: "System Integration:"

[Files]
Source: "{#BinaryPath}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExeName}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExeName}"; Tasks: desktopicon

[Registry]
; File associations (.parquet, .csv, .json, .ndjson, .xlsx, .duckdb, .sqlite)
Root: HKA; Subkey: "Software\Classes\.parquet\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.parquet"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.parquet"; ValueType: string; ValueName: ""; ValueData: "Apache Parquet File"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.parquet\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

Root: HKA; Subkey: "Software\Classes\.csv\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.csv"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.csv"; ValueType: string; ValueName: ""; ValueData: "CSV File"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.csv\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

Root: HKA; Subkey: "Software\Classes\.json\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.json"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.json"; ValueType: string; ValueName: ""; ValueData: "JSON File"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.json\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

Root: HKA; Subkey: "Software\Classes\.ndjson\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.ndjson"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.ndjson"; ValueType: string; ValueName: ""; ValueData: "Newline-Delimited JSON File"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.ndjson\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

Root: HKA; Subkey: "Software\Classes\.xlsx\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.xlsx"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.xlsx"; ValueType: string; ValueName: ""; ValueData: "Microsoft Excel Workbook"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.xlsx\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

Root: HKA; Subkey: "Software\Classes\.duckdb\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.duckdb"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.duckdb"; ValueType: string; ValueName: ""; ValueData: "DuckDB Database"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.duckdb\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

Root: HKA; Subkey: "Software\Classes\.sqlite\OpenWithProgids"; ValueType: string; ValueName: "DuckLens.sqlite"; ValueData: ""; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\DuckLens.sqlite"; ValueType: string; ValueName: ""; ValueData: "SQLite Database"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\DuckLens.sqlite\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\{#AppExeName}"" open ""%1"""

[Run]
Filename: "{app}\{#AppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent
