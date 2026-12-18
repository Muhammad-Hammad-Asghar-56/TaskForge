$ErrorActionPreference='Stop'
Set-Location -LiteralPath $PSScriptRoot
if (Test-Path .tools/go/bin/go.exe) { $env:Path="$PSScriptRoot\.tools\go\bin;$env:Path" }
New-Item -ItemType Directory -Force bin | Out-Null
Push-Location orchestrator
try {
    go build -o ../bin/taskforge.exe .
    if ($LASTEXITCODE) { throw 'Go build failed' }
} finally { Pop-Location }
Push-Location dashboard
try {
    npm.cmd ci
    if ($LASTEXITCODE) { throw 'npm install failed' }
    npm.cmd run build
    if ($LASTEXITCODE) { throw 'Dashboard build failed' }
} finally { Pop-Location }
python tests/integration.py
if ($LASTEXITCODE) { throw 'Integration test failed' }
