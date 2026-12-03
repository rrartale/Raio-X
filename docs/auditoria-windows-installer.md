# Auditoria do Windows Installer e proteção das pastas críticas

> Princípio: o Raio-X identifica oportunidades de recuperar espaço **sem comprometer a integridade do Windows**. Segurança tem prioridade sobre a quantidade de espaço recuperado.

## 1. Objetivo

Duas coisas entraram juntas:

1. **Proteção central das pastas críticas do Windows.** O Raio-X nunca apaga, move ou altera nada dentro delas, em nenhuma tela, com ou sem administrador, e a confirmação do usuário não contorna a regra.
2. **Auditoria do Windows Installer.** Uma tela de diagnóstico, somente leitura, que mostra o que a pasta `Windows\Installer` guarda, a que programa cada arquivo pertence e o que não pôde ser identificado. Ela não libera espaço: o indicador "Espaço autorizado para limpeza" é sempre zero.

A tela abre em **Ferramentas do Windows → Diagnóstico → Auditoria do Windows Installer**.

## 2. Arquitetura

O projeto continua o mesmo: Go + Wails v3 no backend, React + Ant Design + AG Grid + AG Charts na interface. Nenhuma dependência nova foi adicionada.

| Parte | Arquivo | O que faz |
|---|---|---|
| Proteção | `internal/core/protect.go` | Lista das pastas críticas, normalização de caminhos, verificação do caminho real e as funções equivalentes para os scripts PowerShell. |
| Chamadas ao Windows | `internal/core/msiapi.go` | Interface `msiAPI` e a implementação que chama a `msi.dll`. É o único lugar que fala com a API do Windows Installer. |
| Inventário | `internal/core/msiinventory.go` | Fontes de dados (`MsiSource`): a API oficial e o Registro. Cada fonte devolve os registros e o **estado da coleta** (completa, parcial, falhou). |
| Classificação | `internal/core/msiaudit.go` | Lê a pasta, cruza com o inventário, classifica cada item com a evidência e calcula os indicadores. |
| Relatórios | `internal/core/msireport.go` | Geração do CSV e do JSON. |
| Serviço | `app.go` | `StartMsiAudit`, `CancelMsiAudit`, `GetMsiAuditResult`, `ExportMsiAudit`, `GetProtectedDirs`. O andamento chega pelos eventos `msi:progress` e `msi:done`. |
| Tela | `frontend/src/views/MsiView.tsx` | Indicadores, gráficos, lista com filtros, detalhes e exportação. Usa os componentes que já existiam (`Section`, `Kpis`, `Grid`, `SizeBars`). |

Decisões:

- **Sem item novo no menu lateral.** A especificação pede a opção no menu de ferramentas/diagnóstico; a tela abre de dentro de Ferramentas do Windows, que fica marcada no menu enquanto ela está aberta.
- **Duas fontes independentes.** A API oficial e o Registro são lidos separadamente; quando discordam, o item vira "Inconsistente" em vez de o Raio-X escolher um lado.
- **Interfaces para teste.** `msiAPI`, `msiRegReader` e `MsiSource` permitem simular o Windows nos testes, sem tocar em instalações reais.
- **Cancelamento por `context`.** A análise roda em segundo plano; a interface não trava e o botão "Cancelar análise" interrompe a leitura.
- **Mesma thread do sistema.** A enumeração da `msi.dll` roda numa goroutine presa à thread (`runtime.LockOSThread`), como a documentação da API exige.
- **Agrupamento por produto** é feito com uma segunda visão da lista (um produto por linha, com "Ver os itens"), porque a edição gratuita do AG Grid não tem agrupamento de linhas.
- **Sem elevação.** O aplicativo continua rodando sem administrador; o que o Windows negar é informado como limite da análise.

## 3. APIs utilizadas

Somente leitura, da `msi.dll`:

- `MsiEnumProductsExW` e `MsiGetProductInfoExW` (produtos): `LocalPackage`, `InstalledProductName`, `Publisher`, `VersionString`, `Transforms`.
- `MsiEnumPatchesExW` e `MsiGetPatchInfoExW` (atualizações): `LocalPackage`, `State`, `Transforms`.

