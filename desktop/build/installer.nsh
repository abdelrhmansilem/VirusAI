; VirusAI's assisted NSIS installer customizations.
; electron-builder loads this file before it declares the standard page flow.

!ifndef BUILD_UNINSTALLER

!macro customWelcomePage
  !define MUI_WELCOMEPAGE_TITLE "Welcome to VirusAI"
  !define MUI_WELCOMEPAGE_TEXT "VirusAI installs the local security workspace, embedded engine, and its private runtime components.$\r$\n$\r$\nThe installer may take several minutes while it prepares the bundled database runtime."
  !insertmacro MUI_PAGE_WELCOME
!macroend

Function VirusAIStartApp
  ${if} ${isUpdated}
    StrCpy $1 "--updated"
  ${else}
    StrCpy $1 ""
  ${endif}
  ${StdUtils.ExecShellAsUser} $0 "$launchLink" "open" "$1"
FunctionEnd

!macro customFinishPage
  !define MUI_FINISHPAGE_RUN
  !define MUI_FINISHPAGE_RUN_TEXT "Launch VirusAI now"
  !define MUI_FINISHPAGE_RUN_FUNCTION "VirusAIStartApp"
  !insertmacro MUI_PAGE_FINISH
!macroend

; This message appears in the standard MUI progress view after the application
; payload has been extracted and before the installer hands control to Finish.
!macro customInstall
  DetailPrint "Finalizing the VirusAI security workspace..."
!macroend

!endif
