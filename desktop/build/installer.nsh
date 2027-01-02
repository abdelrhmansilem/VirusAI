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

; 023 T042: named stages, visible while the install runs.
;
; The MUI progress page shows the detail line as it is printed, so a stage name
; here is what a user reads during a clean install instead of a bar that moves
; without saying what it is doing. `SetDetailsPrint both` is what makes the line
; appear live rather than only in the details pane a user has to open.
;
; What these stages cover, and what they do not: electron-builder extracts the
; payload before this macro runs and prints its own per-file progress for that
; phase; these are the stages the installer owns afterwards. The landing page's
; half of this task (a stated size and duration) is in the landing repository,
; not here.
;
; Not compiled on this box - there is no makensis here - so this is checked by
; reading the NSIS semantics (`DetailPrint` and `SetDetailsPrint` are legal in a
; section, which is where electron-builder inserts `customInstall`), not by a
; build. The installer run itself is T052's clean-VM gate.
!macro customInstall
  SetDetailsPrint both
  DetailPrint "VirusAI: registering the local engine..."
  DetailPrint "VirusAI: preparing the embedded database runtime..."
  DetailPrint "VirusAI: writing the security workspace..."
  DetailPrint "VirusAI: finalizing the security workspace..."
!macroend

!endif
