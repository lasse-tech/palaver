@echo off
rem SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
rem SPDX-License-Identifier: AGPL-3.0-or-later
rem Palaver - build entry point on Windows (client only; the server runs on Linux).
rem Usage: Makefile.bat [help|debug|client-run|build-windows|install|uninstall|deploy|build-appx|install-appx|uninstall-appx|build-xbox|package-xbox|lint|audit-deps|clean|distclean]
rem Needs Node.js 22.12 or later with npm on the PATH. Same targets as the Makefile.

setlocal
set "ROOT=%~dp0"
set "TARGET=%~1"
if "%TARGET%"=="" set "TARGET=debug"

rem electron-builder's per-user default: %LOCALAPPDATA%\Programs\<productName>
set "APPDIR=%LOCALAPPDATA%\Programs\Palaver"

if /i "%TARGET%"=="help" goto help
if /i "%TARGET%"=="debug" goto debug
if /i "%TARGET%"=="client-run" goto client_run
if /i "%TARGET%"=="build-windows" goto build_windows
if /i "%TARGET%"=="install" goto install
if /i "%TARGET%"=="uninstall" goto uninstall
if /i "%TARGET%"=="deploy" goto deploy
if /i "%TARGET%"=="build-appx" goto build_appx
if /i "%TARGET%"=="install-appx" goto install_appx
if /i "%TARGET%"=="uninstall-appx" goto uninstall_appx
if /i "%TARGET%"=="build-xbox" goto build_xbox
if /i "%TARGET%"=="package-xbox" goto package_xbox
if /i "%TARGET%"=="lint" goto lint
if /i "%TARGET%"=="audit-deps" goto audit_deps
if /i "%TARGET%"=="clean" goto clean
if /i "%TARGET%"=="distclean" goto distclean
echo Unknown target: %TARGET%
echo Targets: help debug client-run build-windows install uninstall deploy build-appx install-appx uninstall-appx build-xbox package-xbox lint audit-deps clean distclean
exit /b 1

rem help: list the targets
:help
rem findstr ranges follow collation order: [a-z] matches uppercase letters too and
rem would list lines like "rem Usage: ...". An explicit list is case-sensitive.
for /f "tokens=1,*" %%a in ('findstr /b /r /c:"rem [abcdefghijklmnopqrstuvwxyz][abcdefghijklmnopqrstuvwxyz0123456789-]*: " "%~f0"') do echo   %%b
exit /b 0

:deps
pushd "%ROOT%client" || exit /b 1
rem Install scripts run for these packages only, as in the Makefile (NPM_SCRIPTS).
call npm ci --no-audit --no-fund --ignore-scripts
set "RC=%ERRORLEVEL%"
if "%RC%"=="0" call npm rebuild esbuild uiohook-napi @vencord/venmic electron-winstaller
if "%RC%"=="0" set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

rem debug: unpacked debug build in client\release\win-unpacked
:debug
call :deps || exit /b 1
pushd "%ROOT%client" || exit /b 1
call npm run dist:dir
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

rem client-run: build and start the client from source with the stock electron.exe
rem from npm (known to Smart App Control, unlike an unsigned Palaver.exe)
:client_run
if not exist "%ROOT%client\node_modules" (call :deps || exit /b 1)
pushd "%ROOT%client" || exit /b 1
call npm start
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

rem build-windows: release build, NSIS installer in client\release\ (attached to each release)
:build_windows
call :deps || exit /b 1
pushd "%ROOT%client" || exit /b 1
call npm run dist:win
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

rem install: release build (NSIS installer), installed silently for the current user
:install
call :build_windows || exit /b 1
set "SETUP="
for %%F in ("%ROOT%client\release\Palaver Setup *.exe") do set "SETUP=%%~fF"
if not defined SETUP (
  echo No installer found in client\release
  exit /b 1
)
"%SETUP%" /S
exit /b %ERRORLEVEL%

