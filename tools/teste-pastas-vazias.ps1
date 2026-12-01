# Bateria de teste manual da tela "Pastas vazias" do Raio-X do Disco.
#
#   1. .\tools\teste-pastas-vazias.ps1 -Preparar   cria a pasta de teste e mostra o roteiro
#   2. (faça os passos no Raio-X)
#   3. .\tools\teste-pastas-vazias.ps1 -Conferir   confere o resultado, caso a caso
#   4. .\tools\teste-pastas-vazias.ps1 -Limpar     manda a pasta de teste para a Lixeira
#
# Só mexe na pasta de teste (padrão: Downloads\raiox-teste-vazias), que leva um
# arquivo-marcador; sem ele, o script se recusa a conferir ou limpar.
[CmdletBinding(DefaultParameterSetName = 'Preparar')]
param(
    [Parameter(ParameterSetName = 'Preparar')][switch]$Preparar,
    [Parameter(ParameterSetName = 'Conferir')][switch]$Conferir,
    [Parameter(ParameterSetName = 'Limpar')][switch]$Limpar,
    [string]$Pasta = (Join-Path $env:USERPROFILE 'Downloads\raiox-teste-vazias')
)
$ErrorActionPreference = 'Stop'
$Marcador = '_LEIA-ME-raiox-teste.txt'

function P([string]$rel) { Join-Path $Pasta $rel }
function Ok([string]$t) { Write-Host "  [OK]    $t" -ForegroundColor Green; $script:ok++ }
function Falha([string]$t) { Write-Host "  [FALHA] $t" -ForegroundColor Red; $script:falhas++ }
function Aviso([string]$t) { Write-Host "  [AVISO] $t" -ForegroundColor Yellow }
function Exige-Marcador {
    if (-not (Test-Path -LiteralPath (P $Marcador))) {
        throw "A pasta '$Pasta' não foi criada por este script (falta $Marcador). Nada foi feito."
    }
}
function Envelhece([string]$rel, [int]$dias) {
    # Pastas antigas: muda a data de cada pasta da árvore, de baixo para cima.
    $raiz = P $rel
    $todas = @(Get-ChildItem -LiteralPath $raiz -Recurse -Directory -Force) + @(Get-Item -LiteralPath $raiz -Force)
    $data = (Get-Date).AddDays(-$dias)
    foreach ($d in ($todas | Sort-Object { $_.FullName.Length } -Descending)) { $d.LastWriteTime = $data }
}

if ($PSCmdlet.ParameterSetName -eq 'Preparar') {
    if (Test-Path -LiteralPath $Pasta) {
        throw "A pasta '$Pasta' já existe. Rode com -Limpar antes (ou use -Pasta com outro caminho)."
    }
    New-Item -ItemType Directory -Path $Pasta | Out-Null
    Set-Content -LiteralPath (P $Marcador) -Encoding UTF8 -Value "Pasta de teste do Raio-X do Disco (tools\teste-pastas-vazias.ps1). Pode ser apagada."

    # 1. Pasta vazia simples (antiga)                      -> oferecida
    New-Item -ItemType Directory -Path (P 'simples') | Out-Null
    # 2. Árvore só de pastas vazias (antiga)               -> um item só, com 3 subpastas
    New-Item -ItemType Directory -Path (P 'arvore\a\b\c') | Out-Null
    # 3. Pasta com arquivo                                 -> não oferecida
    New-Item -ItemType Directory -Path (P 'com-arquivo') | Out-Null
    Set-Content -LiteralPath (P 'com-arquivo\nota.txt') -Value 'conteúdo'
    # 4. Pasta com arquivo e uma subpasta vazia (antiga)   -> só a subpasta
    New-Item -ItemType Directory -Path (P 'misto\vazia') | Out-Null
    Set-Content -LiteralPath (P 'misto\doc.txt') -Value 'conteúdo'
    # 5. Repositório: .git vazio por dentro                -> nada (pasta de controle)
    New-Item -ItemType Directory -Path (P 'repo\.git\refs') | Out-Null
    Set-Content -LiteralPath (P 'repo\README.md') -Value '# teste'
    # 6. Pasta oculta e de sistema                         -> não oferecida
    New-Item -ItemType Directory -Path (P 'oculta-sistema') | Out-Null
    (Get-Item -LiteralPath (P 'oculta-sistema') -Force).Attributes = 'Directory, Hidden, System'
    # 7. Pasta com um atalho de pasta (junction)           -> não oferecida, link não é seguido
    New-Item -ItemType Directory -Path (P '_alvo-do-link') | Out-Null
    Set-Content -LiteralPath (P '_alvo-do-link\alvo.txt') -Value 'alvo'
    New-Item -ItemType Directory -Path (P 'com-link') | Out-Null
    New-Item -ItemType Junction -Path (P 'com-link\atalho') -Target (P '_alvo-do-link') | Out-Null
    # 8. Fica vazia depois: subpasta vazia + arquivo que você apaga no meio do teste
    New-Item -ItemType Directory -Path (P 'fica-vazia\sub') | Out-Null
    Set-Content -LiteralPath (P 'fica-vazia\apagar-depois.txt') -Value 'apague este arquivo durante o teste'
    # 9. Pasta vazia criada agora                          -> oferecida, mas "recente"
    New-Item -ItemType Directory -Path (P 'nova-recente') | Out-Null

    Envelhece 'simples' 30
    Envelhece 'arvore' 30
    Envelhece 'misto\vazia' 30
    Envelhece 'fica-vazia\sub' 30

    Write-Host ""
    Write-Host "Pasta de teste criada: $Pasta" -ForegroundColor Cyan
    Write-Host @"

ROTEIRO NO RAIO-X (tela Pastas vazias)
 1. Escolha a pasta acima e clique em "Procurar pastas vazias".
    A lista deve ter EXATAMENTE 5 itens:
      - arvore                (3 subpastas vazias)
      - fica-vazia\sub
      - misto\vazia
      - nova-recente          (com o relógio de "alterada há pouco")
      - simples
    NÃO podem aparecer: com-arquivo, repo (nem .git), oculta-sistema,
    com-link, _alvo-do-link.
 2. Clique em "Selecionar as antigas": 4 marcadas (todas menos nova-recente).
 3. No Explorador, apague o arquivo  fica-vazia\apagar-depois.txt
 4. Mande as 4 para a Lixeira e confirme.
    O resumo deve dizer: "1 pasta ficou vazia agora: fica-vazia",
    e fica-vazia aparece na lista marcada, com "ficou vazia agora".
 5. Mande fica-vazia para a Lixeira também.
 6. Rode:  .\tools\teste-pastas-vazias.ps1 -Conferir
"@
    exit 0
}

