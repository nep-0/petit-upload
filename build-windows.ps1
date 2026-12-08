$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    $scratch = Join-Path $PSScriptRoot '.scratch'
    $tmp = Join-Path $scratch 'tmp'
    New-Item -ItemType Directory -Force -Path $tmp | Out-Null
    $env:TEMP = $tmp
    $env:TMP = $tmp
    $env:GOTMPDIR = $tmp
    $env:GOMODCACHE = Join-Path $scratch 'mod'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    & "$PSScriptRoot\setup-ocr.ps1"
    $dist = Join-Path $PSScriptRoot 'dist'
    $bundle = Join-Path $dist 'PetitUpload-win-x64'
    $assets = Join-Path $bundle '.ocr-assets'
    New-Item -ItemType Directory -Force -Path $assets | Out-Null
    & go build -trimpath '-ldflags=-H=windowsgui' -o (Join-Path $bundle 'PetitUpload.exe') .
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed' }
    foreach ($name in 'recognition.onnx', 'dict.txt', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll') {
        Copy-Item -LiteralPath (Join-Path "$PSScriptRoot\.ocr-assets" $name) -Destination $assets -Force
    }
    $licenses = Join-Path $bundle 'licenses'
    New-Item -ItemType Directory -Force -Path $licenses | Out-Null
    foreach ($name in 'RapidOCR-LICENSE.txt', 'PaddleOCR-LICENSE.txt', 'ONNXRuntime-LICENSE.txt', 'ONNXRuntime-ThirdPartyNotices.txt') {
        Copy-Item -LiteralPath (Join-Path "$PSScriptRoot\.ocr-assets" $name) -Destination $licenses -Force
    }
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'catalog-data/MaaPetit-LICENSE.txt') -Destination $licenses -Force
    Write-Output (Join-Path $bundle 'PetitUpload.exe')
} finally {
    Pop-Location
}
