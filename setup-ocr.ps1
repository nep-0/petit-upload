$ErrorActionPreference = 'Stop'
$assets = Join-Path $PSScriptRoot '.ocr-assets'
$scratch = Join-Path $PSScriptRoot '.scratch'
New-Item -ItemType Directory -Force -Path $assets, $scratch | Out-Null

function Get-Sha256($Path) {
    $stream = [IO.File]::OpenRead($Path)
    $sha = [Security.Cryptography.SHA256]::Create()
    try { [BitConverter]::ToString($sha.ComputeHash($stream)).Replace('-', '') }
    finally { $sha.Dispose(); $stream.Dispose() }
}

function Get-VerifiedFile($Url, $Path, $Sha256) {
    if ((Test-Path -LiteralPath $Path) -and (Get-Sha256 $Path) -eq $Sha256) {
        return
    }
    $download = "$Path.download"
    try {
        & curl.exe --fail --location --silent --show-error --output $download $Url
        if ($LASTEXITCODE -ne 0) { throw "Download failed: $Url" }
        if ((Get-Sha256 $download) -ne $Sha256) {
            throw "Checksum mismatch: $Url"
        }
        Move-Item -LiteralPath $download -Destination $Path -Force
    } finally {
        if (Test-Path -LiteralPath $download) { Remove-Item -LiteralPath $download }
    }
}

Get-VerifiedFile 'https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv5/rec/ch_PP-OCRv5_rec_mobile.onnx' (Join-Path $assets 'recognition.onnx') '5825fc7ebf84ae7a412be049820b4d86d77620f204a041697b0494669b1742c5'
Get-VerifiedFile 'https://raw.githubusercontent.com/PaddlePaddle/PaddleOCR/v3.3.2/ppocr/utils/dict/ppocrv5_dict.txt' (Join-Path $assets 'dict.txt') 'd1979e9f794c464c0d2e0b70a7fe14dd978e9dc644c0e71f14158cdf8342af1b'
Get-VerifiedFile 'https://raw.githubusercontent.com/RapidAI/RapidOCR/v3.10.0/LICENSE' (Join-Path $assets 'RapidOCR-LICENSE.txt') '3e0af25fdd06aa9586ae97adb00ea927ebe5a3805ac77d2d3a81ce5f55693333'
Get-VerifiedFile 'https://raw.githubusercontent.com/PaddlePaddle/PaddleOCR/v3.3.2/LICENSE' (Join-Path $assets 'PaddleOCR-LICENSE.txt') '3840c5c0c61c294264d2dd77b8777be6ddd90121ef4e0e64abcd22edea581d6e'
$archive = Join-Path $scratch 'onnxruntime.zip'
Get-VerifiedFile 'https://github.com/microsoft/onnxruntime/releases/download/v1.23.2/onnxruntime-win-x64-1.23.2.zip' $archive '0b38df9af21834e41e73d602d90db5cb06dbd1ca618948b8f1d66d607ac9f3cd'
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = [IO.Compression.ZipFile]::OpenRead($archive)
try {
    foreach ($name in 'onnxruntime.dll', 'onnxruntime_providers_shared.dll') {
        $entry = $zip.GetEntry("onnxruntime-win-x64-1.23.2/lib/$name")
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $assets $name), $true)
    }
    foreach ($name in 'LICENSE', 'ThirdPartyNotices') {
        $source = if ($name -eq 'LICENSE') { 'LICENSE' } else { 'ThirdPartyNotices.txt' }
        $entry = $zip.GetEntry("onnxruntime-win-x64-1.23.2/$source")
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $assets "ONNXRuntime-$name.txt"), $true)
    }
} finally {
    $zip.Dispose()
}