if ($PSCmdlet.ParameterSetName -eq 'Conferir') {
    Exige-Marcador
    $script:ok = 0; $script:falhas = 0
    Write-Host "`nConferindo $Pasta`n" -ForegroundColor Cyan

    Write-Host "Enviadas (não podem mais existir aqui):"
    foreach ($r in 'simples', 'arvore', 'misto\vazia', 'fica-vazia\sub', 'fica-vazia') {
        if (Test-Path -LiteralPath (P $r)) { Falha "$r ainda está na pasta" } else { Ok "$r saiu" }
    }

    Write-Host "`nNa Lixeira (enviadas, não apagadas de vez):"
    $lixeira = @{}
    $bin = (New-Object -ComObject Shell.Application).Namespace(10)
    foreach ($it in $bin.Items()) {
        $de = [string]$it.ExtendedProperty('System.Recycle.DeletedFrom')
        if ($de) { $lixeira[(Join-Path $de $it.Name).ToLower()] = $true }
    }
    foreach ($r in 'simples', 'arvore', 'misto\vazia', 'fica-vazia') {
        if ($lixeira.ContainsKey((P $r).ToLower())) { Ok "$r está na Lixeira" } else { Falha "$r não foi achada na Lixeira" }
    }
    Write-Host "  (fica-vazia\sub foi para a Lixeira antes de fica-vazia; ela aparece lá separada.)"

    Write-Host "`nIntactas (o Raio-X não podia mexer):"
    foreach ($r in 'com-arquivo\nota.txt', 'misto\doc.txt', 'repo\.git\refs', 'repo\README.md', 'oculta-sistema', 'com-link\atalho', '_alvo-do-link\alvo.txt', $Marcador) {
        if (Test-Path -LiteralPath (P $r)) { Ok "$r continua" } else { Falha "$r sumiu" }
    }
    $link = Get-Item -LiteralPath (P 'com-link\atalho') -Force -ErrorAction SilentlyContinue
    if ($link -and ($link.Attributes -band [IO.FileAttributes]::ReparsePoint)) { Ok "com-link\atalho continua sendo um atalho de pasta" } else { Falha "com-link\atalho não é mais um atalho de pasta" }

    Write-Host "`nNão selecionada:"
    if (Test-Path -LiteralPath (P 'nova-recente')) { Ok "nova-recente continua (ficou fora de Selecionar as antigas)" } else { Aviso "nova-recente saiu: você a marcou à mão? (não é erro do app)" }

    Write-Host "`nHistórico:"
    $ops = Join-Path $env:APPDATA 'RaioXDoDisco\operacoes'
    $rec = Get-ChildItem -LiteralPath $ops -File -Recurse -ErrorAction SilentlyContinue |
        Where-Object { $_.LastWriteTime -gt (Get-Date).AddHours(-3) } |
        Where-Object { (Get-Content -LiteralPath $_.FullName -Raw -ErrorAction SilentlyContinue) -match 'Pastas vazias' }
    if (@($rec).Count -ge 1) { Ok "$(@($rec).Count) operação(ões) de Pastas vazias registrada(s) nas últimas 3 horas" } else { Falha "nenhuma operação de Pastas vazias no Histórico nas últimas 3 horas" }

    Write-Host ""
    if ($script:falhas -eq 0) { Write-Host "RESULTADO: tudo certo ($script:ok verificações)." -ForegroundColor Green; exit 0 }
    Write-Host "RESULTADO: $script:falhas falha(s), $script:ok ok." -ForegroundColor Red
    exit 1
}

if ($PSCmdlet.ParameterSetName -eq 'Limpar') {
    if (-not (Test-Path -LiteralPath $Pasta)) { Write-Host "Nada a limpar: $Pasta não existe."; exit 0 }
    Exige-Marcador
    $r = Read-Host "Mandar a pasta de teste '$Pasta' para a Lixeira? (s/n)"
    if ($r -notmatch '^[sS]') { Write-Host "Nada foi feito."; exit 0 }
    # O atalho de pasta sai primeiro (só o atalho; o alvo fica e vai junto
    # com a pasta de teste), para a Lixeira não entrar nele.
    $link = P 'com-link\atalho'
    if (Test-Path -LiteralPath $link) { [IO.Directory]::Delete($link) }
    Add-Type -AssemblyName Microsoft.VisualBasic
    [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteDirectory($Pasta, 'OnlyErrorDialogs', 'SendToRecycleBin')
    Write-Host "Pasta de teste enviada para a Lixeira." -ForegroundColor Green
}
