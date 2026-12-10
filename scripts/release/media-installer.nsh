!if /FileExists "$%ONEPAGE_MEDIA_STAGE%\ffmpeg.exe"
!macro customInstall
  SetOutPath "$INSTDIR"
  File "$%ONEPAGE_MEDIA_STAGE%\ffmpeg.exe"
  File "$%ONEPAGE_MEDIA_STAGE%\*.dll"
  SetOutPath "$INSTDIR\licenses"
  File "$%ONEPAGE_MEDIA_STAGE%\licenses\*.txt"
  SetOutPath "$INSTDIR"
!macroend

!macro customUnInstall
  !include "$%ONEPAGE_MEDIA_STAGE%\uninstall.nsh"
!macroend
!endif
