!if /FileExists "$%GOOFFICE_MEDIA_STAGE%\ffmpeg.exe"
!macro customInstall
  SetOutPath "$INSTDIR"
  File "$%GOOFFICE_MEDIA_STAGE%\ffmpeg.exe"
  File "$%GOOFFICE_MEDIA_STAGE%\*.dll"
  SetOutPath "$INSTDIR\licenses"
  File "$%GOOFFICE_MEDIA_STAGE%\licenses\*.txt"
  SetOutPath "$INSTDIR"
!macroend

!macro customUnInstall
  !include "$%GOOFFICE_MEDIA_STAGE%\uninstall.nsh"
!macroend
!endif
