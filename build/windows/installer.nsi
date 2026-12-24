; Edda (edda-expediente) — Instalador per-user para Windows 10/11 (amd64)
; No requiere privilegios de administrador ($LOCALAPPDATA\Programs\Edda).
; IMPORTANTE: Al desinstalar NUNCA borra la bóveda clínica ($LOCALAPPDATA\Edda).

Unicode true

!ifndef APP_VERSION
  !define APP_VERSION "0.1.0-dev"
!endif
!ifndef APP_VI_VERSION
  !define APP_VI_VERSION "0.1.0.0"
!endif
!ifndef BINARY_PATH
  !define BINARY_PATH "edda.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "edda-setup-windows-amd64.exe"
!endif

!define APP_NAME "Edda"
!define APP_COMPANY "ouarit"
!define APP_EXE "edda.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Edda"
!define WEBVIEW2_CLIENT_GUID "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

VIProductVersion "${APP_VI_VERSION}"
VIFileVersion    "${APP_VI_VERSION}"
VIAddVersionKey "CompanyName"     "${APP_COMPANY}"
VIAddVersionKey "FileDescription" "Instalador de Edda — Expediente clínico psicológico"
VIAddVersionKey "ProductVersion"  "${APP_VERSION}"
VIAddVersionKey "FileVersion"     "${APP_VERSION}"
VIAddVersionKey "LegalCopyright"  "Copyright © 2026 Orlando Aguilar (GNU AGPLv3)"
VIAddVersionKey "ProductName"     "${APP_NAME}"

Name "${APP_NAME} ${APP_VERSION}"
OutFile "${OUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP_NAME}"
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true

!include "MUI2.nsh"
!include "LogicLib.nsh"

!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Abrir Edda al finalizar"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "Spanish"

Function .onInit
  SetShellVarContext current
  SetRegView 64
  StrCpy $0 ""
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT_GUID}" "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT_GUID}" "pv"
  ${EndIf}
  ${If} $0 == ""
    ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\${WEBVIEW2_CLIENT_GUID}" "pv"
  ${EndIf}
  ${If} $0 == ""
    MessageBox MB_ICONEXCLAMATION|MB_OKCANCEL \
      "No se detectó Microsoft Edge WebView2 Runtime en este equipo.$\n$\nEdda lo necesita para mostrar la ventana en Windows. Puedes continuar la instalación e instalarlo después desde microsoft.com (WebView2 Evergreen)." \
      IDOK +2
    Abort
  ${EndIf}
FunctionEnd

Section "Edda (obligatorio)" SecApp
  SectionIn RO
  SetShellVarContext current
  SetRegView 64
  SetOutPath "$INSTDIR"
  File "/oname=${APP_EXE}" "${BINARY_PATH}"

  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortcut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"

  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APP_NAME} — Expediente clínico psicológico"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${APP_COMPANY}"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
SectionEnd

Section "Acceso directo en el escritorio" SecDesktop
  SetShellVarContext current
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
SectionEnd

LangString DESC_SecApp ${LANG_SPANISH} "Instala el ejecutable de Edda y el acceso en el menú Inicio."
LangString DESC_SecDesktop ${LANG_SPANISH} "Crea un acceso directo de Edda en tu escritorio."

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp} $(DESC_SecApp)
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} $(DESC_SecDesktop)
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  SetShellVarContext current
  SetRegView 64
  ; Cambiar el directorio actual antes de borrar $INSTDIR para evitar bloqueo de carpeta vacía.
  SetOutPath "$LOCALAPPDATA"

  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\${APP_NAME}.lnk"
  Delete "$DESKTOP\${APP_NAME}.lnk"

  DeleteRegKey HKCU "${UNINST_KEY}"

  ; NO borrar $LOCALAPPDATA\Edda para proteger la bóveda clínica del usuario.
SectionEnd