Contextos cobertos: por computador, por usuário gerenciado e por usuário não gerenciado; usuário atual e, quando o Windows permite, todos os usuários (`S-1-1-0`). Estados de atualização: aplicada, substituída, obsoleta e registrada.

Fonte complementar, também só leitura: `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Installer\UserData\<SID>\Products` e `...\Patches` (visão de 64 bits). Essa chave guarda as instalações de todos os usuários, então cobre o que a API não mostra sem administrador.

**Não é usado:** `Win32_Product` (WMI). Essa consulta pode disparar verificação e reparo dos programas instalados.

Referências oficiais (também abertas pelo botão "Orientações da Microsoft"):

- <https://learn.microsoft.com/pt-br/troubleshoot/windows-client/application-management/missing-windows-installer-cache>
- <https://learn.microsoft.com/en-us/windows/win32/msi/inventory-products-and-patches->
- <https://learn.microsoft.com/en-us/windows/win32/msi/installer-function-reference>

## 4. Critérios de classificação

| Classificação | Quando |
|---|---|
| **Vinculado** | Uma fonte registra o arquivo como cópia local de um produto ou de uma atualização, como transformação (`.mst`), ou a pasta leva o código de um produto ou patch do inventário. |
| **Protegido** | Faz parte da estrutura do próprio Windows Installer (por exemplo `$PatchCache$`). |
| **Possível órfão** | Pacote `.msi`/`.msp`/`.mst` ou pasta com código de produto sem nenhuma referência **e** todas as fontes foram lidas por completo. |
| **Indeterminado** | Não dá para concluir: arquivos que o inventário não registra (temporários, `.rmi`, etc.), itens que não puderam ser lidos, ou itens sem referência quando alguma fonte ficou incompleta. |
| **Inconsistente** | As fontes discordam sobre o item. |
| **Referência ausente** | O inventário registra um arquivo que não existe no disco. Para atualizações já substituídas ou obsoletas o motivo informa que isso costuma ser normal. |

Regras fixas:

- "Possível órfão" só aparece com cobertura completa. Coleta parcial, falha de fonte ou cancelamento rebaixam esses itens para "Indeterminado" e a tela mostra "Análise não conclusiva".
- Idade, extensão, tamanho e nome **nunca** são usados sozinhos como prova de que um arquivo sobra.
- Um arquivo sem referência nunca é tratado como seguro para excluir.
- Toda classificação guarda a **evidência** (de onde veio a ligação) e o **motivo** em linguagem simples.
- Um arquivo usado por vários produtos é contado uma vez nos totais; no gráfico por produto o tamanho é dividido entre eles.

## 5. Política de proteção

Pastas protegidas (os caminhos reais são perguntados ao Windows; nada supõe a unidade `C:`):

- `%WINDIR%\Installer`
- `%WINDIR%\WinSxS`
- `%WINDIR%\System32`
- `%WINDIR%\SysWOW64`
- `%WINDIR%\servicing`
- `%WINDIR%\System32\DriverStore`
- `%ProgramData%\Package Cache`
- `System Volume Information` (na raiz de toda unidade)
- `Recovery` (na unidade do Windows)

A lista completa, com o caminho deste computador, aparece em **Configurações → Pastas críticas do Windows**.

Como a regra é aplicada:

