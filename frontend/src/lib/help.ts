import type { ViewKey } from "../Shell";

/** Ajuda de uma tela: aberta pelo botão "Ajuda" do cabeçalho (ou F1). */
export interface HelpDoc {
  /** Para que serve a tela, em poucas frases. */
  intro: string;
  /** Passo a passo do uso mais comum. */
  steps: string[];
  /** O que significa cada coisa que aparece na tela. */
  terms?: [string, string][];
  /** O que a tela altera (ou não) no computador. */
  safety: string[];
  /** Dicas e perguntas comuns. */
  tips?: string[];
}

export const HELP: Record<ViewKey, HelpDoc> = {
  home: {
    intro: "É a porta de entrada do Raio-X. Mostra, num lugar só, o que cada área do aplicativo faz, as regras de segurança que ele segue e os atalhos de teclado.",
    steps: [
      "Leia os cartões de “O que ele faz”: cada um resume uma área do menu.",
      "Clique num cartão para ir direto para aquela tela.",
      "Se não souber por onde começar, vá em Unidades para ver qual disco está mais cheio e depois em Análise de espaço para descobrir o que ocupa esse disco.",
    ],
    terms: [
      ["Promessas de segurança", "As regras que o Raio-X sempre segue: nada é apagado sem você confirmar, o que sai vai para a Lixeira e tudo fica registrado no Histórico."],
      ["Atalhos de teclado", "Alt+1 até Alt+0 trocam entre as telas principais (a lista completa fica no Início). Ctrl+F vai para a pesquisa da tela aberta. F5 atualiza a tela. F1 abre esta ajuda."],
    ],
    safety: ["Esta tela só mostra informações. Nada é lido do disco nem alterado aqui."],
    tips: ["Toda tela tem um botão “Ajuda” no canto de cima, à direita, como este. Use quando tiver dúvida sobre o que um botão faz."],
  },

  checkup: {
    intro: "Faz uma varredura rápida do computador, como os verificadores de celular: confere espaço livre, proteção, inicialização, limpezas e sobras de programas, dá uma nota de 0 a 100 e lista o que vale a pena resolver.",
    steps: [
      "Clique em “Fazer check-up”. As etapas vão sendo marcadas uma a uma e o “Parar” interrompe a qualquer momento.",
      "No fim aparece a nota e quanto espaço pode ser liberado com segurança.",
      "Os achados vêm em grupos: Problemas, Atenção, Ganhos de espaço e Sugestões. O que está certo fica em “Em ordem”.",
      "Cada achado tem um botão que abre a tela que resolve. Lá você vê a prévia e confirma, como sempre.",
      "Na tela que o botão abrir aparece no topo a faixa “Você veio do Check-up”. Depois de resolver (ou desistir), clique em “Voltar e verificar de novo”: o Check-up roda na hora e diz se o item foi resolvido, melhorou ou ainda aparece, e o que mais mudou.",
      "Também dá para rodar de novo pelo “Verificar de novo”: a tela mostra a nota do check-up anterior e o que mudou desde ele.",
    ],
    terms: [
      ["Nota", "Começa em 100. Cada problema tira 20 pontos, cada ponto de atenção tira 8 e cada sugestão tira 2. Muito espaço para liberar tira até 8."],
      ["Problemas", "Merecem cuidado logo: disco com menos de 10% livre, Proteção do Sistema desligada, antivírus desligado ou disco que o Windows aponta como falhando."],
      ["Atenção", "Não são urgentes, mas pedem um olhar: disco com menos de 15% livre, atualização do Windows que falhou nos últimos 30 dias, Windows esperando reiniciar, mais de 45 dias sem atualizações, antivírus desatualizado, entradas inválidas na inicialização, ponto de restauração com mais de 30 dias."],
      ["Não verificado", "Uma consulta não respondeu (por exemplo, a saúde dos discos ou o antivírus) ou um disco não informou um estado conclusivo. Não tira ponto, mas a nota fica marcada como parcial e não é comparada com a de um check-up completo."],
      ["Atualização que falhou", "Mostra o código do erro e o que ele quer dizer (por exemplo, 0x80240034 é falha no download). “Ver no Visualizador de Eventos” abre o registro do Windows; “Reparar o Windows Update” leva às Ferramentas do Windows, onde fica o reparo (limpa o cache de download e roda o DISM e o SFC) e o que fazer se ainda falhar. Atualizações prévias são opcionais e não contam como problema."],
      ["Unidades virtuais", "Unidades que aparecem como disco local mas são criadas por um programa, como o Google Drive, ficam fora da conta de espaço livre: o espaço delas é da nuvem."],
      ["Saúde do Windows", "Lida sem administrador: o histórico do Windows Update (última atualização do Windows, sem contar definições de antivírus e drivers, e as que falharam), se o Windows espera reiniciar, a saúde dos discos físicos e o antivírus registrado na Central de Segurança."],
      ["Etapas da verificação", "Mostra o tempo de cada etapa e, embaixo dela, o que foi encontrado, com uma bolinha na cor do grupo."],
      ["Ganhos de espaço", "Quanto dá para liberar. A Lixeira aparece como “opcional” e fica fora do total seguro, porque esvaziá-la não tem volta. Discos do WSL e do Docker e o arquivo de hibernação não entram no Check-up: são ajustes técnicos que ficam na tela Limpeza do sistema."],
      ["Sugestões", "Melhorias simples: reiniciar depois de muitos dias, revisar sobras de programas, esvaziar a Lixeira quando passa de 100 MB (abaixo disso ela aparece em “Em ordem”, com o número de itens de cada disco), buscar arquivos inúteis, atualizar o Raio-X."],
    ],
    safety: [
      "O Check-up só lê informações. Nada é apagado, movido ou alterado durante a verificação.",
      "Os botões dos achados só abrem outras telas; qualquer mudança continua pedindo a sua confirmação lá.",
      "A busca de arquivos inúteis não entra no Check-up porque leva alguns minutos; ele só lembra de fazê-la na tela Arquivos inúteis.",
    ],
    tips: ["A nota do último check-up fica guardada neste computador para comparar com o próximo."],
  },

  drives: {
    intro: "Mostra todos os discos e unidades do computador (HD, SSD, pen drive, unidade de rede, Google Drive…) com o tamanho total, quanto está usado e quanto está livre. É o primeiro lugar para descobrir qual disco está ficando cheio.",
    steps: [
      "Olhe a barra de cada unidade: azul está tudo bem; vermelha com “Quase cheia” quer dizer que passou de 90% de uso.",
      "Para descobrir o que ocupa uma unidade, clique em “Analisar (somente leitura)” no cartão dela. O Raio-X abre a Análise de espaço já lendo esse disco.",
      "Para analisar só uma pasta, digite o caminho no campo “Analisar uma pasta específica” (por exemplo D:\\Projetos) ou clique em “Escolher pasta…”, e depois em “Analisar”.",
      "“Explorador” abre a unidade no Explorador de Arquivos do Windows.",
      "Ligou um pen drive ou HD externo agora? Clique em “Atualizar” (ou F5) para ele aparecer.",
    ],
    terms: [
      ["C: — OS", "A letra da unidade e o nome que ela tem no Windows."],
      ["SSD · NVMe / HD · SATA", "O tipo do disco e como ele está ligado ao computador. SSD é rápido e sem partes móveis; HD é o disco mecânico tradicional. NVMe e SATA são os tipos de conexão."],
      ["Tipo não identificado", "O Windows não informou se é HD ou SSD. Acontece com unidades de rede, Google Drive, OneDrive e alguns discos externos. Não é um problema."],
      ["Disco local / Unidade de rede", "Disco local está dentro (ou ligado direto) no computador. Unidade de rede é uma pasta de outro computador ou serviço que aparece como uma letra."],
      ["NTFS, FAT32, exFAT…", "O formato da unidade. O Windows usa NTFS no disco principal. FAT32 e exFAT são comuns em pen drives e unidades virtuais."],
      ["Capacidade / Usado / Livre", "O tamanho total da unidade, quanto já está ocupado (com a porcentagem) e quanto ainda cabe."],
    ],
    safety: [
      "Esta tela só lê informações das unidades. Nada é apagado ou alterado.",
      "A análise que ela abre também é somente leitura.",
    ],
    tips: [
      "Deixar o disco do Windows (C:) acima de 90% pode deixar o computador lento e impedir atualizações. Tente manter pelo menos 10% livre.",
      "Analisar uma unidade de rede ou o Google Drive pode demorar bem mais, porque os arquivos vêm pela internet ou pela rede.",
    ],
  },

  scan: {
    intro: "Lê uma unidade ou pasta inteira e mostra o que ocupa mais espaço: as maiores pastas, os maiores arquivos e o espaço por tipo de arquivo (vídeos, fotos, programas…). É só leitura: serve para você descobrir onde está o espaço, não apaga nada.",
    steps: [
      "Comece a análise pela tela Unidades (botão “Analisar” de uma unidade) ou digitando o caminho de uma pasta.",
      "Enquanto lê, a tela mostra a pasta atual, quantos arquivos já foram vistos e o volume encontrado. Pode clicar em “Cancelar análise”: o que já foi lido aparece marcado como parcial.",
      "No gráfico das 10 maiores pastas, clique numa barra para entrar na pasta e ver as maiores dentro dela. Use o caminho no topo para voltar.",
      "Prefere ver tudo de uma vez? Em “Ver as pastas em”, logo acima do gráfico, troque “Barras” por “Mapa”: cada bloco é uma pasta e, quanto maior o bloco, mais espaço ela ocupa. Passe o mouse para ver o tamanho e clique para entrar na pasta.",
      "Na tabela dos maiores arquivos, pesquise pelo nome (Ctrl+F), filtre por extensão e ordene por tamanho ou data.",
      "Achou algo grande? Os botões ao lado do nome copiam o caminho ou abrem o local no Explorador, para você decidir o que fazer com o arquivo.",
      "Para ler tudo de novo depois de mudar algo, clique em “Analisar novamente” (ou F5).",
      "Ao abrir o aplicativo, esta tela já mostra a última análise completa, sem ler o disco de novo. Um aviso no topo diz de quando ela é; clique em “Atualizar agora” para ler o disco outra vez.",
    ],
    terms: [
      ["Maiores pastas", "As 10 pastas que mais ocupam no nível que você está vendo, já somando tudo o que está dentro delas."],
      ["Mapa", "Desenho da pasta em blocos: a área de cada bloco é o espaço ocupado. Pastas grandes aparecem abertas, mostrando as de dentro (até três níveis)."],
      ["Arquivos soltos", "No mapa, o bloco laranja: arquivos que estão direto na pasta, fora de qualquer subpasta."],
      ["Itens pequenos somados", "No mapa, o bloco cinza: pastas e arquivos pequenos demais para ter um bloco cada um, somados num só."],
      ["Maiores arquivos", "Os 5.000 maiores arquivos encontrados na análise inteira."],
      ["Por categoria", "Quanto ocupa cada tipo de arquivo: vídeos, imagens, documentos, compactados, programas e outros."],
      ["Resultado parcial", "A análise foi cancelada ou interrompida. Os números mostram só o que foi lido até ali."],
      ["Análise guardada", "O resultado da última análise completa, guardado neste computador para abrir na hora. Mostra o disco como estava naquele dia e hora: o que mudou depois só aparece ao atualizar."],
      ["Pastas sem permissão", "Pastas que o Windows não deixou ler (normalmente do sistema ou de outro usuário). O tamanho delas não entra na soma."],
    ],
    safety: [
      "Nada é apagado, movido ou alterado. A análise só lê nomes, tamanhos e datas.",
      "Atalhos especiais de pasta (links e junctions) não são seguidos, para não contar o mesmo espaço duas vezes.",
      "A análise guardada fica só neste computador, na pasta de dados do Raio-X, e tem apenas o que a tela mostra: nomes e tamanhos das pastas e a lista dos maiores arquivos. Nunca o conteúdo de um arquivo. Cada análise completa substitui a anterior; uma análise cancelada não é guardada.",
    ],
    tips: [
      "A soma pode ser menor que o “Usado” da unidade: arquivos do sistema, pontos de restauração e pastas sem permissão não entram.",
      "Para limpar com segurança, use as telas específicas: Arquivos inúteis, Pastas de projetos, Limpeza do sistema e Organizar pasta.",
    ],
  },

  apps: {
    intro: "Lista todos os programas instalados (os tradicionais e os apps da Microsoft Store) com editor, versão, data de instalação, data da última atualização e tamanho. Daqui dá para desinstalar pelo desinstalador oficial e, depois, procurar as sobras que o programa deixou.",
    steps: [
      "Use a pesquisa (Ctrl+F) para achar um programa pelo nome ou editor.",
      "Filtre por tipo (programa ou app da Store) ou por período, por exemplo “instalados ou atualizados nos últimos 7 dias”, para descobrir o que entrou no computador recentemente.",
      "Clique no título de uma coluna para ordenar: por tamanho mostra os maiores; por data mostra os mais recentes.",
      "Alguns programas não informam o tamanho. “Medir tamanhos que faltam” soma a pasta de instalação deles (só leitura).",
      "Para desinstalar, clique em “Desinstalar” e confirme. Abre o desinstalador do próprio programa, que pode pedir permissão de administrador. Para apps da Store, abre Configurações › Aplicativos.",
      "Depois de desinstalar, vá em “Desinstalações recentes” e clique em “Procurar sobras” para ver pastas, atalhos e chaves do registro que ficaram para trás.",
      "Escolha as sobras que quer remover (nada vem marcado) e confirme.",
    ],
    terms: [
      ["Instalado em", "A data gravada pelo instalador. Quando ela falta, aparece uma estimativa com o selo “estimada”."],
      ["Atualizado em", "A última vez que o programa mudou o próprio registro no Windows (normalmente numa atualização)."],
      ["Escopo", "“Todos os usuários” vale para o computador inteiro; “Só você” vale só para a sua conta."],
      ["Arquitetura", "64 ou 32 bits. Os dois funcionam normalmente no Windows 11 de 64 bits."],
      ["Componentes do Windows", "Peças instaladas pelo próprio Windows e por drivers. Ficam escondidas por padrão para a lista não poluir."],
      ["Sobras", "Pastas, atalhos e entradas do registro que o desinstalador esqueceu."],
    ],
    safety: [
      "Desinstalar sempre usa o desinstalador oficial do programa, depois da sua confirmação. O Raio-X nunca apaga a pasta de um programa instalado.",
      "Sobras: pastas e atalhos vão para a Lixeira. Chaves do registro da sua conta ganham uma cópia de segurança (.reg) antes de serem apagadas, e o Histórico consegue devolver.",
      "Sobras do sistema (Arquivos de Programas, ProgramData, chaves do computador inteiro) só são listadas, com o botão para abrir no Explorador.",
      "Se o programa ainda estiver instalado, nenhuma sobra pode ser removida.",
      "Itens alterados depois da desinstalação são preservados, porque provavelmente estão em uso.",
    ],
    tips: [
      "Não reconhece um programa? Pesquise o nome dele na internet antes de desinstalar: alguns são drivers ou peças de outros programas.",
      "“Desinstalações recentes” continua disponível mesmo depois de fechar e abrir o Raio-X.",
    ],
  },

  startup: {
    intro: "Mostra tudo o que abre sozinho quando o Windows liga ou quando você entra na sua conta: programas, tarefas agendadas e serviços. Desativar o que você não usa deixa o computador ligar mais rápido, sem desinstalar nada.",
    steps: [
      "Veja nos números do topo quantos itens abrem com o Windows, quantos estão desativados e quantos estão abertos agora.",
      "Na lista, use a chave liga/desliga de um item para desativar ou reativar. Ele continua instalado e você pode ligar de novo quando quiser.",
      "Itens que valem para todos os usuários do computador fazem o Windows pedir permissão de administrador.",
      "Se aparecerem “Inválidos”, são entradas que tentam abrir arquivos que não existem mais (sobras de programas apagados). Use “Remover” para limpá-las.",
      "“Mostrar itens da Microsoft” inclui os itens do próprio Windows, que ficam escondidos por padrão.",
      "Clique em “Atualizar lista” (ou F5) depois de instalar ou desinstalar algo.",
    ],
    terms: [
      ["Abrem com o Windows", "Programas e tarefas ligados, que abrem toda vez que você liga o computador ou entra na conta."],
      ["Desativados", "Itens que você (ou outro programa) desligou. Não abrem sozinhos, mas continuam instalados."],
      ["Aberto agora", "O programa está rodando neste momento."],
      ["Inválidos", "Entradas que apontam para arquivos que foram apagados. Não fazem nada, só ocupam a lista."],
      ["Tarefa agendada", "Algo que o Agendador de Tarefas do Windows roda ao ligar ou ao entrar na conta (atualizadores, por exemplo)."],
      ["Serviços de outros fabricantes", "Programas que rodam em segundo plano sem janela, como antivírus, VPN e drivers. Aqui só aparecem para consulta."],
    ],
    safety: [
      "Desativar é o mesmo que o Gerenciador de Tarefas do Windows faz: totalmente reversível.",
      "Remover inválidos guarda uma cópia de segurança antes (registro em .reg, tarefa em .xml, atalho na Lixeira). Dá para desfazer em Histórico e desfazer.",
      "Antes de remover, cada item é conferido de novo: se o arquivo voltou a existir, ele é mantido.",
      "Serviços não são alterados por aqui, porque alguns são essenciais para drivers, antivírus e VPN. Para mexer neles, use Ferramentas do Windows › Serviços.",
    ],
    tips: [
      "Na dúvida, desative em vez de desinstalar: se algo parar de funcionar, é só ligar de novo.",
      "Antivírus, drivers de som e vídeo e programas de sincronização (OneDrive, Google Drive) normalmente devem continuar ligados.",
    ],
  },

  system: {
    intro: "Mede o espaço que o próprio Windows sabe limpar (arquivos temporários, restos de atualizações, caches, relatórios de erro…) e os grandes consumidores, como discos do WSL e do Docker e o arquivo de hibernação. O Raio-X mede e explica; quem apaga são as ferramentas oficiais do Windows.",
    steps: [
      "A tela mede tudo sozinha ao abrir (só leitura). Use “Medir de novo” (ou F5) para atualizar.",
      "Na Limpeza de Disco do Windows, cada categoria mostra quanto ocupa e se é recomendada. “Ver o que ocupa” mostra as pastas por dentro, sem apagar.",
      "Marque as categorias que quer limpar e clique em “Limpar selecionados”. Algumas pedem permissão de administrador (aviso do Windows).",
      "Ao terminar, aparece o resumo: espaço livre antes, depois e quanto foi liberado.",
      "Em Grandes consumidores: “Compactar disco” devolve ao Windows o espaço vazio de dentro dos discos do WSL e do Docker; “Limpar Docker…” remove imagens e restos de build sem uso; “Desligar hibernação” apaga o arquivo hiberfil.sys.",
      "Em Pontos de restauração, “Medir (pede administrador)” mostra quanto as cópias de segurança do Windows ocupam, e “Abrir Proteção do Sistema” leva ao lugar onde você diminui esse limite.",
    ],
    terms: [
      ["Recomendado", "Categoria segura de limpar: o Windows recria o que precisar."],
      ["Atenção", "Pode ter algo que você ainda quer, por exemplo os arquivos da instalação anterior do Windows (sem eles, não dá mais para voltar a versão)."],
      ["Windows calcula", "Só o próprio Windows consegue medir essa categoria; o tamanho aparece na hora da limpeza."],
      ["Sem uso há mais de N dias", "A parte que a Limpeza de Disco realmente apaga. O que foi usado há pouco fica, porque pode estar aberto."],
      ["WSL", "O Linux dentro do Windows. O disco virtual dele cresce sozinho e não diminui sem ser compactado."],
      ["Hibernação", "O arquivo hiberfil.sys guarda a memória quando o computador hiberna. Desligar libera vários GB, mas o computador deixa de hibernar e de usar a inicialização rápida."],
      ["Pontos de restauração", "Cópias que o Windows guarda para voltar o sistema a um momento anterior. Não são lixo."],
    ],
    safety: [
      "Medir é só leitura. A permissão de administrador só é pedida na hora de limpar, e é o próprio Windows que pergunta.",
      "Quem apaga são as ferramentas oficiais: Limpeza de Disco (cleanmgr), DISM e os comandos do WSL e do Docker. Tudo fica registrado.",
      "Compactar um disco do WSL ou do Docker não apaga nenhum arquivo do Linux. Volumes do Docker (bancos de dados e dados dos contêineres) nunca são apagados.",
      "O Raio-X não apaga pontos de restauração: ele só mostra o tamanho e abre a tela do Windows onde você ajusta.",
      "Algumas pastas ficam de fora de propósito (como Downloads e a Lixeira), porque são seus arquivos.",
    ],
    tips: [
      "O espaço liberado pode parecer menor que o estimado: outros programas gravam no disco ao mesmo tempo.",
      "Antes de compactar o disco do WSL ou do Docker, apague o que não usa lá dentro; senão ele quase não diminui.",
    ],
  },

  junk: {
    intro: "Procura arquivos que os programas deixam para trás e recriam sozinhos quando precisam: relatórios de falha, logs antigos, temporários esquecidos e diários antigos de banco de dados (Chrome, Edge, WhatsApp, Teams…). Tudo o que você escolher vai para a Lixeira.",
    steps: [
      "Clique em “Buscar arquivos inúteis”. A busca só lê as pastas de dados dos programas.",
      "Veja os totais por tipo no topo e a lista de arquivos com o programa que criou cada um.",
      "Use os filtros por tipo, situação e programa, ou pesquise no caminho (Ctrl+F).",
      "Clique em “Selecionar o que pode ir” para marcar só os arquivos liberados, ou marque um por um.",
      "Clique no botão de limpar e confirme. Os arquivos vão para a Lixeira e o resumo mostra o que foi e o que ficou (com o motivo).",
      "Arquivos marcados como Protegido ficam em pastas do sistema. Para eles, use “Limpar os protegidos”, que pede permissão de administrador só para essa limpeza.",
    ],
    terms: [
      ["Relatório de falha (.dmp)", "Cópia da memória gravada quando um programa travou. Só serve para o fabricante investigar o erro."],
      ["Log antigo (.log.old…)", "Registro de atividades já substituído por um novo."],
      ["Temporário esquecido (.tmp)", "Arquivo temporário sem alteração há mais de 7 dias."],
      ["Diário antigo (LOG.old)", "Cópia antiga do diário de banco de dados de apps feitos com navegador. O app recria quando precisa."],
      ["Pode ir", "Arquivo livre para ir para a Lixeira."],
      ["Em uso", "Um programa está com o arquivo aberto. Feche o programa e busque de novo."],
      ["Protegido", "Está em Arquivos de Programas ou ProgramData, onde só administrador mexe."],
      ["Lixeira", "O cartão mostra quanto a Lixeira já usa e o limite dela."],
    ],
    safety: [
      "Nada é apagado de vez: tudo vai para a Lixeira e dá para restaurar de lá.",
      "Antes de enviar, cada arquivo é conferido de novo (mesmo arquivo, mesmo tamanho e data, e não aberto por outro programa). O que mudou fica onde está.",
      "O envio para antes de a Lixeira estourar o limite, porque senão o Windows apagaria de vez os itens mais antigos dela.",
      "Atalhos especiais de pasta (links e junctions) não são seguidos.",
      "Tudo fica registrado em Histórico e desfazer.",
    ],
    tips: [
      "O ganho costuma ser pequeno (dezenas de MB), porque os programas recriam esses arquivos. Para ganhar muito espaço, veja Limpeza do sistema e Pastas de projetos.",
      "Se muitos arquivos aparecerem como Em uso, feche o navegador e os apps de conversa e busque de novo.",
    ],
  },

  empty: {
    intro: "Procura pastas que não têm nenhum arquivo dentro, nem nas subpastas. Elas sobram de instalações, descompactações e cópias e só atrapalham na hora de navegar. Você escolhe quais vão para a Lixeira.",
    steps: [
      "Escolha uma pasta (por exemplo Downloads, Documentos ou uma pasta de projetos) e clique em “Procurar pastas vazias”. A busca só lê.",
      "Veja os totais no topo e a lista. Uma pasta vazia que só tem outras pastas vazias dentro aparece como um item só, com o número de subpastas.",
      "Pesquise no caminho (Ctrl+F) se a lista for grande.",
      "Clique em “Selecionar as antigas” para marcar as que não mudam há 7 dias ou mais, ou marque uma por uma.",
      "Clique no botão de mandar para a Lixeira e confirme. O resumo mostra o que foi e o que ficou (com o motivo).",
      "Se uma pasta de cima ficou sem nada dentro depois do envio, ela aparece na lista como “ficou vazia agora”, já marcada. Para mandá-la também, clique de novo no botão e confirme.",
    ],
    terms: [
      ["Pasta vazia", "Pasta sem nenhum arquivo dentro, em nenhum nível. Pode ter outras pastas, desde que todas também estejam vazias."],
      ["Subpastas vazias", "Quantas pastas vazias existem dentro do item. Elas vão junto para a Lixeira."],
      ["Alterada há pouco", "Mudou nos últimos 7 dias. Um programa pode estar usando; por isso fica fora de “Selecionar as antigas”."],
      ["Protegida", "Pasta que o Raio-X não deixa enviar (por exemplo, fora da pasta escolhida)."],
      ["Ficou vazia agora", "Pasta que só tinha as pastas que você acabou de mandar para a Lixeira. A pasta escolhida nunca entra."],
      ["Lixeira", "O cartão mostra se esta unidade tem Lixeira. Sem Lixeira, nada é enviado."],
    ],
    safety: [
      "Nada é apagado de vez: tudo vai para a Lixeira e dá para restaurar de lá.",
      "A própria pasta escolhida nunca é oferecida, só o que está dentro dela.",
      "Pastas de controle (.git, .svn, .hg), pastas do Windows (Documentos, Imagens, Área de Trabalho…), pastas ocultas do sistema e links nunca entram, nem contam como vazias.",
      "Antes de enviar, cada pasta é conferida de novo: se apareceu um arquivo dentro ou ela mudou de lugar, fica onde está.",
      "Tudo fica registrado em Histórico e desfazer.",
    ],
    tips: [
      "Pastas vazias não ocupam espaço em disco: a limpeza serve para organizar, não para liberar GB.",
      "Alguns programas criam pastas vazias de propósito e recriam se elas sumirem. Se uma pasta voltar sempre, deixe-a.",
    ],
  },

  dups: {
    intro: "Procura arquivos com exatamente o mesmo conteúdo, mesmo que tenham nomes diferentes: fotos copiadas duas vezes, vídeos repetidos, instaladores e documentos baixados mais de uma vez. Você escolhe quais cópias vão para a Lixeira; uma de cada sempre fica.",
    steps: [
      "Escolha uma pasta (Downloads, Imagens, Documentos…) ou uma unidade inteira e o tamanho mínimo dos arquivos. Comece com “1 MB ou mais”: é mais rápido e é onde está o espaço.",
      "Clique em “Procurar arquivos repetidos”. A busca só lê: primeiro lista os arquivos e depois compara o conteúdo dos que têm o mesmo tamanho. Numa unidade inteira pode levar alguns minutos.",
      "Veja no topo quanto dá para liberar. Na lista, cada grupo mostra os arquivos iguais; o que tem a etiqueta “fica” é a sugestão do Raio-X para ficar.",
      "Clique em “Selecionar as cópias” para marcar todas menos a que fica em cada grupo, ou marque uma por uma. Se preferir que fique outro arquivo, desmarque-o e marque o que tem “fica”.",
      "Clique no botão de mandar para a Lixeira e confirme. O resumo mostra o que foi e o que ficou (com o motivo).",
      "O espaço só volta quando a Lixeira for esvaziada.",
    ],
    terms: [
      ["Arquivos repetidos", "Arquivos com o mesmo conteúdo, byte por byte. O nome e a data não importam."],
      ["Fica", "O arquivo que o Raio-X sugere manter: o que não tem nome de cópia (como “(1)” ou “- Cópia”), depois o mais antigo e, por fim, o de caminho mais curto."],
      ["Dá para liberar", "Quanto volta ao disco se todas as cópias forem para a Lixeira e ela for esvaziada, deixando um arquivo de cada grupo."],
      ["Protegido", "Arquivo que aparece mas não pode ser enviado: partes de programas (.dll e parecidos), dados de programas (AppData) e pastas do sistema."],
      ["Só na nuvem", "Arquivo do OneDrive que não está baixado. O Raio-X não lê esses arquivos, para não baixar nada."],
      ["Hard link", "O mesmo arquivo com dois nomes. Não ocupa espaço duas vezes, por isso não conta como cópia."],
    ],
    safety: [
      "Nada é apagado de vez: tudo vai para a Lixeira e dá para restaurar de lá.",
      "Em cada grupo, pelo menos um arquivo sempre fica. Não dá para marcar todos.",
      "Antes do envio, o conteúdo de cada arquivo e da cópia que fica é comparado de novo. Se algo mudou ou a cópia sumiu, o arquivo fica onde está.",
      "Pastas de controle e de dependências (.git, node_modules, .venv…), links, arquivos ocultos do sistema e a pasta AppData não são procurados (a não ser que você escolha uma pasta dentro do AppData).",
      "Tudo fica registrado em Histórico e desfazer, com o caminho da cópia que ficou.",
    ],
    tips: [
      "Fotos e vídeos copiados do celular mais de uma vez costumam ser os maiores ganhos.",
      "Arquivos iguais dentro de projetos de programação podem ser de propósito; na dúvida, deixe.",
    ],
  },

  projects: {
    intro: "Para quem programa: encontra pastas que as ferramentas recriam sozinhas, como node_modules, dist, build, .venv, target e caches, e que costumam ocupar muitos GB em projetos parados. Você escolhe quais vão para a Lixeira.",
    steps: [
      "Escolha a pasta onde ficam seus projetos (por exemplo D:\\Projetos) e clique em analisar.",
      "Ligue ou desligue os grupos que quer procurar: dependências e builds, configurações de IDE, caches de ferramentas e temporários. A escolha fica salva.",
      "Veja o total recuperável e o gráfico dos 10 projetos que mais ocupam.",
      "Clique em “Selecionar projetos parados há mais de 90 dias” para marcar só o que você não mexe há tempo, ou marque pasta por pasta.",
      "Clique em “Mandar N pastas para a Lixeira” e confirme.",
      "Na próxima vez que abrir o projeto, rode a instalação de novo (npm install, pip install, dotnet build…) para recriar o que precisar.",
    ],
    terms: [
      ["Recuperável", "O espaço que você ganha se mandar as pastas marcadas para a Lixeira."],
      ["Idade do projeto", "Há quanto tempo o código do projeto não muda, sem contar as pastas recriáveis."],
      ["Em uso recente", "O projeto foi mexido há pouco. Fica fora da seleção automática."],
      ["Idade indeterminada", "Não deu para saber quando o projeto foi alterado."],
      ["Diagnóstico", "Pastas com nome parecido, mas que o Raio-X não teve certeza de que são recriáveis. Aparecem só para consulta, com o motivo."],
    ],
    safety: [
      "Só procura os nomes marcados na tela, e só aceita a pasta se ela tiver o contexto certo (arquivo de projeto ao lado, sem código-fonte, sem arquivos versionados no Git).",
      "Tudo vai para a Lixeira, e cada pasta é conferida de novo antes do envio.",
      "Pastas do sistema, Arquivos de Programas e a pasta de perfil inteira nunca são alteradas. Se você analisar uma delas, o Raio-X sugere as subpastas permitidas.",
      "Pastas duvidosas nunca são marcadas; ficam no diagnóstico.",
    ],
    tips: [
      "A pasta .idea (JetBrains) guarda configurações locais, como execuções e layout. Por isso ela fica fora da seleção automática.",
      "Se o projeto tem um arquivo de trava (package-lock.json, poetry.lock…), a reinstalação recria exatamente as mesmas versões.",
    ],
  },

  repo: {
    intro: "Para quem usa Git: analisa a pasta de um projeto e lista o que sobrou em volta dele, como worktrees já integrados, clones temporários, builds, arquivos ignorados e temporários com o nome do projeto. Cada item vem com uma recomendação e o motivo.",
    steps: [
      "Escolha a pasta principal do projeto Git e clique em analisar.",
      "Veja os totais por recomendação: Pode apagar, Recriável, Você decide e Manter.",
      "Leia o motivo de cada item na lista. Use os filtros para ver uma recomendação por vez.",
      "Clique em “Selecionar o que é seguro” (marca só Pode apagar e Recriável) ou marque item por item.",
      "Clique em “Mandar N itens para a Lixeira” e confirme.",
    ],
    terms: [
      ["Worktree", "Uma segunda cópia de trabalho do mesmo repositório, criada com git worktree."],
      ["Pode apagar", "Já está salvo em outro lugar: por exemplo, um worktree sem alterações cujo commit já está na main."],
      ["Recriável", "Dependências, caches e builds que as ferramentas recriam."],
      ["Você decide", "Pode ter valor: dados locais, backups, itens mexidos nas últimas 24 horas ou citados na documentação."],
      ["Manter", "Tem trabalho que não está salvo em nenhum outro lugar (alterações sem commit, segredos como .env). Não pode ser selecionado."],
    ],
    safety: [
      "O Git é usado só com comandos de leitura.",
      "Tudo vai para a Lixeira, e cada item é conferido de novo antes: um worktree que ganhou alterações é preservado.",
      "O envio para antes de a Lixeira estourar o limite.",
      "Depois de enviar worktrees, o registro deles é limpo com git worktree prune. As branches continuam no repositório.",
      "Sem o Git instalado, a tela só mede: worktrees e clones ficam como Manter.",
    ],
    tips: ["Na dúvida sobre um item “Você decide”, abra a pasta no Explorador e confira o conteúdo antes de marcar."],
  },

  organize: {
    intro: "Arruma uma pasta bagunçada (Downloads, Documentos, Área de Trabalho…) separando os arquivos em subpastas como Boletos, Notas fiscais, Comprovantes, Prints, Planilhas, Instaladores, Fotos e Vídeos. Você vê e edita a proposta inteira antes de qualquer coisa mudar.",
    steps: [
      "Escolha a pasta que quer organizar. São considerados só os arquivos que estão direto nela (não os de subpastas).",
      "O Raio-X monta uma proposta: para cada arquivo, a origem e a subpasta de destino.",
      "Revise a prévia. Dá para trocar o destino de qualquer arquivo ou marcar para não mover.",
      "Se já existir um arquivo com o mesmo nome no destino, escolha: renomear o que chega ou não mover.",
      "Para achar duplicados, peça a confirmação (o Raio-X compara o conteúdo). A cópia que fica é indicada, e o envio da outra à Lixeira vem desmarcado.",
      "Confirme na janela que mostra a contagem, por exemplo “Mover 26 arquivos e enviar 3 duplicados à Lixeira”.",
      "Opcional: com uma chave do Claude configurada, peça sugestões de organização mais inteligentes.",
    ],
    terms: [
      ["Prévia", "A lista completa do que vai acontecer com cada arquivo. Nada muda até você confirmar."],
      ["Conflito", "Já existe um arquivo com o mesmo nome no destino. O arquivo que já está lá nunca é substituído."],
      ["Duplicado", "Arquivos com o mesmo conteúdo. Primeiro são comparados por nome e tamanho e depois confirmados pelo conteúdo (SHA-256)."],
    ],
    safety: [
      "Nada é movido antes da sua confirmação.",
      "Os arquivos só são movidos para dentro da própria pasta escolhida. Nenhum vai para outro lugar.",
      "Antes de mover, cada arquivo é conferido de novo. Se mudou depois da prévia, fica onde está.",
      "Tudo pode ser desfeito em Histórico e desfazer, mesmo depois de fechar o Raio-X.",
      "A proposta é feita no seu computador, sem internet. As sugestões do Claude são opcionais e só enviam nomes e tipos de arquivo, depois da sua autorização.",
    ],
    tips: ["Comece pela pasta Downloads: é onde a bagunça costuma ser maior."],
  },

  tools: {
    intro: "Reúne num lugar só as ferramentas oficiais do Windows para sistema, disco, diagnóstico e reparo, que normalmente ficam espalhadas e escondidas. Um clique abre a ferramenta.",
    steps: [
      "Escolha o grupo: Sistema, Disco, Diagnóstico ou Reparo.",
      "Clique na ferramenta para abrir. Algumas pedem permissão de administrador (o ícone de escudo 🛡 avisa).",
      "Em Pontos de restauração, dá para ligar a Proteção do Sistema, criar um ponto agora ou voltar a um ponto anterior.",
      "Atualização do Windows falhando? Em “Reparar o Windows Update”, veja as que falharam e o que cada código quer dizer, e clique em “Reparar o Windows Update”. Uma janela de administrador para os serviços, guarda o cache de download (renomeando as pastas), liga os serviços de novo e roda o DISM e o SFC. O andamento aparece aqui. No fim, reinicie e clique em “Tentar novamente” no Windows Update.",
      "Depois que as atualizações voltarem a instalar, “Pastas antigas do cache” mostra as pastas que o reparo guardou, com o tamanho, e “Apagar as pastas antigas” libera esse espaço. São apagadas de vez e o Windows pede administrador. O Raio-X avisa se nenhuma atualização instalou desde o reparo.",
      "Se ainda falhar, o mesmo cartão leva à Recuperação (“Corrigir problemas usando o Windows Update”, que reinstala o Windows mantendo tudo) e ao Microsoft Update Catalog, já com o número KB da atualização.",
      "Os comandos de Reparo (SFC, DISM, CHKDSK) abrem uma janela do Prompt de Comando como administrador. Acompanhe por ela; ao terminar, a janela continua aberta para você ler o resultado.",
    ],
    terms: [
      ["Proteção do Sistema / Ponto de restauração", "Uma “foto” do sistema para voltar se algo der errado depois de instalar um programa ou driver."],
      ["Serviços / Agendador de Tarefas", "Onde o Windows controla o que roda em segundo plano e o que roda em horários marcados."],
      ["Monitor de Confiabilidade", "Linha do tempo de travamentos e erros. Ajuda a descobrir quando um problema começou."],
      ["SFC", "Verifica e conserta arquivos do Windows corrompidos."],
      ["DISM", "Conserta a reserva de onde o SFC tira as cópias boas. Ordem recomendada: DISM, depois SFC."],
      ["CHKDSK", "Verifica erros no disco do sistema. Normalmente agenda a verificação para o próximo reinício."],
      ["Limpar o cache de DNS", "Resolve alguns problemas de site que não abre depois de mudar de rede."],
      ["Cache do Windows Update", "As pastas SoftwareDistribution e catroot2, onde o Windows guarda o que baixou. Quando o download chega corrompido (erro 0x80240034, por exemplo), trocar o cache por um novo resolve."],
      ["0x800F081F", "Faltam peças no repositório de componentes do Windows. O DISM conserta; se não conseguir, “Corrigir problemas usando o Windows Update” reinstala o Windows mantendo tudo."],
    ],
    safety: [
      "O Raio-X só abre as ferramentas, de uma lista fixa. Quem faz qualquer mudança é a ferramenta do Windows, e só quando você mandar.",
      "O reparo do Windows Update é um script fixo do Raio-X, conferido pela impressão digital antes de rodar como administrador. Ele não apaga o cache: renomeia as pastas (SoftwareDistribution.raiox-data e catroot2.raiox-data), que podem ser apagadas depois que as atualizações instalarem.",
      "“Apagar as pastas antigas” só aceita pastas com o nome exato que o reparo deu (SoftwareDistribution.raiox-data e catroot2.raiox-data), e só quando a pasta nova do Windows já existe. Ela não entra em links e confere o nome de novo já como administrador. Essas pastas não vão para a Lixeira.",
      "SFC e DISM não mexem nos seus arquivos pessoais.",
      "O Windows cria no máximo um ponto de restauração a cada 24 horas por programa. Se já houver um recente, ele é mantido.",
    ],
    tips: [
      "Vai mexer em driver ou instalar algo arriscado? Crie um ponto de restauração antes.",
      "Em Diagnóstico, a Auditoria do Windows Installer é uma análise do próprio Raio-X, somente leitura: mostra o que a pasta Installer do Windows guarda e a que programa cada arquivo pertence.",
    ],
  },

  msi: {
    intro: "Mostra o que está guardado na pasta Installer do Windows, onde ficam as cópias dos instaladores e das atualizações. O Windows usa essas cópias para reparar, atualizar e desinstalar programas. A tela diz quanto espaço a pasta ocupa, a que programa cada arquivo pertence e o que não pôde ser identificado. É só um diagnóstico: nada pode ser apagado daqui.",
    steps: [
      "Clique em “Iniciar análise”. Costuma levar poucos segundos e não pede administrador. Dá para cancelar a qualquer momento.",
      "Veja primeiro o aviso do topo: ele diz se o inventário do Windows foi lido por completo ou se a análise ficou “não conclusiva”.",
      "Olhe os números e os gráficos: espaço total, quanto está vinculado a programas, os maiores arquivos e os programas que mais ocupam espaço. Clicar numa barra filtra a lista.",
      "Na lista, use a pesquisa e os filtros (classificação, extensão, fabricante e tamanho). “Agrupar por produto” junta os itens por programa.",
      "Clique no ícone do olho (ou dê dois cliques na linha) para ver os detalhes: o motivo da classificação e as evidências encontradas.",
      "“Exportar CSV” gera uma planilha; “Exportar JSON” gera o relatório completo, com as fontes consultadas e os limites da análise.",
      "“Atualizar diagnóstico” refaz a análise, por exemplo depois de instalar ou desinstalar um programa.",
    ],
    terms: [
      ["Vinculado", "O Windows Installer registra o arquivo para um programa instalado. Ele é necessário."],
      ["Protegido", "Faz parte da estrutura do próprio Windows Installer (por exemplo a pasta $PatchCache$)."],
      ["Possível órfão", "Todas as fontes foram lidas por completo e nenhuma registra o item. É só um indício: não quer dizer que seja seguro apagar."],
      ["Indeterminado", "Não deu para concluir. Acontece com arquivos que não são de instalação ou quando alguma fonte não pôde ser lida."],
      ["Inconsistente", "As fontes consultadas discordam sobre o item."],
      ["Referência ausente", "O Windows registra um arquivo que não existe mais na pasta. Reparar ou desinstalar esse programa pode pedir o instalador original. Para atualizações já substituídas por outras mais novas isso costuma ser normal."],
      ["Cobertura do diagnóstico", "Quantas das fontes consultadas responderam por inteiro: a lista oficial de programas, a lista oficial de atualizações e o Registro do Windows."],
      ["Espaço autorizado para limpeza", "Sempre zero. Esta função não libera espaço; ela só explica o que existe."],
      [".msi / .msp / .mst", "Pacote de instalação, pacote de atualização e arquivo de ajustes de uma instalação."],
    ],
    safety: [
      "Esta tela só lê. Não existe botão para apagar, mover, pôr em quarentena ou mudar permissões.",
      "O Raio-X bloqueia qualquer exclusão dentro das pastas críticas do Windows (Installer, WinSxS, System32, SysWOW64, servicing, DriverStore, Package Cache, System Volume Information e Recovery), em todas as telas, mesmo com administrador e mesmo com a sua confirmação.",
      "A análise não segue links nem junctions e não usa a consulta Win32_Product, que poderia fazer o Windows reparar programas sozinho.",
      "Se alguma fonte não puder ser lida, a tela avisa que a análise não foi conclusiva e não aponta nenhum item como possível órfão.",
    ],
    tips: [
      "Quer liberar espaço de forma segura? Desinstale programas que você não usa (tela Programas instalados) ou use a Limpeza do sistema. Apagar arquivos da pasta Installer à mão pode quebrar atualizações e desinstalações.",
      "O botão “Orientações da Microsoft” abre as páginas oficiais sobre o cache do Windows Installer.",
      "Sem administrador, o Raio-X pode não enxergar programas instalados só para outros usuários do computador; quando isso acontece, aparece em “Fontes consultadas e limites”.",
    ],
  },

  history: {
    intro: "Guarda tudo o que o Raio-X fez: arquivos movidos, itens enviados à Lixeira, chaves do registro e tarefas removidas. Daqui você desfaz o que precisar, mesmo depois de fechar e abrir o aplicativo.",
    steps: [
      "Cada operação aparece com a data, o tipo e quantos itens envolveu. Abra uma para ver os detalhes, item por item.",
      "Para desfazer uma organização de pasta, clique em “Desfazer”: os arquivos voltam aos lugares originais.",
      "Para chaves do registro e tarefas agendadas removidas, “Restaurar” reimporta as cópias de segurança.",
      "Itens enviados à Lixeira voltam pela própria Lixeira: clique em “Abrir Lixeira”, ache o item pelo nome (a coluna Local original ajuda) e escolha Restaurar.",
      "Clique em “Atualizar” para ver operações feitas agora há pouco.",
      "Para tirar uma operação da lista, clique em “Remover do histórico” no cartão dela. Sai uma de cada vez, sempre com confirmação.",
    ],
    terms: [
      ["Remover do histórico", "Tira só o registro da operação desta lista. Nenhum arquivo seu é apagado, movido ou restaurado."],
      ["Movimentação", "Arquivo mudado de pasta pelo Organizar pasta."],
      ["Lixeira", "Arquivo ou pasta enviado para a Lixeira do Windows. Se a Lixeira for esvaziada, não dá mais para restaurar."],
      ["Cópia de segurança (.reg / .xml)", "Cópia de uma chave do registro ou de uma tarefa, guardada antes de apagar."],
      ["(restaurado)", "Aparece no nome do arquivo quando o lugar original já estava ocupado. Os dois arquivos são preservados."],
    ],
    safety: [
      "Cada passo é gravado na hora, então o histórico sobrevive mesmo se o computador desligar no meio.",
      "Desfazer nunca sobrescreve: arquivos alterados depois da organização ficam onde estão, e itens que já foram recriados não são substituídos.",
      "Chaves do sistema e serviços pedem permissão de administrador para voltar. Um serviço restaurado só volta a valer depois de reiniciar o Windows.",
      "O registro removido do histórico vai para a Lixeira do Windows: restaurado por ela, volta a aparecer aqui. Se a operação ainda puder ser desfeita, o Raio-X avisa e pede uma confirmação a mais.",
    ],
    tips: ["Os registros ficam em %APPDATA%\\RaioXDoDisco\\operacoes. A tela Sobre mostra onde."],
  },

  settings: {
    intro: "Aqui você liga a integração opcional com o Claude (inteligência artificial da Anthropic), que dá sugestões melhores para o Organizar pasta, escolhe se as telas carregam ao abrir o app e vê as regras de proteção que o Raio-X segue.",
    steps: [
      "Em “Abertura do app”, deixe ligado para as telas já abrirem prontas, ou desligue para cada tela carregar só quando você entrar nela (vale na próxima abertura).",
      "Também em “Abertura do app”, “Avisar quando houver versão nova” faz o Raio-X consultar o GitHub toda vez que abre e mostrar uma faixa no topo se houver versão mais nova.",
      "Crie uma chave de API em console.anthropic.com, em API Keys, com a sua própria conta.",
      "Cole a chave no campo e salve.",
      "Para tirar a integração, clique em “Remover chave”.",
    ],
    terms: [
      ["Chave de API", "Uma senha que permite ao Raio-X usar o Claude pela sua conta. O uso pode ser cobrado pela Anthropic."],
      ["DPAPI", "Proteção do Windows que deixa só o seu usuário, neste computador, ler a chave guardada."],
      ["Avisar quando houver versão nova", "Toda vez que abre, o Raio-X consulta a lista de versões no GitHub. Se houver uma mais nova, aparece uma faixa no topo das telas (e um aviso no cartão da tela Sobre) com “Atualizar agora”, que sempre pergunta antes de trocar o programa. Fechar a faixa esconde o aviso até a próxima abertura."],
      ["Carregar as telas ao abrir", "Logo depois do Início, o Raio-X busca em segundo plano os dados das telas que se carregam sozinhas (Programas, Inicialização, Limpeza do sistema, Ferramentas, Histórico). Só lê: nada é alterado."],
    ],
    safety: [
      "A chave fica só neste computador, protegida pelo Windows.",
      "A cada pedido, o Raio-X mostra exatamente o que vai enviar (só nomes e tipos de arquivo, nunca o conteúdo) e só envia depois da sua autorização.",
      "Sem a chave, tudo continua funcionando, inclusive a organização de pastas, sem internet.",
    ],
  },

  about: {
    intro: "Mostra a versão do Raio-X, informações do computador (Windows, processador, memória) e as pastas onde o aplicativo guarda os dados dele, como histórico, configurações e registros.",
    steps: [
      "“Copiar informações” copia tudo para você colar numa mensagem quando for pedir ajuda ou relatar um problema.",
      "Em “Seus dados”, veja onde ficam as configurações, o histórico, as cópias do registro e os registros da limpeza; os botões ao lado copiam o caminho ou abrem a pasta no Explorador.",
      "“Abrir a Lixeira” leva direto à Lixeira do Windows.",
      "“Procurar versão nova” consulta no GitHub se existe uma versão mais nova do Raio-X. Se houver, “Baixar e instalar” baixa o programa novo, confere e pergunta antes de trocar; depois o Raio-X fecha e abre de novo já atualizado.",
      "“Versões no GitHub” abre a página com as versões publicadas.",
      "No fim da tela fica a licença: o Raio-X é gratuito e pode ser copiado e redistribuído, desde que cite o autor, não seja cobrado e não seja modificado (Creative Commons CC BY-NC-ND 4.0). “Ler a licença” abre o texto oficial.",
    ],
    safety: [
      "As informações do computador são lidas aqui e não são enviadas para lugar nenhum.",
      "Procurar versão nova só consulta a lista de versões no GitHub; nada sobre você ou o computador vai junto.",
      "Na atualização, o arquivo baixado é conferido com o SHA-256 publicado na página da versão; se não bater, ele é descartado e nada muda. Nada é baixado nem trocado sem a sua confirmação.",
      "A versão anterior não é apagada: fica na mesma pasta como “RaioXDoDisco (versão anterior …).exe”. Se algo der errado, é só abri-la.",
      "Como o repositório é privado, baixar precisa do programa “gh” do GitHub instalado e com login feito, como na consulta.",
      "O Raio-X roda sem administrador. A permissão só é pedida, pelo aviso do próprio Windows, nas poucas ações que precisam dela.",
    ],
  },
};
