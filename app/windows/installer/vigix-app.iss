; Installateur de l'appli Vigix pour Windows (Inno Setup 6).
; Compilé par la release : iscc /DAppVersion=x.y.z /DSourceDir=<build\windows\x64\runner\Release> vigix-app.iss

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\build\windows\x64\runner\Release"
#endif

[Setup]
AppId={{6B1F1E2A-7C3D-4B8E-9F21-5A4C3D2E1F00}
AppName=Vigix
AppVersion={#AppVersion}
AppPublisher=Vigix
AppPublisherURL=https://github.com/xenix13/vigix-releases
DefaultDirName={autopf}\Vigix App
DefaultGroupName=Vigix
DisableProgramGroupPage=yes
; Pour toute la machine par défaut (service informatique) ; l'utilisateur peut choisir « pour moi seul ».
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=.
OutputBaseFilename=vigix-windows-app-setup
SetupIconFile=..\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\vigix-app.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern

[Languages]
Name: "fr"; MessagesFile: "compiler:Languages\French.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "{#SourceDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\Vigix"; Filename: "{app}\vigix-app.exe"; AppUserModelID: "Vigix.App"
Name: "{autodesktop}\Vigix"; Filename: "{app}\vigix-app.exe"; Tasks: desktopicon; AppUserModelID: "Vigix.App"

[Run]
Filename: "{app}\vigix-app.exe"; Description: "{cm:LaunchProgram,Vigix}"; Flags: nowait postinstall skipifsilent
