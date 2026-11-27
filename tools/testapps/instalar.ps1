# Instala programas FALSOS para testar a desinstalação e a busca de sobras do
# Raio-X do Disco. Tudo fica na sua conta (HKCU e AppData): não precisa de
# administrador e não mexe em nada do Windows.
#
# Rode num PowerShell aberto pelo menu Iniciar, na pasta do projeto (não pelo
# terminal do Claude: lá o Windows redireciona AppData e o registro).
#
#   powershell -ExecutionPolicy Bypass -File tools\testapps\instalar.ps1
#   powershell -ExecutionPolicy Bypass -File tools\testapps\remover.ps1   (apaga tudo o que sobrar)
#
# O que é criado (depois clique em "Atualizar lista" em Programas instalados):
#   Raio-X Teste Editor       programa completo. O desinstalador pede confirmação,
#                             apaga a pasta e a entrada, mas DEIXA sobras: pasta em
#                             AppData\Roaming, cache em AppData\Local, chave em
#                             HKCU\Software e o atalho do menu Iniciar.
#                             Tem "Modificar ou reparar".
#   Raio-X Teste Limpo        programa completo cujo desinstalador apaga tudo
#                             (a busca de sobras não deve achar nada).
#   Raio-X Teste Visualizador entrada órfã: a pasta e o desinstalador não existem
#                             mais (aparece o botão "Limpar").
#   Raio-X Teste Conversor    removido "há tempos": só sobras, sem entrada na
#                             lista (teste "Procurar sobras de outro programa").
#   Raio-X Teste Store        app da Microsoft Store (pacote de desenvolvedor):
#                             desinstalar, redefinir e encerrar (abra o app pelo
#                             menu Iniciar antes de testar "Encerrar").
#                             Precisa do Modo de Desenvolvedor do Windows ligado.

$ErrorActionPreference = 'Stop'

# Dentro de um app empacotado (como o Claude ou um terminal aberto por ele), o
# Windows grava AppData e HKCU numa cópia particular desse app, e o Raio-X não
# enxergaria nada. Rode num PowerShell aberto pelo menu Iniciar.
$probe = 'raiox-sonda-' + [guid]::NewGuid().ToString('N') + '.tmp'
Set-Content (Join-Path $env:LOCALAPPDATA $probe) 'x'
$redirected = @(Get-ChildItem (Join-Path $env:LOCALAPPDATA 'Packages') -Directory -ErrorAction SilentlyContinue |
    Where-Object { Test-Path -LiteralPath (Join-Path $_.FullName "LocalCache\Local\$probe") })
Remove-Item (Join-Path $env:LOCALAPPDATA $probe) -Force
if ($redirected.Count) {
    throw "Este PowerShell roda dentro de um app empacotado ($($redirected[0].Name)): o Windows redirecionaria os arquivos e o registro e o Raio-X não veria nada. Abra o PowerShell pelo menu Iniciar e rode o script de novo."
}

$root =Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$utf8Bom = New-Object System.Text.UTF8Encoding($true)
$progs = Join-Path $env:LOCALAPPDATA 'Programs'
$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall'
$startMenu = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs'
$today = Get-Date -Format 'yyyyMMdd'

function New-Blob($path, [long]$mb) {
    New-Item -ItemType Directory -Force (Split-Path -Parent $path) | Out-Null
    $f = [IO.File]::Create($path)
    try { $f.SetLength($mb * 1MB) } finally { $f.Close() }
}

function New-Shortcut($lnk, $target) {
    $sh = New-Object -ComObject WScript.Shell
    $s = $sh.CreateShortcut($lnk)
    $s.TargetPath = $target
    $s.WorkingDirectory = Split-Path -Parent $target
    $s.Save()
}

# executável falso (mostra um aviso e fecha)
$fake = Join-Path $env:TEMP 'raiox-fakeapp.exe'
Write-Host '> Compilando o executável falso...'
Push-Location $root
try {
    go build -trimpath -ldflags '-s -w -H windowsgui' -o $fake ./tools/testapps/fakeapp
    if ($LASTEXITCODE -ne 0) { throw 'falha ao compilar tools/testapps/fakeapp (o Go está instalado?)' }
} finally { Pop-Location }

# ---------- programas tradicionais ----------

