# Raio-X do Disco

Descubra o que ocupa o seu disco e libere espaço com segurança. Para Windows 11 (64 bits), em português do Brasil. Gratuito.

## Baixar

**[Baixar a versão mais recente](https://github.com/rrartale/Raio-X/releases/latest)**: na página da versão, clique em `RaioXDoDisco-Setup-x.y.z.exe` e execute o arquivo.

- O instalador não pede administrador. Ele instala só para o seu usuário, cria o atalho no menu Iniciar (o da Área de Trabalho é opcional) e aparece em Configurações › Aplicativos, com desinstalador.
- O único requisito é o WebView2, que já vem no Windows 11.
- O arquivo não tem certificado de assinatura do Windows (Authenticode), então o Windows SmartScreen pode avisar ao abrir o arquivo baixado: clique em **Mais informações › Executar assim mesmo**. O aviso aparece só uma vez.
- Para atualizar depois, use o próprio programa: **Sobre › Procurar versão nova**. Ele baixa o instalador da versão nova, confere e pergunta antes de instalar.

## O que ele faz

- **Análise de espaço:** mostra as pastas e os arquivos que mais ocupam, em barras ou em mapa.
- **Limpeza do sistema:** mede as categorias da Limpeza de Disco do Windows e deixa a limpeza com as ferramentas do próprio Windows.
- **Arquivos inúteis, pastas vazias e arquivos repetidos:** encontra o que pode sair, sem marcar nada sozinho.
- **Programas instalados:** lista, desinstala pelo desinstalador oficial, procura sobras e atualiza pelo winget.
- **Inicialização:** mostra o que abre junto com o Windows e deixa ligar ou desligar.
- **Check-up:** uma varredura rápida, só de leitura, com os pontos de atenção do computador.
- **Histórico e desfazer:** tudo o que o Raio-X move ou manda para a Lixeira fica registrado e pode ser desfeito.

## Segurança

- O Raio-X abre sem administrador. A permissão só é pedida, pelo aviso do próprio Windows, nas poucas ações que precisam dela.
- Nada é apagado sem a sua confirmação. O que sai vai para a Lixeira, e o Histórico desfaz.
- Cada versão é assinada pelo autor. Antes de atualizar, o programa confere essa assinatura e o SHA-256 do instalador, que ficam nas notas da versão; se algo não confere, nada é instalado.

## Licença

Gratuito, com distribuição livre, sob a licença Creative Commons Atribuição-NãoComercial-SemDerivações 4.0 Internacional ([CC BY-NC-ND 4.0](https://creativecommons.org/licenses/by-nc-nd/4.0/deed.pt-br)): pode copiar e redistribuir, citando o autor, sem cobrar e sem modificar. O texto está em [LICENCA.txt](LICENCA.txt).

Copyright (c) 2026 rrartale
