# Raio-X do Disco

Descubra o que ocupa o seu disco e libere espaço com segurança. Para Windows 11 (64 bits), em português do Brasil. Gratuito.

## Baixar

**[Baixar a versão mais recente](https://github.com/rrartale/Raio-X/releases/latest)**: na página da versão, clique em `RaioXDoDisco-Setup-x.y.z.exe` e execute o arquivo.

- O instalador não pede administrador. Ele instala só para o seu usuário, cria o atalho no menu Iniciar (o da Área de Trabalho é opcional) e aparece em Configurações › Aplicativos, com desinstalador.
- O único requisito é o WebView2, que já vem no Windows 11.
- O instalador não tem assinatura do Windows (Authenticode), por isso o Windows SmartScreen pode mostrar um aviso ao abrir o arquivo baixado. Não passe pelo aviso sem conferir o arquivo, como explicado abaixo.
- Para atualizar depois, use o próprio programa: **Sobre › Procurar versão nova**. Ele baixa o instalador da versão nova, confere e pergunta antes de instalar. Isso vale da versão 3.1.020 em diante; quem está numa versão anterior atualiza uma vez pelo instalador, como explicado abaixo.

### Conferir o arquivo baixado

As notas de cada versão trazem o SHA-256 do instalador. Para comparar, abra o PowerShell na pasta do download e rode, com o nome do arquivo que você baixou:

```powershell
Get-FileHash .\RaioXDoDisco-Setup-x.y.z.exe
```

O valor em **Hash** tem de ser igual ao **SHA-256** das notas da versão. Se for igual, clique em **Mais informações › Executar assim mesmo** no aviso do SmartScreen. Se for diferente, apague o arquivo e baixe de novo por esta página. O aviso aparece só uma vez: depois de instalado, o Raio-X abre sem ele.

### Quem está na versão 3.1.019 ou anterior

Nessas versões, o **Atualizar agora** responde que não foi possível baixar a versão nova e manda baixar pela página da versão. É o esperado: elas procuram um arquivo que deixou de ser publicado. A atualização é feita uma vez pelo instalador:

1. Baixe o instalador da versão mais recente pelo link acima e confira o arquivo.
2. Execute o instalador. Ele atualiza o Raio-X que já está instalado, na mesma pasta e com os mesmos atalhos. Se o Raio-X estiver aberto, feche-o antes ou deixe o instalador fechá-lo.
3. Abra o Raio-X. As configurações e o Histórico continuam como estavam, e daí em diante a atualização volta a ser pelo **Sobre**.

Se você usava o executável avulso (`RaioXDoDisco.exe`, sem instalar), o instalador cria a versão instalada e não mexe no arquivo antigo. As configurações e o Histórico ficam no seu perfil do Windows, e não ao lado do executável, então a versão instalada já abre com eles. Abra o Raio-X pelo menu Iniciar, confira as configurações e o Histórico e só então apague o arquivo antigo. Se o arquivo avulso tinha outro nome (por exemplo, `RaioXDoDisco (1).exe`), as preferências de tela, como o tema, voltam ao padrão; o Histórico continua.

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
- Cada versão é assinada pelo autor. Antes de atualizar, o programa confere essa assinatura e o SHA-256 do instalador, que ficam nas notas da versão; se algo não confere, nada é instalado. Essa assinatura é conferida pelo próprio Raio-X e não é a assinatura do Windows (Authenticode), que o instalador não tem.

## Privacidade

Consulte a [política de privacidade da edição de análise para a Microsoft Store](Privacidade-Microsoft-Store.md) para saber como o aplicativo lê arquivos e como proteger os relatórios CSV que você exporta.

## Licença

Gratuito, com distribuição livre, sob a licença Creative Commons Atribuição-NãoComercial-SemDerivações 4.0 Internacional ([CC BY-NC-ND 4.0](https://creativecommons.org/licenses/by-nc-nd/4.0/deed.pt-br)): pode copiar e redistribuir, citando o autor, sem cobrar e sem modificar. O texto está em [LICENCA.txt](LICENCA.txt).

Copyright (c) 2026 rrartale
