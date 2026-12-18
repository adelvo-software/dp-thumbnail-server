; DP Thumbnail Server — per-user NSIS installer (v1.2.0)
;
; Built by build-release.sh on macOS. All paths are passed as ABSOLUTE
; forward-slash paths (relative backslash paths made makensis pack a stale
; exe in other Adelvo projects):
;   -DVERSION=1.2.0 -DARCH=amd64|arm64 -DBIN=/abs/dp-thumbnail-server-amd64.exe
;   -DOUTFILE=/abs/Setup.exe -DICON=/abs/icon.ico -DDOCDIR=/abs/repo
;   -DSIGNSCRIPT=/abs/sign-one.sh  (signs the uninstaller while it is built)
;
; No admin rights: installs to %LOCALAPPDATA%\Programs\DP Thumbnail Server,
; Start menu shortcut, Apps & features entry and autostart in HKCU.

Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "FileFunc.nsh"
!include "StrFunc.nsh"
${UnStrStr}

!define APPNAME     "DP Thumbnail Server"
!define EXENAME     "dp-thumbnail-server.exe"
!define PUBLISHER   "Adelvo"
!define URL         "https://github.com/adelvo-software/dp-thumbnail-server"
!define UNINSTKEY   "Software\Microsoft\Windows\CurrentVersion\Uninstall\DPThumbnailServer"
!define APPKEY      "Software\Adelvo\DP Thumbnail Server"
!define RUNKEY      "Software\Microsoft\Windows\CurrentVersion\Run"
!define RUNVALUE    "DP Thumbnail Server"

Name "${APPNAME}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APPNAME}"
InstallDirRegKey HKCU "${APPKEY}" "InstallDir"
BrandingText "${PUBLISHER}"
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VERSION}.0"
VIFileVersion "${VERSION}.0"
VIAddVersionKey /LANG=0 "ProductName" "${APPNAME}"
VIAddVersionKey /LANG=0 "CompanyName" "${PUBLISHER}"
VIAddVersionKey /LANG=0 "FileDescription" "${APPNAME} Setup"
VIAddVersionKey /LANG=0 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "LegalCopyright" "© 2026 ${PUBLISHER}"

; Sign the uninstaller while makensis writes it (Azure Trusted Signing via jsign).
!ifdef SIGNSCRIPT
!uninstfinalize '/bin/bash "${SIGNSCRIPT}" "%1"' = 0
!endif

!define MUI_ICON   "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING

!define MUI_WELCOMEPAGE_TEXT "$(TXT_WELCOME)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES

; Finish page: "Start now" (checked) and "Start with Windows" (unchecked).
; The second checkbox is the MUI "show readme" box with its own function.
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "$(TXT_RUNNOW)"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchApp
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(TXT_AUTOSTART)"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION EnableAutostart
!define MUI_FINISHPAGE_TEXT "$(TXT_FINISH)"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "German"

LangString TXT_WELCOME   ${LANG_ENGLISH} "This installs ${APPNAME} ${VERSION} for your Windows user. No administrator rights are needed.$\r$\n$\r$\nInstall it on the vMix computer. It serves thumbnails of all vMix inputs on port 8098 for Directors Plan and runs in the notification area (tray).$\r$\n$\r$\nClick Next to continue."
LangString TXT_WELCOME   ${LANG_GERMAN}  "Installiert ${APPNAME} ${VERSION} für Ihren Windows-Benutzer. Administratorrechte sind nicht nötig.$\r$\n$\r$\nInstallieren Sie es auf dem vMix-Rechner. Es liefert Vorschaubilder aller vMix-Inputs auf Port 8098 für Directors Plan und läuft im Infobereich (Tray).$\r$\n$\r$\nKlicken Sie auf Weiter."
LangString TXT_RUNNOW    ${LANG_ENGLISH} "Start ${APPNAME} now"
LangString TXT_RUNNOW    ${LANG_GERMAN}  "${APPNAME} jetzt starten"
LangString TXT_AUTOSTART ${LANG_ENGLISH} "Start with Windows"
LangString TXT_AUTOSTART ${LANG_GERMAN}  "Mit Windows starten"
LangString TXT_FINISH    ${LANG_ENGLISH} "${APPNAME} runs in the notification area (tray icon next to the clock). Right-click the icon for the menu, left-click opens the web interface.$\r$\n$\r$\nDirectors Plan: Settings → Thumbnail Server, port 8098."
LangString TXT_FINISH    ${LANG_GERMAN}  "${APPNAME} läuft im Infobereich (Symbol neben der Uhr). Rechtsklick öffnet das Menü, Linksklick die Weboberfläche.$\r$\n$\r$\nDirectors Plan: Einstellungen → Thumbnail Server, Port 8098."
LangString TXT_ARM64     ${LANG_ENGLISH} "This installer is for Windows on ARM (arm64). Please use the standard installer for this computer."
LangString TXT_ARM64     ${LANG_GERMAN}  "Dieser Installer ist für Windows on ARM (arm64). Bitte den normalen Installer für diesen Rechner verwenden."
LangString TXT_LOCKED    ${LANG_ENGLISH} "${APPNAME} is still running and could not be replaced. Quit it from the tray icon menu, then click Retry."
LangString TXT_LOCKED    ${LANG_GERMAN}  "${APPNAME} läuft noch und konnte nicht ersetzt werden. Bitte über das Tray-Symbol beenden und dann Wiederholen klicken."

