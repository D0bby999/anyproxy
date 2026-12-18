# SPDX-License-Identifier: AGPL-3.0-or-later
param(
    [switch]$TestPackage,
    [string]$Name = $env:MSSTORE_NAME,
    [string]$Publisher = $env:MSSTORE_PUBLISHER,
    [string]$PublisherDisplayName = $env:MSSTORE_PUBLISHER_DISPLAY_NAME,
    [string]$StoreId = $env:MSSTORE_ID
)
$ErrorActionPreference = 'Stop'
[xml]$manifest = Get-Content "$PSScriptRoot/AppxManifest.xml" -Raw
if ($TestPackage) {
    $Name = 'AnyProxy.LocalTest'
    $Publisher = 'CN=AnyProxy Local Test'
    $PublisherDisplayName = 'AnyProxy Local Test'
    $StoreId = ''
} elseif (!$Name -and !$Publisher -and !$PublisherDisplayName -and !$StoreId) {
    $Name = $manifest.Package.Identity.GetAttribute('Name')
    $Publisher = $manifest.Package.Identity.GetAttribute('Publisher')
    $PublisherDisplayName = $manifest.Package.Properties.PublisherDisplayName
    $StoreId = '9P8QBHLHMTHW'
}
if (!$TestPackage -and ($Name -notmatch '^[a-zA-Z0-9.-]{3,50}$' -or $Name -eq 'AnyProxy.LocalTest' -or
          $Publisher -notmatch '^CN=.+' -or [string]::IsNullOrWhiteSpace($PublisherDisplayName) -or
          $StoreId -notmatch '^[A-Za-z0-9]{12}$')) {
    throw 'Provide all four MSSTORE_* identity values together, or unset them to use Cassau, LLC.'
}

Push-Location "$PSScriptRoot/../.."
$work = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
try {
    $version = (Get-Content wails.json -Raw | ConvertFrom-Json).info.productVersion
    if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'MSIX requires a numeric major.minor.patch version' }
    $stage = New-Item -ItemType Directory -Path "$work/package"
    $assets = New-Item -ItemType Directory -Path "$stage/Assets"
    $out = New-Item -ItemType Directory -Force -Path dist
    $base = if ($TestPackage) { 'AnyProxy-test' } else { 'AnyProxy-store' }
    $package = Join-Path $out.FullName "$base-$version-x64.msix"
    $flags = "-s -w -X github.com/D0bby999/anyproxy/internal/update.Current=$version"
    if ($StoreId) { $flags += " -X github.com/D0bby999/anyproxy/internal/driver.storeID=$StoreId" }
    & wails build -platform windows/amd64 -tags msstore -o AnyProxy.Store.exe -webview2 error -ldflags $flags
    if ($LASTEXITCODE) { throw 'Wails build failed' }
    Copy-Item build/bin/AnyProxy.Store.exe "$stage/AnyProxy.exe"
    Copy-Item LICENSE,NOTICE $stage
    & cl.exe /nologo /std:c++20 /EHsc /MT /O2 /LD windows/store/license.cpp "/Fo$work/license.obj" "/Fe$stage/AnyProxy.Store.dll" /link windowsapp.lib user32.lib "/IMPLIB:$work/license.lib"
    if ($LASTEXITCODE) { throw 'Store license bridge build failed' }
    $bridge = [Runtime.InteropServices.NativeLibrary]::Load("$stage/AnyProxy.Store.dll")
    try { [Runtime.InteropServices.NativeLibrary]::GetExport($bridge, 'ReadStoreLicense') | Out-Null }
    finally { [Runtime.InteropServices.NativeLibrary]::Free($bridge) }

    $manifest.Package.Identity.SetAttribute('Name', $Name)
    $manifest.Package.Identity.SetAttribute('Publisher', $Publisher)
    $manifest.Package.Identity.SetAttribute('Version', "$version.0")
    $manifest.Package.Properties.PublisherDisplayName = $PublisherDisplayName
    $manifest.Save("$stage/AppxManifest.xml")
    Add-Type -AssemblyName System.Drawing
    $icon = [Drawing.Image]::FromFile((Resolve-Path build/appicon.png).Path)
    try {
        foreach ($asset in @{ StoreLogo=50; Square44x44Logo=44; Square150x150Logo=150 }.GetEnumerator()) {
            $bitmap = [Drawing.Bitmap]::new($icon, $asset.Value, $asset.Value)
            try { $bitmap.Save("$assets/$($asset.Key).png", [Drawing.Imaging.ImageFormat]::Png) }
            finally { $bitmap.Dispose() }
        }
    } finally { $icon.Dispose() }

    & MakeAppx.exe pack /o /d $stage.FullName /p $package
    if ($LASTEXITCODE) { throw 'MSIX validation or packaging failed' }
    $zip = [IO.Compression.ZipFile]::OpenRead($package)
    try {
        $files = $zip.Entries.FullName -replace '\\','/'
        $binaries = $files | Where-Object { $_ -match '\.(exe|dll|sys)$' }
        if (Compare-Object @('AnyProxy.exe','AnyProxy.Store.dll') @($binaries)) { throw 'Unexpected MSIX binaries' }
        foreach ($required in 'AppxManifest.xml','LICENSE','NOTICE','Assets/StoreLogo.png','Assets/Square44x44Logo.png','Assets/Square150x150Logo.png') {
            if ($required -notin $files) { throw "Missing MSIX file: $required" }
        }
    } finally { $zip.Dispose() }
    if (!$TestPackage) {
        $upload = Join-Path $out.FullName "$base-$version-x64.msixupload"
        $zip = [IO.Compression.ZipFile]::Open("$work/upload.zip", 'Create')
        try { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $package, (Split-Path $package -Leaf)) | Out-Null }
        finally { $zip.Dispose() }
        Move-Item "$work/upload.zip" $upload -Force
        Write-Host "Partner Center upload: $upload"
    }
    Write-Host "Unsigned package: $package"
} finally {
    Remove-Item -LiteralPath $work.FullName -Recurse -Force
    Pop-Location
}
