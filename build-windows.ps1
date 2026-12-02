# Compila o Raio-X do Disco (executável portátil para Windows 11 64 bits).
# Wails v3 + React (Vite). Uso (PowerShell, na pasta do projeto):
#   .\build-windows.ps1            # testes + build
#   .\build-windows.ps1 -SkipTests
#   .\build-windows.ps1 -Version 2.5.0-rc.1 -OutFile build\bin\homologacao\RaioXDoDisco-2.5.0-rc.1.exe
#       versão candidata para homologação: outro nome e outra pasta, sem trocar
#       o build\bin\RaioXDoDisco.exe que está em uso
param([switch]$SkipTests, [string]$Version = '', [string]$OutFile = 'build\bin\RaioXDoDisco.exe')
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

function Need($cmd, $hint) {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "$cmd não encontrado. $hint" }
}
function Check($what) { if ($LASTEXITCODE -ne 0) { throw "Falha: $what." } }

Need go 'Instale o Go 1.25+ em https://go.dev/dl/'
Need npm 'Instale o Node.js 22+ em https://nodejs.org/'
$gobin = Join-Path (go env GOPATH) 'bin'
$env:PATH = "$gobin;$env:PATH"

if (-not (Get-Command wails3 -ErrorAction SilentlyContinue)) {
    Write-Host '> Instalando o Wails CLI v3...'
    go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
    Check 'instalação do wails3'
}

if (-not (Test-Path 'build\windows\icon.ico')) {
    Write-Host '> Gerando o ícone...'
    go run ./tools/genicon
    Check 'geração do ícone'
}

if (-not $SkipTests) {
    Write-Host '> Executando os testes (pastas temporárias; 3 itens de teste vão para a Lixeira e uma chave de teste é criada e apagada em HKCU\Software)...'
    go test ./internal/... -count=1
    Check 'testes'
}

Write-Host '> Gerando os bindings TypeScript...'
wails3 generate bindings -clean=true -ts -i -d frontend/bindings
Check 'geração dos bindings'

Write-Host '> Compilando a interface (React + Vite)...'
Push-Location frontend
try {
    if (-not (Test-Path 'node_modules')) { npm install --no-audit --no-fund; Check 'npm install' }
    if (-not $SkipTests) {
        Write-Host '> Executando os testes da interface...'
        npm test
        Check 'testes da interface'
    }
    npm run build
    Check 'build da interface'
} finally { Pop-Location }

Write-Host '> Gerando ícone, manifesto e versão do executável...'
Push-Location build
try {
    wails3 generate syso -arch amd64 -icon windows/icon.ico -manifest windows/wails.exe.manifest -info windows/info.json -out ../wails_windows_amd64.syso
    Check 'geração do .syso'
} finally { Pop-Location }

Write-Host '> Compilando o executável...'
$outDir = Split-Path -Parent $OutFile
if (-not $outDir) { $outDir = '.' }
New-Item -ItemType Directory -Force $outDir | Out-Null
try {
    $env:CGO_ENABLED = '0'
    # Commit do Git para a tela Sobre (o -buildvcs fica desligado de propósito).
    $commit = (git rev-parse --short=7 HEAD 2>$null)
    $commitTime = (git log -1 --format=%cI 2>$null)
    $dirty = if (git status --porcelain 2>$null) { 'true' } else { 'false' }
    $ld = "-w -s -H windowsgui -X main.gitCommit=$commit -X main.gitCommitTime=$commitTime -X main.gitDirty=$dirty"
    if ($Version) { $ld += " -X main.version=$Version" }
    go build -tags production -trimpath -buildvcs=false -ldflags="$ld" -o $OutFile .
    Check 'build do executável (feche o Raio-X se ele estiver aberto)'
} finally {
    Remove-Item *.syso -Force -ErrorAction SilentlyContinue
}

Get-Item $OutFile | ForEach-Object { Write-Host ('  {0}  ({1} MB)' -f $_.Name, [math]::Round($_.Length / 1MB, 1)) }
Write-Host "Pronto. Aplicativo em $OutFile"
