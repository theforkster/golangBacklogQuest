; Random Game Launcher and Backlog Manager installer (Inno Setup 6.1 or newer).
; Build with installer\build.ps1, which builds launcher.exe and passes /DAppVersion=...
#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif
#define AppName "Random Game Launcher and Backlog Manager"

[Setup]
AppId={{6F1C2B7A-5E0D-4B7B-9C55-2F6B0C1D7A41}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher=theforkster
; Per user: no admin prompt. The app only writes under %APPDATA% and HKCU.
PrivilegesRequired=lowest
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
OutputDir=..\dist
OutputBaseFilename=RandomSteamLauncher-Setup
SetupIconFile=..\internal\assets\icon.ico
UninstallDisplayIcon={app}\launcher.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesInstallIn64BitMode=x64compatible
ArchitecturesAllowed=x64compatible
; The app holds this named mutex while running (platform.AlreadyRunning), so Setup
; and Uninstall ask the user to close it instead of failing to replace the exe.
AppMutex=RandomSteamLauncherTray

[Tasks]
Name: "startup"; Description: "Start {#AppName} when I sign in to Windows"; Flags: unchecked

[Files]
; The exe plus licence texts (the Apache/MIT/BSD licences require notices to ship with binaries).
; Never ship a .env (it can hold someone's Steam API key).
Source: "..\launcher.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\NOTICE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\THIRD_PARTY_NOTICES.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\launcher.exe"
Name: "{userstartup}\{#AppName}"; Filename: "{app}\launcher.exe"; Tasks: startup

[Run]
Filename: "{app}\launcher.exe"; Description: "Launch {#AppName} now"; Flags: nowait postinstall skipifsilent

[UninstallRun]
; Removes the per-user notification registration the app wrote (HKCU\...\AppUserModelId\RandomSteamLauncher).
Filename: "{app}\launcher.exe"; Parameters: "--unregister"; RunOnceId: "Unregister"; Flags: runhidden

[Code]
var
  Download: TDownloadWizardPage;

// The embedded window needs the Edge WebView2 runtime. It ships with Windows 11 and
// current Windows 10, and is registered under one of these keys when present.
function WebView2Installed: Boolean;
var
  v: String;
begin
  Result := False;
  if RegQueryStringValue(HKLM, 'SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', v) or
     RegQueryStringValue(HKCU, 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', v) then
    Result := (v <> '') and (v <> '0.0.0.0');
end;

procedure InitializeWizard;
begin
  Download := CreateDownloadPage('Downloading WebView2', 'The backlog window needs Microsoft Edge WebView2.', nil);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  code: Integer;
  exe: String;
begin
  Result := '';
  if WebView2Installed then Exit;
  Download.Clear;
  Download.Add('https://go.microsoft.com/fwlink/p/?LinkId=2124703', 'MicrosoftEdgeWebview2Setup.exe', '');
  Download.Show;
  try
    try
      Download.Download;
      exe := ExpandConstant('{tmp}\MicrosoftEdgeWebview2Setup.exe');
      if not Exec(exe, '/silent /install', '', SW_HIDE, ewWaitUntilTerminated, code) or (code <> 0) then
        MsgBox('WebView2 could not be installed automatically. The tray menu will work, but the backlog window needs it: https://developer.microsoft.com/microsoft-edge/webview2/', mbInformation, MB_OK);
    except
      MsgBox('Could not download WebView2 (' + GetExceptionMessage + '). The tray menu will work, but the backlog window needs it: https://developer.microsoft.com/microsoft-edge/webview2/', mbInformation, MB_OK);
    end;
  finally
    Download.Hide;
  end;
end;

// Saved sign-ins, the Steam API key and browser profiles never outlive the app. Other data
// (backlog, score, custom games) is kept unless the user asks otherwise.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  data: String;
begin
  data := ExpandConstant('{userappdata}\RandomSteamLauncher');
  if CurUninstallStep = usPostUninstall then begin
    DeleteFile(data + '\accounts.bin');
    DeleteFile(data + '\accounts.bin.tmp');
    DelTree(data + '\signin-*', True, True, True);
    DelTree(data + '\webview2', True, True, True);
    DelTree(data + '\window', True, True, True);
  end;
  if (CurUninstallStep = usPostUninstall) and not UninstallSilent then
    if MsgBox('Also delete your saved data (backlog, score, custom games)? Sign-ins have already been removed.' + #13#10 +
              'Choose No to keep it for a future install.', mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
      DelTree(data, True, True, True);
end;