1. **Um serviço só** (`Protection`): todas as telas consultam o mesmo lugar.
2. **Comparação de caminho** tolerante a maiúsculas e minúsculas, barras invertidas ou normais, `..`, prefixos `\\?\` e `\\.\`, pontos e espaços no fim do nome e fluxos alternativos (`nome:fluxo`).
3. **Caminho real**: antes de apagar ou mover, o destino verdadeiro é resolvido (`GetFinalPathNameByHandle`), o que pega junctions, links simbólicos e nomes curtos (8.3). Se não der para resolver, a operação é recusada.
4. **Bloqueio nos pontos mais baixos**: as funções que de fato mandam para a Lixeira ou movem (`shellRecycle`, `shellRecycleMany`, `recycleBatch`, `moveNoReplace`) recusam o pedido. Assim uma tela nova não consegue esquecer a regra.
5. **Pasta-mãe**: apagar ou mover uma pasta que contém uma pasta crítica também é recusado.
6. **Scripts com administrador**: os scripts PowerShell de limpeza levam as mesmas regras (`Test-RxProtected`, `Send-RxBin`) e conferem de novo dentro da janela elevada. Administrador não libera nada.
7. **Na hora de executar**: a checagem é refeita logo antes de cada passo, então trocar a pasta por um link depois da prévia não funciona.

Nas outras telas, as pastas críticas continuam aparecendo nas análises de espaço, com cadeado e explicação; não entram no espaço recuperável, não podem ser selecionadas e não são removidas nem por meio de uma pasta-mãe. Em Arquivos inúteis, o que estiver dentro delas aparece com a situação "Pasta crítica".

As ferramentas do próprio Windows (Limpeza de Disco, DISM) continuam sendo o caminho oficial para o Windows enxugar o WinSxS; elas não são do Raio-X e não foram alteradas.

## 6. Ações da tela

Só estas: Iniciar análise, Cancelar análise, Atualizar diagnóstico, Visualizar detalhes, Copiar caminho, Abrir localização do arquivo, Exportar CSV, Exportar JSON e Consultar orientações oficiais da Microsoft.

Não existe exclusão, movimentação, quarentena nem alteração de permissões.

## 7. Limitações

- **Sem administrador**, a API não lista instalações feitas só para outros usuários. O Registro cobre esses casos, e a tela informa a limitação em "Fontes consultadas e limites".
- A análise olha o **primeiro nível** da pasta; subpastas entram somadas (tamanho e quantidade de arquivos). Links e junctions não são seguidos.
- O conteúdo dos pacotes não é aberto. A ligação vem só do inventário do Windows.
- Uma referência não encontrada não prova que o arquivo sobra: instaladores podem guardar dados que essas fontes não mostram.
- Apagar uma pasta comum que contém um **link** para uma pasta crítica não é bloqueado pela presença do link: o Windows remove só o link, sem entrar no destino. A exclusão de qualquer coisa *dentro* da pasta crítica, por qualquer caminho, é bloqueada.
- O relatório exporta todos os itens, não só os filtrados na tela.

## 8. Permissões

O Raio-X roda com as permissões da sessão do usuário. A auditoria não pede elevação: lê a pasta do cache, a `msi.dll` e a chave `HKLM\...\Installer\UserData`, que usuários comuns conseguem ler. O que o Windows negar é contado e mostrado como "não pôde ser analisado".

## 9. Como validar

Automático:

```powershell
go test ./internal/... -count=1
```

```powershell
npm --prefix frontend test
```

Só a proteção e a auditoria, com os nomes dos testes:

```powershell
go test ./internal/core -run "TestProtect|TestMsi" -count=1 -v
```

Manual (versão candidata, sem trocar o executável em uso):

```powershell
.\build-windows.ps1 -Version 2.5.0-rc.1 -OutFile build\bin\homologacao\RaioXDoDisco-2.5.0-rc.1.exe
```

Roteiro:

1. Feche o Raio-X que estiver aberto e abra o executável da pasta `build\bin\homologacao`. Em **Sobre**, a versão deve ser 2.5.0-rc.1.
2. **Ferramentas do Windows → Diagnóstico → Auditoria do Windows Installer → Iniciar análise.** Confira o aviso de cobertura, os oito indicadores e os quatro gráficos.
3. Use a pesquisa e os filtros (classificação, extensão, fabricante, tamanho) e "Agrupar por produto".
4. Abra os detalhes de um item (ícone do olho) e confira o motivo e as evidências.
5. Exporte CSV e JSON e abra os arquivos.
6. Em **Análise de espaço**, analise `C:\Windows`: Installer, WinSxS e System32 aparecem como pastas críticas.
7. Em **Configurações**, confira a lista "Pastas críticas do Windows".
8. Refaça uma limpeza que já usava (por exemplo Arquivos inúteis) para confirmar que tudo continua igual.

Prévia no navegador, com dados simulados: `npm --prefix frontend run mock`.

## 10. Evidências dos testes

Nenhum teste apaga, move ou modifica arquivos reais do Windows Installer: a proteção é testada com um "Windows de mentira" numa pasta temporária, e a auditoria com fontes simuladas. O único teste que toca o computador de verdade (`TestMsiLiveReadOnly`) só lê e confere, no fim, que a pasta não mudou.

| # | Cenário | Teste |
|---|---|---|
| 1 | Arquivo MSI vinculado | `TestMsiAuditClassifies` |
| 2 | Arquivo MSP vinculado | `TestMsiAuditClassifies` |
| 3 | Arquivo sem referência | `TestMsiAuditClassifies` |
| 4 | Arquivo compartilhado por vários produtos | `TestMsiAuditClassifies` |
| 5 | Referência para arquivo ausente | `TestMsiAuditClassifies` |
| 6 | Execução sem administrador | `TestMsiAPIWithoutAdmin` |
| 7 | Falha de leitura do Registro | `TestMsiRegistrySource`, `TestMsiAuditIncompleteInventoryBlocksOrphan` |
| 8 | Enumeração parcial de produtos | `TestMsiAPIPartialEnumeration` |
| 9 | Enumeração parcial de patches | `TestMsiAPIPartialEnumeration` |
| 10 | Cancelamento da varredura | `TestMsiAuditCancel` |
| 11 | Tentativa de excluir pasta protegida | `TestProtectBlocksDirectDelete` |
| 12 | Caminhos alternativos | `TestProtectAlternatePaths` |
| 13 | Operação em pasta-mãe | `TestProtectParentFolders` |
| 14 | Junctions e links simbólicos | `TestProtectJunctionsAndSymlinks`, `TestMsiAuditReadOnlyAndLinks` |
| 15 | Caminho trocado entre a validação e a execução | `TestProtectPathSwappedAfterValidation` |
| 16 | Windows em unidade diferente de C: | `TestProtectWindowsOnAnotherDrive` |
| 17 | Arquivos protegidos fora do espaço recuperável | `TestProtectedNotRecoverable` |
| 18 | Inventário incompleto impede "possível órfão" | `TestMsiAuditIncompleteInventoryBlocksOrphan` |

Outros: `TestMsiAuditConflict` (fontes que discordam), `TestMsiPackedGUID` (códigos do Registro), `TestMsiReports` (CSV e JSON), `TestProtectPowerShellGuard` (regras dentro dos scripts).

Resultado em 02/12/2026 (Windows 11 Pro, sem administrador):

- `go test ./internal/... -count=1`: **ok** (82 s).
- Proteção e auditoria: **19 de 19 testes passaram**.
- `go vet ./...` e `staticcheck`: sem avisos.
- Interface: `tsc` sem erros; `vitest`: **59 de 59 testes**.
- Leitura real deste computador (`TestMsiLiveReadOnly`): 1.256 itens, 1.474 arquivos, 4,7 GB em cerca de 0,3 s; 109 produtos e 40 atualizações pela API, 148 registros pelo Registro; cobertura completa (3 de 3 fontes). Vinculado: 261 itens (4 GB). Protegido: 1 (599,6 MB). Possível órfão: 35 (60,9 MB). Indeterminado: 959 (555,6 KB). Referência ausente: 37. A pasta estava igual antes e depois.

Conferência na janela da versão candidata 2.5.0-rc.1 (02/12/2026, sem administrador): a tela abriu por Ferramentas do Windows → Diagnóstico, a análise mostrou os mesmos números da leitura acima, os quatro gráficos e as três fontes apareceram, o filtro "Possível órfão" listou 35 itens, os detalhes mostraram o motivo e as evidências, e os relatórios CSV (1.293 linhas, 13 colunas) e JSON (1.293 itens, 107 produtos, espaço autorizado para limpeza = 0) foram gravados e conferidos. Configurações listou as pastas críticas com os caminhos deste computador.

## 11. Histórico das alterações

**2.5.0 (02/12/2026)**

- Versão candidata 2.5.0-rc.1 homologada, sem mudanças. O `build\bin\RaioXDoDisco.exe` passa a ser a 2.5.0.

**2.5.0-rc.1 (candidata, 02/12/2026)**

- Novo: proteção central das pastas críticas do Windows, aplicada em todas as exclusões e movimentações (inclusive nos scripts com administrador).
- Novo: tela Auditoria do Windows Installer, com indicadores, gráficos, filtros, detalhes e exportação em CSV e JSON.
- Análise de espaço, mapa e Arquivos inúteis marcam as pastas críticas com cadeado; Configurações lista essas pastas.
- `build-windows.ps1` aceita `-Version` e `-OutFile`, para gerar uma versão candidata sem substituir o executável em uso.
