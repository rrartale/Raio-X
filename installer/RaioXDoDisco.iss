; Instalador do Raio-X do Disco (Inno Setup 6).
; Gerado pelo build-windows.ps1 -Installer, que passa a versão e os caminhos:
;   ISCC /DAppVersion=3.0.7 /DExeFile=... /DLicenseFile=... /DOutDir=... installer\RaioXDoDisco.iss
;
; Instala só para o usuário atual, em %LOCALAPPDATA%\Programs\Raio-X do Disco,
; sem pedir administrador (como o VS Code e o Discord fazem). Assim a pasta
; aceita gravação e a atualização pelo Sobre continua trocando o executável
; sozinha. Cria atalho no menu Iniciar (e, se marcado, na Área de Trabalho) e
; aparece em Configurações › Aplicativos com desinstalador.

#ifndef AppVersion
  #error Informe a versão: ISCC /DAppVersion=x.y.z
#endif
#ifndef ExeFile
  #define ExeFile "..\build\bin\RaioXDoDisco.exe"
#endif
#ifndef LicenseFile
  #define LicenseFile "..\LICENCA.txt"
#endif
#ifndef OutDir
  #define OutDir "..\build\bin\instalador"
#endif

#define AppName "Raio-X do Disco"
#define AppExe "RaioXDoDisco.exe"
#define AppURL "https://github.com/rrartale/Raio-X"

[Setup]
; Nunca trocar o AppId: é ele que liga uma versão instalada à próxima (e o
; Raio-X o usa para manter a versão em dia no registro, em installer.go).
AppId={{EB8608B2-D419-498F-BCD7-6A0644D0A2B6}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher=rrartale
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}/issues
AppUpdatesURL={#AppURL}/releases
AppCopyright=Copyright (c) 2026 rrartale
VersionInfoVersion={#AppVersion}
VersionInfoProductName={#AppName}
VersionInfoDescription=Instalador do {#AppName}

PrivilegesRequired=lowest
DefaultDirName={autopf}\{#AppName}
DisableProgramGroupPage=yes
DefaultGroupName={#AppName}
UsePreviousAppDir=yes

ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.17763

LicenseFile={#LicenseFile}
SetupIconFile=..\build\windows\icon.ico
UninstallDisplayIcon={app}\{#AppExe}
UninstallDisplayName={#AppName}
WizardStyle=modern
CloseApplications=yes
RestartApplications=no

OutputDir={#OutDir}
OutputBaseFilename=RaioXDoDisco-Setup-{#AppVersion}
Compression=lzma2/ultra64
SolidCompression=yes

[Languages]
Name: "brazilianportuguese"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "{#ExeFile}"; DestDir: "{app}"; DestName: "{#AppExe}"; Flags: ignoreversion
Source: "{#LicenseFile}"; DestDir: "{app}"; DestName: "LICENCA.txt"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"; Comment: "Espaço em disco, programas instalados e limpeza segura"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; Sobras da atualização pelo Sobre, que ficam na pasta do programa. Os dados
; do usuário (%APPDATA%\RaioXDoDisco) ficam, como nos outros programas.
Type: files; Name: "{app}\RaioXDoDisco (vers*.exe"
Type: files; Name: "{app}\RaioXDoDisco-*.novo"
Type: files; Name: "{app}\RaioXDoDisco-*.baixando"
Type: files; Name: "{app}\.raiox-teste-*"
Type: dirifempty; Name: "{app}"
