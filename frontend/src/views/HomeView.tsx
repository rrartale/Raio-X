import {
  DeleteOutlined, EyeOutlined, FileProtectOutlined, LockOutlined, RightOutlined, ToolOutlined, UndoOutlined,
} from "@ant-design/icons";
import { GROUPS, PageHeader, TITLES, useNav, VIEW_ICON, VIEW_KEYS, ViewIcon, type ViewKey } from "../Shell";

/** O que cada tela faz, numa frase (os cartões do Início). */
const TEXT: Partial<Record<ViewKey, string>> = {
  drives: "Espaço de cada HD e SSD, com tipo e saúde do uso.",
  scan: "Maiores pastas e arquivos, em barras ou num mapa do disco.",
  dups: "Fotos, vídeos e downloads iguais, comparados pelo conteúdo.",
  organize: "Proposta de subpastas e duplicados, com prévia.",
  system: "A Limpeza de Disco do Windows, explicada e medida.",
  junk: "Logs antigos, .tmp esquecidos e relatórios de falha.",
  empty: "Pastas sem nenhum arquivo, que só poluem a navegação.",
  projects: "node_modules, dist, .venv e outros artefatos recriáveis.",
  repo: "Worktrees integrados, clones e builds de um projeto Git.",
  apps: "Datas, tamanhos, desinstalação e limpeza de sobras.",
  startup: "O que abre com o Windows, com desativar e desfazer.",
  tools: "Restauração, serviços, SFC, DISM e outras, num lugar só.",
  history: "Tudo o que foi feito, com desfazer em um clique.",
  settings: "Integração com o Claude, proteções e preferências.",
  about: "Versão, atualização e informações do computador.",
};

const PROMISES: { icon: React.ReactNode; title: string; text: string }[] = [
  { icon: <EyeOutlined />, title: "Olhar não altera nada", text: "Toda análise é somente leitura. Nada muda sem uma prévia e a sua confirmação." },
  { icon: <LockOutlined />, title: "Sem administrador", text: "O app usa só as permissões da sua sessão. O aviso do Windows aparece apenas na ação que precisa dele." },
  { icon: <DeleteOutlined />, title: "Lixeira, não exclusão", text: "Arquivos e pastas vão para a Lixeira do Windows, de onde podem ser restaurados." },
  { icon: <FileProtectOutlined />, title: "Cópia antes de apagar", text: "Toda chave do registro é exportada para um arquivo .reg antes de ser removida." },
  { icon: <UndoOutlined />, title: "Tudo pode ser desfeito", text: "Cada operação fica registrada no Histórico, com desfazer quando possível." },
  { icon: <ToolOutlined />, title: "Ferramentas oficiais", text: "Limpezas do sistema são feitas pelo próprio Windows (Limpeza de Disco, DISM, powercfg)." },
];

/** Tela inicial: o que o app faz, as promessas de segurança e os atalhos. */
export function HomeView() {
  const nav = useNav();
  return (
    <div className="about">
      <PageHeader view="home" />

      <button className="home-checkup" onClick={() => nav.go("checkup")}>
        <ViewIcon view="checkup" size="lg" />
        <span style={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column", gap: 2 }}>
          <b style={{ fontSize: 16 }}>Fazer check-up</b>
          <span className="small muted">Uma varredura rápida, só de leitura, que mostra problemas, pontos de atenção e quanto espaço dá para liberar.</span>
        </span>
        <RightOutlined className="about-feature-go" />
      </button>

      {GROUPS.map((g, i) => (
        <section key={g.key} className="home-group" style={{ ["--accent" as string]: g.color, marginTop: i ? undefined : 4 }}>
          <div className="home-group-head">
            <span className="home-group-dot" />
            <div>
              <h2 className="about-h" style={{ margin: 0 }}>{g.title}</h2>
              <div className="small muted">{g.sub}</div>
            </div>
          </div>
          <div className="about-features">
            {g.views.map((v) => (
              <button key={v} className="about-feature" onClick={() => nav.go(v)}>
                <span className="about-feature-ico">{VIEW_ICON[v]}</span>
                <span className="about-feature-body"><b>{TITLES[v][0]}</b><span>{TEXT[v]}</span></span>
                <RightOutlined className="about-feature-go" />
              </button>
            ))}
          </div>
        </section>
      ))}

      <h2 className="about-h">Promessas de segurança</h2>
      <div className="about-promises">
        {PROMISES.map((p) => (
          <div key={p.title} className="about-promise">
            <span className="about-promise-ico">{p.icon}</span>
            <div><b>{p.title}</b><div className="small muted">{p.text}</div></div>
          </div>
        ))}
      </div>

      <h2 className="about-h">Atalhos de teclado</h2>
      <div className="about-keys">
        {[["F1", "Ajuda da tela aberta"], ["Ctrl+F", "Pesquisar na lista da tela"], ["F5", "Atualizar a tela (ou analisar de novo)"], ...VIEW_KEYS.map((v) => [v.key, v.label])].map(([k, t]) => (
          <div key={k} className="about-key"><kbd>{k}</kbd><span>{t}</span></div>
        ))}
      </div>
    </div>
  );
}
