# SPDX-License-Identifier: AGPL-3.0-or-later
param(
    [string]$Name = $env:MSSTORE_NAME,
    [switch]$SystemProxy
)
$ErrorActionPreference = 'Stop'
if (!$Name) {
    [xml]$manifest = Get-Content "$PSScriptRoot/AppxManifest.xml" -Raw
    $Name = $manifest.Package.Identity.GetAttribute('Name')
}
$package = Get-AppxPackage -Name $Name | Where-Object { $_.Name -eq $Name }
if (!$package) { throw 'Install the private Microsoft Store build first.' }
$listener = Get-NetTCPConnection -State Listen -LocalAddress 127.0.0.1 -LocalPort 10800
$owner = Get-Process -Id $listener.OwningProcess
if ($owner.Path -ne (Join-Path $package.InstallLocation 'AnyProxy.exe')) {
    throw 'Port 10800 is not owned by the installed Store build.'
}
$client = [Net.Sockets.TcpClient]::new()
try {
    $client.Connect('127.0.0.1', 10800)
    $stream = $client.GetStream()
    $stream.ReadTimeout = 3000
    $stream.Write([byte[]](5,1,0), 0, 3)
    if ($stream.ReadByte() -ne 5 -or $stream.ReadByte() -ne 0) { throw 'SOCKS5 handshake failed.' }
} finally { $client.Dispose() }
Write-Host 'Store package owns the gateway and SOCKS5 negotiation succeeded.'
if ($SystemProxy) {
    $proxy = [Net.WebRequest]::GetSystemWebProxy()
    foreach ($scheme in 'http','https') {
        $route = $proxy.GetProxy([uri]"${scheme}://anyproxy.invalid/")
        if ($route.Host -ne '127.0.0.1' -or $route.Port -ne 10800) {
            throw "External Windows proxy resolution did not select the gateway for $scheme."
        }
    }
    Write-Host 'Windows resolves HTTP and HTTPS through 127.0.0.1:10800 for the test URL.'
}
