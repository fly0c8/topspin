# Builds the Windows game and the web version into dist\.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
New-Item -ItemType Directory -Force dist\web | Out-Null
function Build($os, $arch, $flags, $out) {
    $env:GOOS = $os; $env:GOARCH = $arch
    go build -trimpath -ldflags $flags -o $out .
    $ok = $LASTEXITCODE -eq 0
    Remove-Item Env:GOOS, Env:GOARCH
    if (-not $ok) { throw "Build for $os failed" }
}
Build windows amd64 '-H=windowsgui -s -w' dist\topspin.exe
Build js wasm '-s -w' dist\web\topspin.wasm
Copy-Item "$(go env GOROOT)\lib\wasm\wasm_exec.js", web\index.html dist\web
Write-Host 'Done: dist\topspin.exe and dist\web (try it with: go run ./tools/serve)'
