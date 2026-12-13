[Setup]
#ifdef SignBuild
SignTool=abchrome
SignedUninstaller=yes
#endif
AppId=ABChrome.Desktop
AppName=AB Chrome
AppVersion={#Version}
AppPublisher=maoshultz-droid
AppPublisherURL=https://github.com/maoshultz-droid/ab-chrome-site
DefaultDirName={localappdata}\Programs\AB Chrome
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
DisableProgramGroupPage=yes
WizardStyle=modern
SetupIconFile=abchrome.ico
UninstallDisplayIcon={app}\abchrome-windows.exe
OutputDir=..\bin\windows\dist
OutputBaseFilename=AB-Chrome-v{#Version}-Windows-x64-Setup
Compression=lzma2
SolidCompression=yes
CloseApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Files]
Source: "..\bin\windows\installed\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs

[Icons]
Name: "{userprograms}\AB Chrome"; Filename: "{app}\abchrome-windows.exe"

[Code]
procedure CurUninstallStepChanged(Step: TUninstallStep);
var
  Key, Command: String;
begin
  if Step = usUninstall then begin
    Key := 'Software\Microsoft\Windows\CurrentVersion\Run';
    if RegQueryStringValue(HKCU, Key, 'AB Chrome', Command) then
      if CompareText(Command, ExpandConstant('"{app}\abchrome-windows.exe" -background')) = 0 then
        RegDeleteValue(HKCU, Key, 'AB Chrome');
  end;
end;
