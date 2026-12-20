# WinGet Packaging

Build the Windows payload:

```powershell
.\packaging\scripts\Build-Packages.ps1 -Target windows -Arch amd64
```

Create the MSI with WiX when `wix.exe` is available:

```powershell
wix build packaging\windows\flow-insights-api.wxs -o packaging\dist\flow-insights-api.msi
```
