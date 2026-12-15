# Fails when a PE image under the given directories imports the Visual C++ runtime DLLs. Every Windows binary the installer ships links the C runtime statically, so the installer neither requires nor checks for the Visual C++ Redistributable (.agents/notes/implemented/architecture/2026-12-02-windows-static-crt.md); one image built against the DLL runtime would make the input method fail to start on a machine without it, after an install that reported success. release-windows.yml runs this over the staged package. Imports from the Universal CRT (ucrtbase.dll, api-ms-win-crt-*) are allowed: it is part of Windows 10 and later.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string[]]$Path,
    # dumpbin.exe; found through vswhere when not given.
    [string]$Dumpbin = '',
    # 检查调用方要求按需加载的 DLL 是否意外进入了 PE 导入表。
    [string[]]$AdditionalForbiddenImports = @()
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

if ($Dumpbin -eq '') {
    $vswhere = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
    $found = @(& $vswhere -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -find 'VC\Tools\MSVC\**\bin\Hostx64\x64\dumpbin.exe')
    if ($found.Count -lt 1) { throw 'no dumpbin.exe in the Visual Studio installation' }
    $Dumpbin = $found[-1]
}
# vcruntime140.dll, vcruntime140_1.dll, msvcp140.dll and its _1/_2/_atomic_wait/_codecvt_ids siblings, concrt140.dll, vccorlib140.dll, vcomp140.dll, and their debug (d) variants.
$forbidden = '^(vcruntime140(_1)?|msvcp140(_[0-9a-z_]+)?|concrt140|vccorlib140|vcomp140)d?\.dll$'
$images = @(foreach ($root in $Path) {
    if (-not (Test-Path -LiteralPath $root -PathType Container)) { throw "Not a directory: $root" }
    Get-ChildItem -LiteralPath $root -Recurse -File | Where-Object { $_.Extension -ieq '.exe' -or $_.Extension -ieq '.dll' }
})
if ($images.Count -eq 0) { throw 'No PE images found under the given directories' }
$offenders = [Collections.Generic.List[string]]::new()
foreach ($image in $images) {
    # /DEPENDENTS lists both the import table and the delay-load imports.
    $output = @(& $Dumpbin /NOLOGO /DEPENDENTS $image.FullName)
    if ($LASTEXITCODE -ne 0) { throw "dumpbin failed on $($image.FullName) ($LASTEXITCODE)" }
    $imports = @($output | ForEach-Object { $_.Trim() } | Where-Object { $_ -match '^[^\s]+\.dll$' })
    $bad = @($imports | Where-Object { $_ -match $forbidden -or $_ -in $AdditionalForbiddenImports })
    if ($bad.Count -ne 0) { $offenders.Add("$($image.FullName): $($bad -join ', ')") }
}
Write-Output "Checked $($images.Count) PE images for forbidden imports."
if ($offenders.Count -ne 0) {
    $offenders | ForEach-Object { Write-Output "  $_" }
    throw "$($offenders.Count) image(s) import a forbidden dependency"
}
