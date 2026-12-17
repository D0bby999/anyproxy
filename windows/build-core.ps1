# SPDX-License-Identifier: AGPL-3.0-or-later
param(
    [string]$OutDir = "build/windows/installer/runtime"
)
$ErrorActionPreference = "Stop"

$work = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
try {
    $zip = "$work\WinDivert-2.2.2-A.zip"
    Invoke-WebRequest -Uri "https://reqrypt.org/download/WinDivert-2.2.2-A.zip" -OutFile $zip
    if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne '63cb41763bb4b20f600b6de04e991a9c2be73279e317d4d82f237b150c5f3f15') {
        throw 'WinDivert archive failed SHA256 verification'
    }
    Expand-Archive -Path $zip -DestinationPath $work
    $WinDivertDir = "$work\WinDivert-2.2.2-A"

    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
    $sources = Get-ChildItem -Path "windows/core/*.c" | ForEach-Object { $_.FullName }
    & gcc -shared -static-libgcc -O2 -s -D_WIN32_WINNT=0x0601 -DPROXYBRIDGE_EXPORTS -D__forceinline=inline `
        -I"$WinDivertDir\include" `
        @sources `
        -L"$WinDivertDir\x64" -lWinDivert -lws2_32 -liphlpapi `
        -o "$OutDir\ProxyBridgeCore.dll"
    if ($LASTEXITCODE -ne 0) { throw 'gcc failed compiling ProxyBridgeCore.dll' }

    Copy-Item "$WinDivertDir\x64\WinDivert.dll" $OutDir -Force
    Copy-Item "$WinDivertDir\x64\WinDivert64.sys" $OutDir -Force
    Copy-Item "$WinDivertDir\LICENSE" "$OutDir\WinDivert-LICENSE.txt" -Force
} finally {
    Remove-Item -Recurse -Force -LiteralPath $work.FullName
}