rem uninstall: remove what install put in place
:uninstall
if not exist "%APPDIR%\Uninstall Palaver.exe" (
  echo Palaver is not installed in %APPDIR%
  exit /b 0
)
"%APPDIR%\Uninstall Palaver.exe" /S
exit /b %ERRORLEVEL%

rem deploy: print where the server install and update guides are (nothing is deployed)
:deploy
echo Palaver servers are installed and updated by hand:
echo   INSTALL.md, UPDATE.md (apt), INSTALL-TARBALL.md, UPDATE-TARBALL.md (tarball)
exit /b 0

rem build-appx: unsigned Store package in client\release\ for Partner Center
rem Partner Center signs it on submission. Upload it under Packages.
:build_appx
call :deps || exit /b 1
set "CSC_LINK="
set "CSC_KEY_PASSWORD="
call :appx
exit /b %ERRORLEVEL%

rem install-appx: Store package signed with a local test certificate, installed
rem The certificate (client\scripts\appx-test-cert.ps1) is created once and asks
rem for administrator rights once: the app runs exactly as the Store ships it.
:install_appx
call :deps || exit /b 1
powershell -NoProfile -ExecutionPolicy Bypass -File "%ROOT%client\scripts\appx-test-cert.ps1" -Pfx "%ROOT%build\appx-test.pfx" -Password palaver-test || exit /b 1
set "CSC_LINK=%ROOT%build\appx-test.pfx"
set "CSC_KEY_PASSWORD=palaver-test"
call :appx || exit /b 1
powershell -NoProfile -Command "Add-AppxPackage -ForceApplicationShutdown -Path (Get-ChildItem '%ROOT%client\release\*.appx' | Select-Object -First 1).FullName"
exit /b %ERRORLEVEL%

rem uninstall-appx: remove the Store package (test or Store install)
:uninstall_appx
powershell -NoProfile -Command "Get-AppxPackage 1886lassetech.Palaver | Remove-AppxPackage"
exit /b %ERRORLEVEL%

rem dist:appx packs and signs with the Windows Kits 10.0.26100 bundle
rem (toolsets.winCodeSign 1.1.0): the default winCodeSign 2.6.0 has makeappx and
rem signtool from 2018, which do not know the manifest's uap11 namespace (#142).
:appx
if exist "%ROOT%client\release\*.appx" del /q "%ROOT%client\release\*.appx"
pushd "%ROOT%client" || exit /b 1
call npm run dist:appx
set "RC=%ERRORLEVEL%"
popd
if not "%RC%"=="0" exit /b %RC%
rem Say where the package landed: electron-builder names it after the version.
for %%F in ("%ROOT%client\release\*.appx") do echo Package: %%~fF
exit /b 0

