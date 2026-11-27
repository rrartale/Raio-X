# Apaga tudo o que tools\testapps\instalar.ps1 criou e ainda existir
# (programas falsos, sobras, chaves e o app da Store de teste). Só mexe nos
# caminhos fixos abaixo, todos com "Raio-X Teste" no nome.
#
#   powershell -ExecutionPolicy Bypass -File tools\testapps\remover.ps1

$ErrorActionPreference = 'Continue'
$names = 'Raio-X Teste Editor', 'Raio-X Teste Limpo', 'Raio-X Teste Visualizador', 'Raio-X Teste Conversor'
$keys = 'RaioXTesteEditor', 'RaioXTesteLimpo', 'RaioXTesteVisualizador'
$startMenu = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs'

Get-AppxPackage -Name 'RaioXTeste.AppDaStore' | Remove-AppxPackage

$paths = @()
foreach ($n in $names) {
    $paths += (Join-Path $env:LOCALAPPDATA "Programs\$n"), (Join-Path $env:APPDATA $n), (Join-Path $env:LOCALAPPDATA $n), (Join-Path $startMenu "$n.lnk")
}
$paths += (Join-Path $env:LOCALAPPDATA 'Raio-X Testes')
$paths += 'HKCU:\Software\Raio-X Testes'
foreach ($k in $keys) { $paths += "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$k" }

foreach ($p in $paths) {
    if (Test-Path -LiteralPath $p) {
        Remove-Item -LiteralPath $p -Recurse -Force
        Write-Host "  removido: $p"
    }
}
Write-Host 'Pronto. Se o Raio-X estiver aberto, clique em "Atualizar lista".'