Function .onInit
  SetShellVarContext current
  !if "${ARCH}" == "arm64"
    ${IfNot} ${IsNativeARM64}
      MessageBox MB_ICONSTOP "$(TXT_ARM64)"
      Abort
    ${EndIf}
  !endif
FunctionEnd

; Ask a running instance (tray) to quit and wait until it is gone.
!macro StopRunning
  IfFileExists "$INSTDIR\${EXENAME}" 0 +2
    ExecWait '"$INSTDIR\${EXENAME}" --quit'
!macroend

Section "Install"
  SetShellVarContext current
  !insertmacro StopRunning

  SetOutPath "$INSTDIR"
  ; "try": a locked exe sets the error flag instead of NSIS' own dialog
  SetOverwrite try
  ClearErrors
retry:
  File "/oname=${EXENAME}" "${BIN}"
  ${If} ${Errors}
    ClearErrors
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(TXT_LOCKED)" IDRETRY retry
    Abort
  ${EndIf}
  SetOverwrite on
  File "/oname=README.md" "${DOCDIR}/README.md"
  File "/oname=LICENSE.txt" "${DOCDIR}/LICENSE"
  File "/oname=CHANGELOG.md" "${DOCDIR}/CHANGELOG.md"

  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${APPNAME}.lnk" "$INSTDIR\${EXENAME}" "" "$INSTDIR\${EXENAME}" 0

  WriteRegStr HKCU "${APPKEY}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME},0"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegStr HKCU "${UNINSTKEY}" "URLInfoAbout" "${URL}"
  WriteRegStr HKCU "${UNINSTKEY}" "HelpLink" "https://adelvo.io/directors-plan/#thumbnail-server"
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" "$0"

  ; An existing autostart entry (from the tray menu) keeps working after an
  ; update: point it at the installed exe.
  ReadRegStr $0 HKCU "${RUNKEY}" "${RUNVALUE}"
  ${If} $0 != ""
    WriteRegStr HKCU "${RUNKEY}" "${RUNVALUE}" '"$INSTDIR\${EXENAME}" --autostart'
  ${EndIf}
SectionEnd

Function LaunchApp
  Exec '"$INSTDIR\${EXENAME}"'
FunctionEnd

Function EnableAutostart
  WriteRegStr HKCU "${RUNKEY}" "${RUNVALUE}" '"$INSTDIR\${EXENAME}" --autostart'
FunctionEnd

Section "Uninstall"
  SetShellVarContext current
  !insertmacro StopRunning
  Sleep 300

  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\CHANGELOG.md"
  RMDir /r "$INSTDIR\thumbnails"
  RMDir /r "$INSTDIR\snapshots"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APPNAME}.lnk"

  ; Remove the autostart entry only if it points into this installation
  ; (a portable copy may have its own).
  ReadRegStr $0 HKCU "${RUNKEY}" "${RUNVALUE}"
  ${If} $0 != ""
    ${UnStrStr} $1 $0 "$INSTDIR\"
    ${If} $1 != ""
      DeleteRegValue HKCU "${RUNKEY}" "${RUNVALUE}"
    ${EndIf}
  ${EndIf}

  DeleteRegKey HKCU "${UNINSTKEY}"
  DeleteRegKey HKCU "${APPKEY}"
  DeleteRegKey /ifempty HKCU "Software\Adelvo"
  ; log folder of the tray app
  RMDir /r "$LOCALAPPDATA\${APPNAME}"
SectionEnd
