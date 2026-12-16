@echo off
rem Opens the setup script as administrator. Keep all files of this folder together.
set "SINIF_SETUP=%~dp0windows-test-setup.ps1"
if not exist "%SINIF_SETUP%" (
  echo windows-test-setup.ps1 bulunamadi. Klasordeki tum dosyalari birlikte kopyalayin.
  pause
  exit /b 1
)
powershell -NoProfile -Command "Start-Process powershell -Verb RunAs -ArgumentList ('-NoProfile -NoExit -ExecutionPolicy Bypass -File ' + [char]34 + $env:SINIF_SETUP + [char]34)"
if errorlevel 1 (
  echo Kurulum icin yonetici izni gerekiyor.
  pause
)