function Install-Fake($name, $keyName, $version, $sizeMb, [switch]$leaveLeftovers, [switch]$modify) {
    $dir = Join-Path $progs $name
    $exeName = ($name -replace '[^A-Za-z0-9]', '') + '.exe'
    $exe = Join-Path $dir $exeName
    New-Item -ItemType Directory -Force $dir | Out-Null
    Copy-Item $fake $exe -Force
    New-Blob (Join-Path $dir 'dados.bin') $sizeMb
    Set-Content (Join-Path $dir 'LEIA-ME.txt') "Programa falso para testar o Raio-X do Disco." -Encoding UTF8

    # dados do usuário (viram sobras se o desinstalador não apagar)
    $roaming = Join-Path $env:APPDATA $name
    New-Item -ItemType Directory -Force $roaming | Out-Null
    Set-Content (Join-Path $roaming 'config.json') '{ "tema": "escuro", "idioma": "pt-BR" }' -Encoding UTF8
    New-Blob (Join-Path $env:LOCALAPPDATA "$name\Cache\cache.bin") 40
    New-Item -Force "HKCU:\Software\Raio-X Testes\$name" | Out-Null
    Set-ItemProperty "HKCU:\Software\Raio-X Testes\$name" -Name 'UltimaAbertura' -Value (Get-Date -Format s)
    $lnk = Join-Path $startMenu "$name.lnk"
    New-Shortcut $lnk $exe

    # desinstalador: pede confirmação; o "bem-comportado" apaga tudo
    $cleanup = if ($leaveLeftovers) { '' } else {
        @"
Remove-Item -LiteralPath '$roaming' -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath '$(Join-Path $env:LOCALAPPDATA $name)' -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath 'HKCU:\Software\Raio-X Testes\$name' -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath '$lnk' -Force -ErrorAction SilentlyContinue
"@
    }
    $script = @"
param([string]`$Modo = 'remover')
Add-Type -AssemblyName PresentationFramework
if (`$Modo -eq 'modificar') {
    `$r = [System.Windows.MessageBox]::Show("Manutenção do $name.``n``nReparar recria os arquivos do programa. Reparar agora?", '$name - Modificar ou reparar', 'YesNo', 'Question')
    if (`$r -eq 'Yes') {
        `$f = [IO.File]::Create('$dir\dados.bin'); `$f.SetLength($sizeMb * 1MB); `$f.Close()
        [System.Windows.MessageBox]::Show('Reparo concluído.', '$name') | Out-Null
    }
    exit 0
}
`$r = [System.Windows.MessageBox]::Show("Deseja remover o $name do computador?", 'Desinstalar $name', 'YesNo', 'Question')
if (`$r -ne 'Yes') { exit 1602 }
Remove-Item -LiteralPath '$uninstallKey\$keyName' -Recurse -Force -ErrorAction SilentlyContinue
$cleanup
Start-Sleep -Milliseconds 300
Remove-Item -LiteralPath '$dir' -Recurse -Force -ErrorAction SilentlyContinue
[System.Windows.MessageBox]::Show('$name foi removido.', 'Desinstalar $name') | Out-Null
"@
    $uninst = Join-Path $dir 'desinstalar.ps1'
    [IO.File]::WriteAllText($uninst, $script, $utf8Bom)

    $k = "$uninstallKey\$keyName"
    New-Item -Force $k | Out-Null
    $ps = 'powershell.exe -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File'
    Set-ItemProperty $k -Name DisplayName -Value $name
    Set-ItemProperty $k -Name DisplayVersion -Value $version
    Set-ItemProperty $k -Name Publisher -Value 'Raio-X Testes'
    Set-ItemProperty $k -Name InstallLocation -Value $dir
    Set-ItemProperty $k -Name DisplayIcon -Value "$exe,0"
    Set-ItemProperty $k -Name InstallDate -Value $today
    Set-ItemProperty $k -Name UninstallString -Value "$ps `"$uninst`""
    New-ItemProperty $k -Name EstimatedSize -PropertyType DWord -Value ($sizeMb * 1024) -Force | Out-Null
    if ($modify) {
        Set-ItemProperty $k -Name ModifyPath -Value "$ps `"$uninst`" -Modo modificar"
    } else {
        New-ItemProperty $k -Name NoModify -PropertyType DWord -Value 1 -Force | Out-Null
    }
    Write-Host "  $name"
}

Write-Host '> Programas tradicionais:'
Install-Fake 'Raio-X Teste Editor' 'RaioXTesteEditor' '1.4.2' 30 -leaveLeftovers -modify
Install-Fake 'Raio-X Teste Limpo' 'RaioXTesteLimpo' '2.0.0' 12

# entrada órfã: o programa "foi apagado" sem desinstalar
$vis = 'Raio-X Teste Visualizador'
$k = "$uninstallKey\RaioXTesteVisualizador"
New-Item -Force $k | Out-Null
Set-ItemProperty $k -Name DisplayName -Value $vis
Set-ItemProperty $k -Name DisplayVersion -Value '3.1'
Set-ItemProperty $k -Name Publisher -Value 'Raio-X Testes'
Set-ItemProperty $k -Name InstallLocation -Value (Join-Path $progs $vis)
Set-ItemProperty $k -Name UninstallString -Value "`"$(Join-Path $progs "$vis\unins000.exe")`""
Set-ItemProperty $k -Name InstallDate -Value $today
New-Item -ItemType Directory -Force (Join-Path $env:APPDATA $vis) | Out-Null
Set-Content (Join-Path $env:APPDATA "$vis\recentes.txt") 'foto1.jpg' -Encoding UTF8
Write-Host "  $vis (órfão)"

# removido há tempos: só sobras
$conv = 'Raio-X Teste Conversor'
New-Item -ItemType Directory -Force (Join-Path $env:APPDATA $conv) | Out-Null
Set-Content (Join-Path $env:APPDATA "$conv\preferencias.ini") "[geral]`nformato=mp4" -Encoding UTF8
New-Blob (Join-Path $env:LOCALAPPDATA "$conv\Temp\pedaco.tmp") 25
New-Item -Force "HKCU:\Software\Raio-X Testes\$conv" | Out-Null
Set-ItemProperty "HKCU:\Software\Raio-X Testes\$conv" -Name 'Pasta' -Value 'C:\Videos'
Write-Host "  $conv (só sobras, sem entrada na lista)"

# ---------- app da Microsoft Store (pacote de desenvolvedor) ----------

$dev = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock' -ErrorAction SilentlyContinue).AllowDevelopmentWithoutDevLicense
if ($dev -ne 1) {
    Write-Warning 'O Modo de Desenvolvedor está desligado: o app da Store falso não foi criado.'
} else {
    Write-Host '> App da Microsoft Store:'
    $pkg = Join-Path $env:LOCALAPPDATA 'Raio-X Testes\Pacote Store'
    Get-AppxPackage -Name 'RaioXTeste.AppDaStore' | Remove-AppxPackage -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force (Join-Path $pkg 'Assets') | Out-Null
    Copy-Item $fake (Join-Path $pkg 'RaioXTesteStore.exe') -Force
    $png = Join-Path $root 'frontend\public\appicon.png'
    foreach ($n in 'StoreLogo.png', 'Square150x150Logo.png', 'Square44x44Logo.png') { Copy-Item $png (Join-Path $pkg "Assets\$n") -Force }
    $manifest = @'
<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
  xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
  xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
  IgnorableNamespaces="uap rescap">
  <Identity Name="RaioXTeste.AppDaStore" Publisher="CN=Raio-X Testes" Version="1.0.0.0" ProcessorArchitecture="x64" />
  <Properties>
    <DisplayName>Raio-X Teste Store</DisplayName>
    <PublisherDisplayName>Raio-X Testes</PublisherDisplayName>
    <Logo>Assets\StoreLogo.png</Logo>
  </Properties>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.17763.0" MaxVersionTested="10.0.26100.0" />
  </Dependencies>
  <Resources>
    <Resource Language="pt-BR" />
  </Resources>
  <Applications>
    <Application Id="App" Executable="RaioXTesteStore.exe" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="Raio-X Teste Store" Description="App falso para testar o Raio-X do Disco"
        BackgroundColor="transparent" Square150x150Logo="Assets\Square150x150Logo.png" Square44x44Logo="Assets\Square44x44Logo.png" />
    </Application>
  </Applications>
  <Capabilities>
    <rescap:Capability Name="runFullTrust" />
  </Capabilities>
</Package>
'@
    [IO.File]::WriteAllText((Join-Path $pkg 'AppxManifest.xml'), $manifest, (New-Object System.Text.UTF8Encoding($false)))
    Add-AppxPackage -Register (Join-Path $pkg 'AppxManifest.xml')
    Write-Host '  Raio-X Teste Store'
}

Remove-Item $fake -Force -ErrorAction SilentlyContinue
Write-Host ''
Write-Host 'Pronto. No Raio-X, abra Programas instalados e clique em "Atualizar lista".'
