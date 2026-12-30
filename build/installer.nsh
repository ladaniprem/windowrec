; NSIS include for electron-builder (nsis.include).
;
; 1. Provides the `windowrec` command on the command line: a small .cmd shim in the
;    per-user WindowsApps folder (already on PATH on Windows 10/11) — the same place the
;    Store package's execution alias lives. It makes `windowrec bar hide`, `windowrec bar
;    show` and the rest of the CLI usable from cmd, PowerShell and scripts right after the
;    app is installed.
;
; 2. Registers the `windowrec://` URL protocol in the user's registry, which the browser
;    extension's "Open in WindowRec" button hands a recording over through:
;      windowrec://import?path=<encoded file>  → editor imports that file
;      windowrec://mcp                         → editor opens its AI / MCP settings

!macro customInstall
  CreateDirectory "$LOCALAPPDATA\Microsoft\WindowsApps"
  FileOpen $0 "$LOCALAPPDATA\Microsoft\WindowsApps\windowrec.cmd" w
  FileWrite $0 "@echo off$\r$\n"
  FileWrite $0 '$\"$INSTDIR\WindowRec.exe$\" %*$\r$\n'
  FileClose $0

  WriteRegStr HKCU "Software\Classes\windowrec" "" "URL:WindowRec Protocol"
  WriteRegStr HKCU "Software\Classes\windowrec" "URL Protocol" ""
  WriteRegStr HKCU "Software\Classes\windowrec\shell\open\command" "" '$\"$INSTDIR\WindowRec.exe$\" $\"%1$\"'
!macroend

!macro customUnInstall
  Delete "$LOCALAPPDATA\Microsoft\WindowsApps\windowrec.cmd"
  DeleteRegKey HKCU "Software\Classes\windowrec"
!macroend
