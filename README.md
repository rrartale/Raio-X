# Raio-X do Disco

Aplicativo desktop para Windows 11 (64 bits) que mostra quanto espaço os HDs e SSDs estão usando, o que ocupa mais espaço e o que pode ser organizado ou mandado para a Lixeira com segurança.

Backend em Go e janela com [Wails v3](https://v3.wails.io). A interface é feita em React + TypeScript (Vite), com [Ant Design](https://ant.design) para os componentes, [AG Grid](https://www.ag-grid.com) para as tabelas grandes (ordenação, rolagem virtual e seleção) e [AG Charts](https://www.ag-grid.com/charts/) para os gráficos. Tudo está em português do Brasil, com tema claro e escuro (alternância no rodapé do menu) e ícone próprio.

## Funcionalidades

| Área | O que faz |
|---|---|
| **Início** | Tela de abertura. Mostra o que cada área faz (um clique leva até ela), as promessas de segurança e os atalhos de teclado (Alt+1…9 e Alt+0 trocam de tela na ordem do menu, Ctrl+F pesquisa e F5 atualiza). A tela **Sobre** fica com a versão, as informações do computador e as pastas de dados. |
| **Unidades** | Lista letra, nome, sistema de arquivos, capacidade, uso e espaço livre. Mostra **HD** ou **SSD** (e o barramento, como NVMe ou SATA) quando o Windows informa o tipo (`IOCTL_STORAGE_QUERY_PROPERTY`, sem precisar de administrador). Nos demais casos mostra “Tipo não identificado”. |
| **Análise de espaço** | Analisa uma unidade inteira ou uma pasta em modo de leitura, usando o seletor do Windows ou o campo de caminho (dica: `D:\Projetos`). Durante a análise mostra a pasta atual, os arquivos examinados, o volume encontrado e um botão para cancelar. Se a análise for interrompida, o resultado aparece marcado como parcial. Também lista as pastas sem permissão de leitura. O gráfico mostra as 10 maiores pastas do nível atual e permite clicar para explorar. A tabela traz os 5.000 maiores arquivos, com pesquisa, ordenação por tamanho ou data, filtro por extensão, cópia do caminho e “abrir local no Explorador”. Há também a distribuição por categoria. |
| **Programas instalados** | Lista os programas tradicionais (registro do Windows `Uninstall` em HKLM 64/32 bits e HKCU, com os mesmos filtros de Configurações › Aplicativos) e os apps da Microsoft Store (gerenciador de pacotes do Windows, sem frameworks nem pacotes de recurso). Mostra nome, editor, versão, tipo, arquitetura, escopo, **data de instalação**, **data de atualização** e tamanho. Tem pesquisa, filtro por tipo e por período (“instalados ou atualizados em 7/30/90 dias”), ordenação e a opção de mostrar componentes do Windows. A data de instalação é a que o instalador gravou. Quando ela falta, aparece uma estimativa (selo “estimada”) pela criação da pasta do programa ou pelo registro. A atualização é a última gravação do programa no registro. Se muitos programas foram regravados no mesmo dia (por exemplo, numa atualização do Windows), essa data é descartada. O botão “Medir tamanhos que faltam” soma a pasta de instalação (somente leitura), mas não mede pastas genéricas, como Arquivos de Programas inteira. “Desinstalar” abre, depois de uma confirmação, o **desinstalador oficial** do programa. O comando é relido do registro no momento do clique, e o próprio Windows pede a permissão de administrador. Para apps da Store, abre Configurações › Aplicativos.<br>**Sobras após desinstalar:** antes de abrir o desinstalador, o aplicativo guarda nome, editor, pasta de instalação e pasta do desinstalador. Esses dados ficam em “Desinstalações recentes”, mesmo depois de fechar o app. “Procurar sobras” relê a lista de programas e procura, sem alterar nada:<br>• a pasta de instalação que ficou;<br>• pastas com o nome do programa (ou `Editor\Programa`) em AppData (Roaming, Local, LocalLow, Programs), no menu Iniciar, em Arquivos de Programas e em ProgramData;<br>• atalhos (.lnk) na Área de Trabalho e no menu Iniciar que apontam para o programa;<br>• chaves em `HKCU\Software` e `HKLM\Software` e a entrada de desinstalação que ficou para trás.<br>Para evitar falsos positivos, o aplicativo ignora nomes genéricos ou curtos e pastas compartilhadas com outro programa instalado, como a pasta do editor ou a do Chrome para apps web. Ele também preserva itens alterados depois da desinstalação, que provavelmente estão em uso. Nada vem marcado. Pastas e atalhos do seu perfil vão para a **Lixeira**. Chaves de `HKCU` são exportadas para `%APPDATA%\RaioXDoDisco\registro\*.reg` antes de serem apagadas, e o “Desfazer” as reimporta. Itens do sistema (Arquivos de Programas, ProgramData, HKLM) exigem administrador e ficam só listados, com “Abrir no Explorador”. Se o programa ainda estiver instalado, nada pode ser removido. |
| **Pastas de projetos** | Procura **somente** os nomes marcados na tela (nome exato), em quatro grupos que podem ser ligados ou desligados. A escolha fica salva para as próximas vezes:<br>• **Dependências e builds:** `node_modules`, `.next`, `dist`, `build`, `target`, `.venv`, `venv`, `.nuxt`, `.output`, `.svelte-kit`, `obj` (.NET), `.tox`, `bin`, `vendor` e `out`. A pasta `bin` só é aceita ao lado de um projeto .NET (`.csproj`/`.fsproj`/`.vbproj`) e sem scripts. A pasta `vendor` só é aceita quando é gerenciada pelo Composer (`composer.lock` + `vendor\autoload.php`), pelo Bundler (`Gemfile.lock` + `vendor\bundle`) ou pelo Go (`go.mod` + `vendor\modules.txt`). A pasta `out` só é aceita ao lado de um projeto que gera essa saída (`next.config.*`, `forge.config.*`, `package.json`, `tsconfig.json`, `*.iml`, `build.gradle(.kts)` ou `pom.xml`) e sem scripts ou código-fonte. Fora desses casos, elas ficam no diagnóstico.<br>• **Configurações de IDE:** `.idea` (JetBrains). Só é aceita quando tem `workspace.xml`, `modules.xml` ou `misc.xml` e nenhum arquivo versionado no Git. O IDE recria a pasta ao abrir o projeto, mas as configurações locais (execuções, layout) se perdem, por isso ela fica fora da seleção automática de 90 dias.<br>• **Caches de ferramentas:** `.turbo`, `__pycache__`, `.cache`, `.parcel-cache`, `.vite`, `.angular`, `.pytest_cache`, `.mypy_cache`, `.ruff_cache`, `.gradle`, `.dart_tool`, `coverage` e `.nyc_output`.<br>• **Temporários:** `tmp`, `temp`, `.tmp` e `.temp`. Só são oferecidos dentro de um projeto reconhecido e quando não têm código-fonte, documentos ou dados pessoais (PDF, Office, imagens, vídeos, `.env`, chaves…) nem arquivos versionados. Caso contrário, ficam no diagnóstico.<br>O aplicativo nunca entra em uma dessas pastas, para não listar `tmp` dentro de `node_modules`. Pastas marcadas com o padrão `CACHEDIR.TAG` são reconhecidas como cache. Valida o contexto de cada pasta: arquivo de projeto ao lado, `pyvenv.cfg` no caso do `.venv`, só `.pyc` no `__pycache__`, nenhum arquivo versionado no Git (lido direto do `.git/index`) e nenhum arquivo com cara de código-fonte. Também calcula a idade do projeto sem contar os artefatos. Mostra o total recuperável, o gráfico dos 10 projetos que mais ocupam espaço (sem contar pastas aninhadas em dobro), filtros, ordenação, “Selecionar projetos parados há mais de 90 dias”, os selos “Em uso recente” e “Idade indeterminada” e o botão dinâmico “Mandar N pastas para a Lixeira (X GB estimados)”. As pastas duvidosas aparecem só no diagnóstico, com o motivo. |
| **Sobras de repositório** | Analisa a pasta principal de um projeto Git e lista o que sobrou em volta dele: **worktrees** (dentro da pasta e registrados fora dela), pastas e arquivos **ignorados pelo Git**, **clones temporários**, arquivos **não versionados** e sobras na pasta **Temp** com o nome do projeto. O Git é chamado só com comandos de leitura (`--no-optional-locks`), e links e junctions nunca são seguidos. Cada item recebe uma recomendação com o motivo:<br>• **Pode apagar:** worktree sem alterações e com o commit atual já em `main`/`origin/main` ou numa branch remota; clone sem alterações cujos arquivos já existem no repositório principal; clone interrompido (`.git` sem `HEAD`); temporários antigos.<br>• **Recriável:** dependências, caches, saídas de build, cópias para voltar versão e resultados de testes.<br>• **Você decide:** pastas citadas nos documentos versionados (provável evidência de teste), dados ou backups locais, itens alterados nas últimas 24 horas e worktrees fora da pasta do projeto, que podem ser de outra ferramenta.<br>• **Manter:** worktree ou clone com alterações sem commit ou commits exclusivos, segredos (`.env`, chaves), banco PostgreSQL em uso e arquivos novos ainda não adicionados ao Git. Não podem ser selecionados.<br>Mostra os totais por recomendação, o uso e o limite da Lixeira, filtros, “Selecionar o que é seguro” (só *Pode apagar* e *Recriável*) e o botão “Mandar N itens para a Lixeira”. Antes do envio, cada item é conferido de novo (worktree que ganhou alteração é preservado). O envio para antes de a Lixeira estourar o limite, porque o Windows apagaria em definitivo os itens mais antigos dela, e deixa o resto como pendente. Depois de enviar worktrees, o registro deles é limpo com `git worktree prune`; as branches continuam no repositório. Sem o Git instalado, a análise só mede e lista: worktrees e clones ficam como *Manter*. |
| **Organizar pasta** | Lista os arquivos diretamente na pasta e gera uma proposta local e offline de subpastas (Boletos, Notas fiscais, Comprovantes, Prints, Planilhas, Instaladores, Fotos, Vídeos, Documentos…). A prévia é completa e editável, arquivo por arquivo, com origem e destino. Conflitos de nome exigem uma resolução (renomear o arquivo que chega ou não mover), e o arquivo existente nunca é substituído. Os duplicados são identificados por nome e tamanho e confirmados por SHA-256, calculado só quando você pede; a cópia preservada é indicada e o envio à Lixeira vem desmarcado. A execução só acontece depois de uma confirmação com a contagem, por exemplo “Mover 26 arquivos e enviar 3 duplicados à Lixeira”. Opcionalmente, pede sugestões ao Claude, como explicado abaixo. |
| **Histórico e desfazer** | Cada passo concluído é gravado em `%APPDATA%\RaioXDoDisco\operacoes\*.jsonl`, com `fsync` a cada passo. O “Desfazer” devolve os arquivos movidos mesmo depois de fechar e reabrir o aplicativo. Se o caminho original estiver ocupado, os dois arquivos são preservados e o devolvido recebe “(restaurado)” no nome. Também mostra como restaurar pela Lixeira os itens enviados para ela. |

### Proteções

- Usa só as permissões da sessão do Windows. Quando o acesso a uma pasta é negado, o aplicativo explica o motivo e encerra a operação sobre ela.
- A raiz do disco só é aceita para diagnóstico. Para mover arquivos ou enviar à Lixeira é preciso escolher uma pasta de trabalho, e o backend recusa a **raiz do disco**, a **pasta do Windows e as subpastas dela**, a **pasta de perfil inteira** (e as ancestrais dela, como `C:\Users`), além de **Arquivos de Programas** e **ProgramData**. O caminho real também é verificado com `GetFinalPathNameByHandle`. Se você analisar uma pasta bloqueada em “Pastas de projetos” (como `C:\Users`), o diagnóstico aparece normalmente e o aplicativo sugere as subpastas permitidas mais altas onde os projetos estão, como `C:\Users\voce\OneDrive\Dev`. Um clique limita a limpeza a essa subpasta, sem refazer a busca.
- As modificações ficam restritas à pasta de trabalho. A origem e o destino são validados no backend durante a prévia e de novo logo antes de cada passo. Destinos com `..`, caminho absoluto, `:`, nomes reservados ou que passem por um link, junction ou ponto de montagem são recusados.
- Durante a varredura, links simbólicos, junctions e pontos de montagem são ignorados. As pastas do OneDrive continuam sendo lidas normalmente.
- Antes de cada passo, o aplicativo confere tamanho, data e ID do arquivo no NTFS. Se algo foi alterado, removido ou substituído depois da prévia, o item é preservado e o motivo é informado. No caso das pastas de projetos, também confere o ID e a data da pasta e revalida o contexto e o Git.
- O envio à Lixeira usa a API do Shell (`SHFileOperationW` com `FOF_ALLOWUNDO | FOF_WANTNUKEWARNING | FOF_NO_CONNECTED_ELEMENTS`). Antes do envio, o aplicativo verifica se o volume é um disco fixo, se tem Lixeira (`SHQueryRecycleBinW`), se `NukeOnDelete` está desativado e se o item cabe na capacidade máxima da Lixeira. Se alguma dessas condições falhar, o item fica onde está e o motivo é mostrado.
- A interface continua respondendo em pastas grandes: a varredura roda em paralelo em segundo plano, o progresso chega por eventos e as tabelas são paginadas.

### Integração com o Claude (opcional)

Em **Configurações**, cole uma chave de API criada com a sua conta em `console.anthropic.com`. A chave fica gravada protegida pela DPAPI do Windows, e só o seu usuário consegue lê-la. A cada pedido de sugestões, o aplicativo mostra exatamente o que será enviado (**apenas nomes e tipos de arquivo**) e só envia depois que você marca a autorização. O andamento aparece por lotes, e o pedido pode ser cancelado. A organização local continua funcionando offline.

## Estrutura

```
main.go, app.go              janela Wails v3 e serviço com os métodos chamados pela interface
internal/core/               lógica (Windows): varredura, unidades, proteções, projetos, programas,
                             sobras, índice do Git, sobras de repositório (git.exe), organização, duplicados, Lixeira, registro/desfazer, Claude
internal/core/*_test.go      testes com pastas temporárias reais
frontend/src/                interface React (telas em views/, tabelas e gráficos em components/)
frontend/src/api/            acesso ao backend: wails.ts (real) e mock.ts (dados simulados)
frontend/bindings/           métodos e tipos gerados por `wails3 generate bindings`
frontend/dist/               interface compilada pelo Vite (embutida no .exe)
tools/genicon/               gera build/appicon.png e build/windows/icon.ico (desenho em código)
build/windows/               ícone, manifesto e dados de versão do .exe
build-windows.ps1            testes + bindings + interface + executável
```

## Como compilar (Windows 11 64 bits)

Pré-requisitos: Go 1.27 ou mais recente, Node.js 22 ou mais recente e o runtime WebView2, que já vem no Windows 11. O script instala o Wails CLI v3 se ele estiver faltando.

```powershell
.\build-windows.ps1
```

O script gera `build\bin\RaioXDoDisco.exe`, o aplicativo portátil. Não precisa de instalação: basta copiar e executar. Para ter um atalho, clique com o botão direito no arquivo e escolha “Fixar no Iniciar”.

Para fazer cada etapa manualmente:

```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
go run ./tools/genicon                                   # só se quiser regenerar o ícone
go test ./internal/... -count=1
wails3 generate bindings -clean=true -ts -i -d frontend/bindings
npm --prefix frontend install
npm --prefix frontend run build
cd build; wails3 generate syso -arch amd64 -icon windows/icon.ico -manifest windows/wails.exe.manifest -info windows/info.json -out ../wails_windows_amd64.syso; cd ..
go build -tags production -trimpath -buildvcs=false -ldflags="-w -s -H windowsgui" -o build\bin\RaioXDoDisco.exe .
Remove-Item *.syso
```

> Os testes usam pastas temporárias. Quatro itens pequenos de teste (um deles, um worktree do Git) são realmente enviados à sua Lixeira, porque isso valida a API nativa. Uma chave de teste (`HKCU\Software\ZetaApp…`) é criada, apagada, restaurada e removida no fim.

### Prévia da interface no navegador

`npm --prefix frontend run mock` abre a interface em `http://localhost:9246` com um backend simulado (`frontend/src/api/mock.ts`). Nenhum arquivo, programa ou chave do registro é lido ou alterado nesse modo.

O histórico do “Desfazer” e as configurações ficam em `%APPDATA%\RaioXDoDisco`.