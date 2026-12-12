# Política de privacidade do Raio-X do Disco

**Edição de análise para a Microsoft Store** · Atualizada em 12 de dezembro de 2026

Esta política se aplica à edição de análise do Raio-X do Disco para Windows, em formato MSIX, identificada na Microsoft Store pelo código `9MWVV87SH4S7`. A versão completa oferecida pelo instalador do GitHub tem recursos diferentes e está fora do escopo desta política.

**A análise é feita no seu computador.** O aplicativo funciona sem conta e sem conexão com a internet. Ele não envia automaticamente os dados da análise ao desenvolvedor ou a terceiros.

## O que o aplicativo lê

Você escolhe uma pasta local. O aplicativo consulta nomes, caminhos, identificadores de arquivos, tamanhos, atributos e datas de alteração nessa pasta e nas subpastas que sua conta do Windows pode acessar. Esses dados permitem calcular o espaço ocupado, reconhecer nomes que apontam para o mesmo arquivo e listar os arquivos maiores e mais antigos.

Somente quando você seleciona **Procurar repetidos**, o aplicativo também lê o conteúdo dos arquivos locais que podem ser cópias para compará-los. Você pode cancelar a leitura. A análise não exclui, move nem altera os arquivos originais.

## Onde ficam os dados

Você pode consultar os resultados nas listas do aplicativo. Eles ficam na memória durante o uso e são descartados quando você fecha o aplicativo. O Raio-X do Disco não cria um histórico das análises, não exibe anúncios e não inclui um serviço próprio de telemetria.

A interface utiliza o Microsoft Edge WebView2, que pode manter cache no perfil local. Os seletores do Windows podem lembrar pastas recentes. O Windows, o WebView2 e a Microsoft Store têm configurações e práticas de diagnóstico próprias, descritas na [Declaração de Privacidade da Microsoft](https://privacy.microsoft.com/pt-br/privacystatement).

## Relatórios que você salvar

Ao usar **Exportar CSV**, você escolhe onde criar o relatório. Ele pode conter nomes, caminhos completos, grupos de cópias, tamanhos e datas. O conteúdo dos arquivos analisados não é incluído. Os caminhos podem revelar seu nome de usuário ou outras informações pessoais.

O CSV é um arquivo de texto sem criptografia própria. Se quiser mantê-lo privado, escolha uma pasta local à qual somente você tenha acesso. Em uma pasta de rede, compartilhada ou sincronizada, o relatório pode ser armazenado em outro servidor ou ficar disponível para outras pessoas, conforme as permissões e configurações do serviço.

Você pode abrir, revisar e apagar o CSV no local em que o salvou. Revise o arquivo antes de compartilhá-lo. Desinstalar o aplicativo não remove os relatórios salvos fora dele.

## Dúvidas e contato

Use o [canal de suporte do Raio-X do Disco](https://github.com/rrartale/Raio-X/issues) para dúvidas sobre privacidade. As mensagens são públicas. Evite publicar documentos, dados pessoais, caminhos, capturas com informações privadas ou relatórios. O uso do canal está sujeito à [política de privacidade do GitHub](https://docs.github.com/pt/site-policy/privacy-policies/github-general-privacy-statement).
