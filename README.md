# Raio-X do Disco

Aplicativo desktop para Windows 11 (64 bits) que mostra quanto espaço os HDs e SSDs estão usando, o que ocupa mais espaço e o que pode ser organizado ou mandado para a Lixeira com segurança.

Backend em Go e janela com [Wails v3](https://v3.wails.io). A interface é feita em React + TypeScript (Vite), com [Ant Design](https://ant.design) para os componentes, [AG Grid](https://www.ag-grid.com) para as tabelas grandes (ordenação, rolagem virtual e seleção) e [AG Charts](https://www.ag-grid.com/charts/) para os gráficos. Tudo está em português do Brasil, com tema claro e escuro (alternância no rodapé do menu) e ícone próprio.

## Funcionalidades

| Área | O que faz |
|---|---|
| **Início** | Tela de abertura. Assim que ela aparece, as outras telas são carregadas em segundo plano (programas, inicialização, limpeza do sistema, ferramentas, histórico), para já estarem prontas quando forem abertas (dá para desligar em Configurações); as buscas que dependem de um clique continuam esperando por ele. Mostra o que cada área faz (um clique leva até ela), as promessas de segurança e os atalhos de teclado (Alt+1…9 e Alt+0 trocam entre as telas principais, Ctrl+F pesquisa, F5 atualiza e F1 abre a ajuda). |
| **Ajuda (todas as telas)** | O botão “Ajuda” no canto de cima (ou a tecla F1) abre um painel com a explicação completa da tela aberta: para que serve, passo a passo, o que significa cada coisa, o que muda no computador e dicas. Os textos ficam em `frontend/src/lib/help.ts`. |
| **Unidades** | Lista letra, nome, sistema de arquivos, capacidade, uso e espaço livre. Mostra **HD** ou **SSD** (e o barramento, como NVMe ou SATA) quando o Windows informa o tipo (`IOCTL_STORAGE_QUERY_PROPERTY`, sem precisar de administrador). Nos demais casos mostra “Tipo não identificado”. |
| **Análise de espaço** | Analisa uma unidade inteira ou uma pasta em modo de leitura, usando o seletor do Windows ou o campo de caminho (dica: `D:\Projetos`). Durante a análise mostra a pasta atual, os arquivos examinados, o volume encontrado e um botão para cancelar. Se a análise for interrompida, o resultado aparece marcado como parcial. Também lista as pastas sem permissão de leitura. O gráfico mostra as 10 maiores pastas do nível atual e permite clicar para explorar. A tabela traz os 5.000 maiores arquivos, com pesquisa, ordenação por tamanho ou data, filtro por extensão, cópia do caminho e “abrir local no Explorador”. Há também a distribuição por categoria. As pastas podem ser vistas em barras (as 10 maiores) ou num **mapa**: cada bloco é uma pasta, a área é o espaço ocupado, pastas grandes aparecem abertas com as de dentro (até três níveis) e um clique entra na pasta. |
| **Programas instalados** | Lista os programas tradicionais (registro do Windows `Uninstall` em HKLM 64/32 bits e HKCU, com os mesmos filtros de Configurações › Aplicativos) e os apps da Microsoft Store (gerenciador de pacotes do Windows, sem frameworks nem pacotes de recurso). Mostra nome, editor, versão, tipo, arquitetura, escopo, **data de instalação**, **data de atualização** e tamanho. Tem pesquisa, filtro por tipo e por período (“instalados ou atualizados em 7/30/90 dias”), ordenação e a opção de mostrar componentes do Windows. A data de instalação é a que o instalador gravou. Quando ela falta, aparece uma estimativa (selo “estimada”) pela criação da pasta do programa ou pelo registro. A atualização é a última gravação do programa no registro. Se muitos programas foram regravados no mesmo dia (por exemplo, numa atualização do Windows), essa data é descartada. O botão “Medir tamanhos que faltam” soma a pasta de instalação (somente leitura), mas não mede pastas genéricas, como Arquivos de Programas inteira. “Desinstalar” abre, depois de uma confirmação, o **desinstalador oficial** do programa. O comando é relido do registro no momento do clique, e o próprio Windows pede a permissão de administrador. Para apps da Store, abre Configurações › Aplicativos.<br>**Sobras após desinstalar:** antes de abrir o desinstalador, o aplicativo guarda nome, editor, pasta de instalação e pasta do desinstalador. Esses dados ficam em “Desinstalações recentes”, mesmo depois de fechar o app. “Procurar sobras” relê a lista de programas e procura, sem alterar nada:<br>• a pasta de instalação que ficou;<br>• pastas com o nome do programa (ou `Editor\Programa`) em AppData (Roaming, Local, LocalLow, Programs), no menu Iniciar, em Arquivos de Programas e em ProgramData;<br>• atalhos (.lnk) na Área de Trabalho e no menu Iniciar que apontam para o programa;<br>• chaves em `HKCU\Software` e `HKLM\Software` e a entrada de desinstalação que ficou para trás.<br>Para evitar falsos positivos, o aplicativo ignora nomes genéricos ou curtos e pastas compartilhadas com outro programa instalado, como a pasta do editor ou a do Chrome para apps web. Ele também preserva itens alterados depois da desinstalação, que provavelmente estão em uso. Nada vem marcado. Pastas e atalhos do seu perfil vão para a **Lixeira**. Chaves de `HKCU` são exportadas para `%APPDATA%\RaioXDoDisco\registro\*.reg` antes de serem apagadas, e o “Desfazer” as reimporta. Itens do sistema (Arquivos de Programas, ProgramData, HKLM) exigem administrador e ficam só listados, com “Abrir no Explorador”. Se o programa ainda estiver instalado, nada pode ser removido. |
| **Inicialização** | Lista o que abre sozinho quando o Windows liga ou quando você entra na conta: valores `Run` do registro (sua conta e computador, 64 e 32 bits), atalhos das pastas Inicializar e tarefas agendadas que disparam ao ligar ou ao entrar (fora das do próprio Windows). Mostra editor, comando, se está aberto agora e quando foi desativado. A chave liga/desliga funciona como no Gerenciador de Tarefas (`StartupApproved`) e é reversível; itens do computador inteiro pedem administrador pelo aviso do Windows. Entradas **inválidas** (que apontam para arquivos apagados) podem ser removidas: o valor do registro ganha uma cópia `.reg` antes e o atalho vai para a Lixeira, e o Histórico desfaz. Serviços de outros fabricantes aparecem só para consulta. |
| **Limpeza do sistema** | Modo híbrido: o Raio-X **mede e explica** (somente leitura) e quem apaga são as ferramentas oficiais do Windows. Mostra as categorias da Limpeza de Disco (temporários, restos de atualização, relatórios de erro, caches…) com o tamanho, a recomendação e o botão “Ver o que ocupa”, que lista as pastas por dentro e separa o que está sem uso há mais de 7 dias (o que a Limpeza de Disco realmente apaga). “Limpar selecionados” roda `cleanmgr /sagerun` e, se marcado, o DISM, com o aviso de administrador só na hora, e mostra o espaço livre antes e depois. Em **Grandes consumidores**: discos virtuais do WSL e do Docker (“Compactar disco”, sem apagar nada do Linux), “Limpar Docker…” (`docker system prune`, volumes nunca são apagados) e o arquivo de hibernação (“Desligar hibernação”). |
| **Limpeza do sistema › Pontos de restauração** | Mostra quanto as cópias de sombra (pontos de restauração) ocupam em cada unidade, o limite configurado (“Uso máximo”), quantas cópias existem e a lista de pontos de restauração com data, descrição e tipo. O Windows só informa isso a administradores, então o botão “Medir” pede a permissão pelo aviso do Windows e roda um script **só de leitura** (`Win32_ShadowStorage`, `Win32_ShadowCopy`, `Get-ComputerRestorePoint`). O resultado fica guardado em `%APPDATA%\RaioXDoDisco\pontos-de-restauracao.json`, para não pedir permissão a cada visita. O Raio-X não apaga pontos de restauração: o botão “Abrir Proteção do Sistema” leva ao lugar onde você diminui o limite (o Windows apaga os mais antigos até caber). |
| **Arquivos inúteis** | Procura, só lendo, nas pastas de dados dos programas (`AppData\Local`, `Roaming` e `LocalLow`) os arquivos que eles deixam para trás e recriam sozinhos quando precisam: **relatórios de falha** (`.dmp`), **logs antigos** (`.log.old`, `.jsonl.old`, `.txt.old`), **temporários esquecidos** (`.tmp` sem alteração há mais de 7 dias) e **diários antigos** de banco de dados (`LOG.old`, de Chrome, Edge, WhatsApp, Teams e outros apps feitos com navegador). Arquivos de Programas e ProgramData também são lidos e aparecem como **Protegido**, porque mexer ali exige administrador. O botão “Limpar os protegidos” pede a permissão só para essa limpeza (o aviso do próprio Windows) e roda um script com os caminhos fixos, guardado em `%APPDATA%\RaioXDoDisco\sistema`. O script confere de novo cada arquivo (mesmo tamanho e data, sem link) antes de mandá-lo para a Lixeira; o que o antivírus ou o programa impedir fica onde está, com o motivo no resumo. Arquivos abertos por um programa aparecem como **Em uso**. Links e junctions não são seguidos. Mostra o total por tipo, o uso da Lixeira, filtros por tipo, situação e programa, pesquisa no caminho e “Selecionar o que pode ir”. Antes do envio à Lixeira, cada arquivo é conferido de novo (mesmo arquivo, mesmo tamanho e data, e não aberto por outro programa). O envio é feito em lotes, para antes de a Lixeira estourar o limite e fica no Histórico. O ganho costuma ser pequeno (dezenas de MB), porque os programas recriam esses arquivos. |
| **Pastas vazias** | Procura, só lendo, dentro de uma pasta de trabalho as pastas sem nenhum arquivo dentro (em nenhum nível). Uma árvore inteira de pastas vazias aparece como um item só, com o número de subpastas. A própria pasta escolhida nunca é oferecida; pastas de controle (`.git`, `.svn`, `.hg`), pastas conhecidas do Windows (Documentos, Imagens…), pastas ocultas do sistema e links contam como conteúdo e nunca entram. As alteradas nos últimos 7 dias ficam de fora de “Selecionar as antigas”. Depois de um envio, as pastas de cima que ficaram sem nada dentro entram na lista como “ficou vazia agora”, já marcadas (a pasta escolhida nunca). Antes do envio, cada pasta é conferida de novo (mesma pasta e ainda vazia); as escolhidas vão para a Lixeira e ficam no Histórico. |
| **Arquivos repetidos** | Procura, só lendo, numa pasta ou numa unidade inteira, arquivos com **exatamente o mesmo conteúdo**, a partir de um tamanho mínimo (100 KB, 1 MB, 10 MB ou 100 MB). Compara primeiro o tamanho (sem ler nada), depois o começo e o fim de cada arquivo e, só para quem continuar igual, o conteúdo inteiro (SHA-256). Hard links não contam como cópia; arquivos só na nuvem (OneDrive) não são lidos, para não serem baixados; pastas de controle e de dependências (`.git`, `node_modules`, `.venv`…), links, arquivos ocultos do sistema e o AppData ficam de fora (o AppData entra se a pasta escolhida for dentro dele). Partes de programas (`.dll` e parecidos), arquivos em pastas protegidas e no AppData aparecem como “Protegido”. Os grupos que mais ocupam vêm primeiro; em cada grupo, o Raio-X sugere qual fica (nome sem marca de cópia, depois o mais antigo, depois o caminho mais curto) e não deixa marcar todos. Antes do envio, compara de novo o conteúdo do arquivo e da cópia que fica; as cópias vão para a Lixeira e ficam no Histórico com o caminho da que ficou. |
| **Pastas de projetos** | Procura **somente** os nomes marcados na tela (nome exato), em quatro grupos que podem ser ligados ou desligados. A escolha fica salva para as próximas vezes:<br>• **Dependências e builds:** `node_modules`, `.next`, `dist`, `build`, `target`, `.venv`, `venv`, `.nuxt`, `.output`, `.svelte-kit`, `obj` (.NET), `.tox`, `bin`, `vendor` e `out`. A pasta `bin` só é aceita ao lado de um projeto .NET (`.csproj`/`.fsproj`/`.vbproj`) e sem scripts. A pasta `vendor` só é aceita quando é gerenciada pelo Composer (`composer.lock` + `vendor\autoload.php`), pelo Bundler (`Gemfile.lock` + `vendor\bundle`) ou pelo Go (`go.mod` + `vendor\modules.txt`). A pasta `out` só é aceita ao lado de um projeto que gera essa saída (`next.config.*`, `forge.config.*`, `package.json`, `tsconfig.json`, `*.iml`, `build.gradle(.kts)` ou `pom.xml`) e sem scripts ou código-fonte. Fora desses casos, elas ficam no diagnóstico.<br>• **Configurações de IDE:** `.idea` (JetBrains). Só é aceita quando tem `workspace.xml`, `modules.xml` ou `misc.xml` e nenhum arquivo versionado no Git. O IDE recria a pasta ao abrir o projeto, mas as configurações locais (execuções, layout) se perdem, por isso ela fica fora da seleção automática de 90 dias.<br>• **Caches de ferramentas:** `.turbo`, `__pycache__`, `.cache`, `.parcel-cache`, `.vite`, `.angular`, `.pytest_cache`, `.mypy_cache`, `.ruff_cache`, `.gradle`, `.dart_tool`, `coverage` e `.nyc_output`.<br>• **Temporários:** `tmp`, `temp`, `.tmp` e `.temp`. Só são oferecidos dentro de um projeto reconhecido e quando não têm código-fonte, documentos ou dados pessoais (PDF, Office, imagens, vídeos, `.env`, chaves…) nem arquivos versionados. Caso contrário, ficam no diagnóstico.<br>O aplicativo nunca entra em uma dessas pastas, para não listar `tmp` dentro de `node_modules`. Pastas marcadas com o padrão `CACHEDIR.TAG` são reconhecidas como cache. Valida o contexto de cada pasta: arquivo de projeto ao lado, `pyvenv.cfg` no caso do `.venv`, só `.pyc` no `__pycache__`, nenhum arquivo versionado no Git (lido direto do `.git/index`) e nenhum arquivo com cara de código-fonte. Também calcula a idade do projeto sem contar os artefatos. Mostra o total recuperável, o gráfico dos 10 projetos que mais ocupam espaço (sem contar pastas aninhadas em dobro), filtros, ordenação, “Selecionar projetos parados há mais de 90 dias”, os selos “Em uso recente” e “Idade indeterminada” e o botão dinâmico “Mandar N pastas para a Lixeira (X GB estimados)”. As pastas duvidosas aparecem só no diagnóstico, com o motivo. |
| **Sobras de repositório** | Analisa a pasta principal de um projeto Git e lista o que sobrou em volta dele: **worktrees** (dentro da pasta e registrados fora dela), pastas e arquivos **ignorados pelo Git**, **clones temporários**, arquivos **não versionados** e sobras na pasta **Temp** com o nome do projeto. O Git é chamado só com comandos de leitura (`--no-optional-locks`), e links e junctions nunca são seguidos. Cada item recebe uma recomendação com o motivo:<br>• **Pode apagar:** worktree sem alterações e com o commit atual já em `main`/`origin/main` ou numa branch remota; clone sem alterações cujos arquivos já existem no repositório principal; clone interrompido (`.git` sem `HEAD`); temporários antigos.<br>• **Recriável:** dependências, caches, saídas de build, cópias para voltar versão e resultados de testes.<br>• **Você decide:** pastas citadas nos documentos versionados (provável evidência de teste), dados ou backups locais, itens alterados nas últimas 24 horas e worktrees fora da pasta do projeto, que podem ser de outra ferramenta.<br>• **Manter:** worktree ou clone com alterações sem commit ou commits exclusivos, segredos (`.env`, chaves), banco PostgreSQL em uso e arquivos novos ainda não adicionados ao Git. Não podem ser selecionados.<br>Mostra os totais por recomendação, o uso e o limite da Lixeira, filtros, “Selecionar o que é seguro” (só *Pode apagar* e *Recriável*) e o botão “Mandar N itens para a Lixeira”. Antes do envio, cada item é conferido de novo (worktree que ganhou alteração é preservado). O envio para antes de a Lixeira estourar o limite, porque o Windows apagaria em definitivo os itens mais antigos dela, e deixa o resto como pendente. Depois de enviar worktrees, o registro deles é limpo com `git worktree prune`; as branches continuam no repositório. Sem o Git instalado, a análise só mede e lista: worktrees e clones ficam como *Manter*. |
| **Organizar pasta** | Lista os arquivos diretamente na pasta e gera uma proposta local e offline de subpastas (Boletos, Notas fiscais, Comprovantes, Prints, Planilhas, Instaladores, Fotos, Vídeos, Documentos…). A prévia é completa e editável, arquivo por arquivo, com origem e destino. Conflitos de nome exigem uma resolução (renomear o arquivo que chega ou não mover), e o arquivo existente nunca é substituído. Os duplicados são identificados por nome e tamanho e confirmados por SHA-256, calculado só quando você pede; a cópia preservada é indicada e o envio à Lixeira vem desmarcado. A execução só acontece depois de uma confirmação com a contagem, por exemplo “Mover 26 arquivos e enviar 3 duplicados à Lixeira”. Opcionalmente, pede sugestões ao Claude, como explicado abaixo. |
| **Histórico e desfazer** | Cada passo concluído é gravado em `%APPDATA%\RaioXDoDisco\operacoes\*.jsonl`, com `fsync` a cada passo. O “Desfazer” devolve os arquivos movidos mesmo depois de fechar e reabrir o aplicativo. Se o caminho original estiver ocupado, os dois arquivos são preservados e o devolvido recebe “(restaurado)” no nome. Também mostra como restaurar pela Lixeira os itens enviados para ela. |
| **Ferramentas do Windows** | Abre, de uma lista fixa, as ferramentas oficiais do Windows em quatro grupos: **Sistema** (Proteção e Restauração do Sistema, Serviços, Agendador de Tarefas, Recursos do Windows, Gerenciador de Dispositivos), **Disco** (Limpeza de Disco, Otimizar Unidades, Gerenciamento de Disco), **Diagnóstico** (Monitor de Recursos, Monitor de Confiabilidade, Visualizador de Eventos, Informações do Sistema, DirectX) e **Reparo** (SFC, DISM, CHKDSK e limpar o cache de DNS, numa janela do Prompt de Comando como administrador). Também cria um ponto de restauração na hora. |
| **Configurações** | Chave opcional da API do Claude (veja abaixo), as opções “Carregar as telas ao abrir” e “Avisar quando houver versão nova” e as regras de proteção. |
| **Sobre** | Versão e commit, informações do computador (Windows, processador, memória, WebView2, se está rodando como administrador) e as pastas de dados do aplicativo, com “Copiar informações” para relatar problemas. “Procurar versão nova” consulta a última versão publicada no GitHub (só lê; nada é baixado nem trocado). Como o repositório é privado, quando a consulta aberta não enxerga as versões o Raio-X usa o programa `gh` do GitHub, se ele estiver instalado e com login. Com a opção ligada em Configurações, essa consulta também é feita uma vez por dia ao abrir, e um aviso aparece quando há versão mais nova. |

### Proteções

- Usa só as permissões da sessão do Windows. Quando o acesso a uma pasta é negado, o aplicativo explica o motivo e encerra a operação sobre ela.
- A raiz do disco só é aceita para diagnóstico. Para mover arquivos ou enviar à Lixeira é preciso escolher uma pasta de trabalho, e o backend recusa a **raiz do disco**, a **pasta do Windows e as subpastas dela**, a **pasta de perfil inteira** (e as ancestrais dela, como `C:\Users`), além de **Arquivos de Programas**, **ProgramData** e a **pasta de dados do próprio Raio-X** (histórico, Desfazer e cópias de segurança). O caminho real também é verificado com `GetFinalPathNameByHandle`. Se você analisar uma pasta bloqueada em “Pastas de projetos” (como `C:\Users`), o diagnóstico aparece normalmente e o aplicativo sugere as subpastas permitidas mais altas onde os projetos estão, como `C:\Users\voce\OneDrive\Dev`. Um clique limita a limpeza a essa subpasta, sem refazer a busca.
- As modificações ficam restritas à pasta de trabalho. A origem e o destino são validados no backend durante a prévia e de novo logo antes de cada passo. Destinos com `..`, caminho absoluto, `:`, nomes reservados ou que passem por um link, junction ou ponto de montagem são recusados.
- Durante a varredura, links simbólicos, junctions e pontos de montagem são ignorados. As pastas do OneDrive continuam sendo lidas normalmente.
- Antes de cada passo, o aplicativo confere tamanho, data e ID do arquivo no NTFS. Se algo foi alterado, removido ou substituído depois da prévia, o item é preservado e o motivo é informado. No caso das pastas de projetos, também confere o ID e a data da pasta e revalida o contexto e o Git.
- O envio à Lixeira usa a API do Shell (`SHFileOperationW` com `FOF_ALLOWUNDO | FOF_WANTNUKEWARNING | FOF_NO_CONNECTED_ELEMENTS`). Antes do envio, o aplicativo verifica se o volume é um disco fixo, se tem Lixeira (`SHQueryRecycleBinW`), se `NukeOnDelete` está desativado e se o item cabe na capacidade máxima da Lixeira. Se alguma dessas condições falhar, o item fica onde está e o motivo é mostrado.
- Quando uma ação precisa de administrador, o aplicativo grava um script com os caminhos fixos e pede a permissão pelo aviso do próprio Windows. A janela de administrador primeiro trava o script (ninguém mais consegue alterar, renomear ou apagar o arquivo), confere a impressão digital (SHA-256) anotada na gravação e só então roda o arquivo, ainda travado. Se outro programa tiver trocado o script, nada é executado. O comando vai em texto simples, sem codificação, para não ser confundido com ataque por antivírus (o Kaspersky bloqueava a forma codificada). O aviso do Windows abre na frente da janela do Raio-X.
- O Raio-X abre uma vez só: abrir de novo traz para a frente a janela que já está aberta, para duas cópias nunca mexerem nos mesmos arquivos ao mesmo tempo. A janela volta com o tamanho, a posição e o estado (maximizada ou não) da última vez (`%APPDATA%\RaioXDoDisco\janela.json`); se ela ficaria fora da tela (um monitor desligado, por exemplo), abre no lugar padrão.
- Se uma tela da interface der erro, só ela mostra o aviso (com “Tentar de novo”); o menu e as outras telas continuam funcionando.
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
frontend/src/**/*.test.ts    testes da interface (Vitest)
frontend/src/api/            acesso ao backend: wails.ts (real) e mock.ts (dados simulados)
frontend/bindings/           métodos e tipos gerados por `wails3 generate bindings`
frontend/dist/               interface compilada pelo Vite (embutida no .exe)
tools/genicon/               gera build/appicon.png e build/windows/icon.ico (desenho em código)
tools/teste-pastas-vazias.ps1  bateria de teste manual da tela Pastas vazias (prepara, confere e limpa)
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
staticcheck ./...                                        # verificador de código Go (opcional)
npm --prefix frontend test                               # testes da interface (Vitest)
wails3 generate bindings -clean=true -ts -i -d frontend/bindings
npm --prefix frontend install
npm --prefix frontend run build
cd build; wails3 generate syso -arch amd64 -icon windows/icon.ico -manifest windows/wails.exe.manifest -info windows/info.json -out ../wails_windows_amd64.syso; cd ..
go build -tags production -trimpath -buildvcs=false -ldflags="-w -s -H windowsgui" -o build\bin\RaioXDoDisco.exe .
Remove-Item *.syso
```

> Os testes usam pastas temporárias. Quatro itens pequenos de teste (um deles, um worktree do Git) são realmente enviados à sua Lixeira, porque isso valida a API nativa. Uma chave de teste (`HKCU\Software\ZetaApp…`) é criada, apagada, restaurada e removida no fim.

### Teste manual da tela Pastas vazias

O script `tools\teste-pastas-vazias.ps1` monta uma pasta de teste com 9 casos (pasta vazia simples, árvore de pastas vazias, pasta com arquivo, subpasta vazia ao lado de um arquivo, `.git` vazio por dentro, pasta oculta e de sistema, pasta com atalho de pasta, pasta que fica vazia no meio do teste e pasta recém-criada), mostra o roteiro com o que a tela deve exibir e, no fim, confere o resultado (inclusive se as pastas enviadas estão na Lixeira e se a operação foi para o Histórico).

```powershell
.\tools\teste-pastas-vazias.ps1 -Preparar     # cria Downloads\raiox-teste-vazias e mostra o roteiro
.\tools\teste-pastas-vazias.ps1 -Conferir     # depois dos passos no Raio-X: confere caso a caso
.\tools\teste-pastas-vazias.ps1 -Limpar       # pede confirmação e manda a pasta de teste para a Lixeira
```

O script só mexe na pasta que ele mesmo criou (ela leva um arquivo-marcador) e aceita `-Pasta` para usar outro caminho.

### Prévia da interface no navegador

`npm --prefix frontend run mock` abre a interface em `http://localhost:9246` com um backend simulado (`frontend/src/api/mock.ts`). Nenhum arquivo, programa ou chave do registro é lido ou alterado nesse modo.

O histórico do “Desfazer” e as configurações ficam em `%APPDATA%\RaioXDoDisco`.
## Versão Tauri (Rust) — em migração

Migração do Wails/Go para [Tauri 2](https://v2.tauri.app) com backend em Rust, feita tela por tela. A interface React é a mesma: o adaptador `frontend/src/api/tauri.ts` chama os comandos Rust nas telas já migradas e usa os dados simulados (`mock.ts`) no resto.

| Tela | Situação |
|---|---|
| Unidades | **Migrada**: `GetDrives` → `get_drives`, `OpenFolder` → `open_folder` |
| Demais telas | Ainda com dados simulados |

```
frontend/src-tauri/            app Tauri (janela e comandos em src/lib.rs)
frontend/src-tauri/core/       crate raiox-core: lógica sem Tauri, equivalente a internal/core
  src/drives/mod.rs            modelo Drive (mesmo JSON do Go) e regras, com testes
  src/drives/windows.rs        GetLogicalDrives, GetVolumeInformationW, GetDiskFreeSpaceExW, IOCTL_STORAGE_QUERY_PROPERTY
  src/drives/unix.rs           leitura em Linux/macOS, só para desenvolver e testar fora do Windows
```

Pré-requisitos: [Rust](https://rustup.rs) e os da interface (Node.js 22+, WebView2). Na pasta `frontend`:

```powershell
npm install
npm run tauri dev       # abre a janela com recarga automática (interface e Rust)
npm run tauri build     # gera src-tauri\target\release\raiox-tauri.exe
```

Testes e verificação do Rust (na pasta `frontend\src-tauri`):

```powershell
cargo test -p raiox-core
cargo clippy --workspace -- -D warnings
```

Fora do Windows, `cargo clippy --target x86_64-pc-windows-msvc --workspace` confere o código específico do Windows sem precisar compilá-lo.