rem build-xbox: Xbox package in xbox\bin\package, signed for Dev Mode sideloading
rem Upload the .msix from there in Xbox Device Portal (https://<console-ip>:11443)
rem under Home > Add, or deploy from Visual Studio with the console as the
rem remote machine. The console must be in Developer Mode.
rem Needs Visual Studio 2026 with "Windows application development" plus its
rem option "Universal Windows Platform tools", "Desktop development with C++"
rem (Native AOT links with MSVC) and the Windows SDK 10.0.26100. A signing
rem certificate is required: open xbox\Palaver.Xbox.sln in Visual Studio once
rem and let it create one; it goes into the untracked Palaver.Xbox.csproj.user.
:build_xbox
call :xbox_renderer || exit /b 1
call :msbuild || exit /b 1
"%MSBUILD%" "%ROOT%xbox\Palaver.Xbox.csproj" /restore /t:Build ^
  /p:Configuration=Debug /p:Platform=x64 /p:AppxBundle=Never ^
  /p:UapAppxPackageBuildMode=SideloadOnly /p:GenerateAppxPackageOnBuild=true ^
  /p:AppxPackageDir="%ROOT%xbox\bin\package\\" /v:minimal
set "RC=%ERRORLEVEL%"
if not "%RC%"=="0" exit /b %RC%
for /r "%ROOT%xbox\bin\package" %%F in (*.msix *.appx) do echo Package: %%~fF
exit /b 0

rem package-xbox: unsigned Xbox Store package (.msixupload) for Partner Center
rem Same identity as the desktop package: one product, two device families.
rem Partner Center signs it on submission.
:package_xbox
call :xbox_renderer || exit /b 1
call :msbuild || exit /b 1
"%MSBUILD%" "%ROOT%xbox\Palaver.Xbox.csproj" /restore /t:Build ^
  /p:Configuration=Release /p:Platform=x64 /p:AppxBundle=Never ^
  /p:UapAppxPackageBuildMode=StoreUpload /p:AppxPackageSigningEnabled=false ^
  /p:GenerateAppxPackageOnBuild=true ^
  /p:AppxPackageDir="%ROOT%xbox\bin\store\\" /v:minimal
set "RC=%ERRORLEVEL%"
if not "%RC%"=="0" exit /b %RC%
for /r "%ROOT%xbox\bin\store" %%F in (*.msixupload *.appxupload) do echo Upload: %%~fF
exit /b 0

rem The renderer the Xbox package carries (client\dist\xbox).
:xbox_renderer
if not exist "%ROOT%client\node_modules" (call :deps || exit /b 1)
pushd "%ROOT%client" || exit /b 1
call npm run build:xbox
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

rem Finds MSBuild through vswhere and sets MSBUILD.
:msbuild
set "VSWHERE=%ProgramFiles(x86)%\Microsoft Visual Studio\Installer\vswhere.exe"
if not exist "%VSWHERE%" (
  echo vswhere not found: install Visual Studio 2026 with the UWP tools
  exit /b 1
)
rem Native AOT finds MSVC through vcvarsall, which calls vswhere.exe from the
rem PATH; without it the linker path comes back as an error message.
set "PATH=%ProgramFiles(x86)%\Microsoft Visual Studio\Installer;%PATH%"
set "MSBUILD="
for /f "usebackq delims=" %%I in (`"%VSWHERE%" -latest -requires Microsoft.Component.MSBuild -find MSBuild\**\Bin\MSBuild.exe`) do set "MSBUILD=%%I"
if not defined MSBUILD (
  echo MSBuild not found: install "Windows application development" with the UWP tools
  exit /b 1
)
exit /b 0

rem lint: client linters with zero tolerance (server and Android lint run on Linux)
:lint
call :deps || exit /b 1
pushd "%ROOT%client" || exit /b 1
call npm run lint
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

rem audit-deps: known vulnerabilities in the Xbox NuGet packages (the rest on Linux)
:audit_deps
rem dotnet list needs the assets file of a restore.
dotnet restore "%ROOT%xbox\Palaver.Xbox.csproj" || exit /b 1
dotnet list "%ROOT%xbox\Palaver.Xbox.csproj" package --vulnerable --include-transitive > "%TEMP%\palaver-audit.txt"
set "RC=%ERRORLEVEL%"
type "%TEMP%\palaver-audit.txt"
if not "%RC%"=="0" exit /b %RC%
rem dotnet list exits 0 with findings; the report line decides.
findstr /c:"has the following vulnerable packages" "%TEMP%\palaver-audit.txt" >nul && exit /b 1
exit /b 0

rem clean: remove build output
:clean
if exist "%ROOT%client\dist" rmdir /s /q "%ROOT%client\dist"
if exist "%ROOT%client\release" rmdir /s /q "%ROOT%client\release"
if exist "%ROOT%build" rmdir /s /q "%ROOT%build"
if exist "%ROOT%xbox\bin" rmdir /s /q "%ROOT%xbox\bin"
if exist "%ROOT%xbox\obj" rmdir /s /q "%ROOT%xbox\obj"
exit /b 0

rem distclean: clean plus the downloaded dependencies
:distclean
call :clean
if exist "%ROOT%client\node_modules" rmdir /s /q "%ROOT%client\node_modules"
exit /b 0

