import {
  AppstoreOutlined, BarChartOutlined, BranchesOutlined, ClearOutlined, CodeOutlined, CopyOutlined, DeleteOutlined, EyeOutlined, FileExclamationOutlined, FileProtectOutlined, FolderOpenOutlined,
  HddOutlined, HistoryOutlined, LockOutlined, PartitionOutlined, RightOutlined, RocketOutlined, ToolOutlined, UndoOutlined,
} from "@ant-design/icons";
import { PageHeader, useNav, VIEW_KEYS, type ViewKey } from "../Shell";

const FEATURES: { key: ViewKey; icon: React.ReactNode; title: string; text: string; color: string }[] = [
  { key: "drives", icon: <HddOutlined />, title: "Unidades", text: "Espaço de cada HD e SSD, com tipo e saúde do uso.", color: "#2a78d6" },
  { key: "scan", icon: <BarChartOutlined />, title: "Análise de espaço", text: "Maiores pastas e arquivos, em barras ou num mapa do disco.", color: "#7c5cd6" },
  { key: "apps", icon: <AppstoreOutlined />, title: "Programas instalados", text: "Datas, tamanhos, desinstalação e limpeza de sobras.", color: "#d4669a" },
  { key: "startup", icon: <RocketOutlined />, title: "Inicialização", text: "O que abre com o Windows, com desativar e desfazer.", color: "#e0603a" },
  { key: "system", icon: <ClearOutlined />, title: "Limpeza do sistema", text: "A Limpeza de Disco do Windows, explicada e medida.", color: "#d98a1e" },
  { key: "junk", icon: <FileExclamationOutlined />, title: "Arquivos inúteis", text: "Logs antigos, .tmp esquecidos e relatórios de falha.", color: "#b5532a" },
  { key: "empty", icon: <FolderOpenOutlined />, title: "Pastas vazias", text: "Pastas sem nenhum arquivo, que só poluem a navegação.", color: "#9a7b2f" },
  { key: "dups", icon: <CopyOutlined />, title: "Arquivos repetidos", text: "Fotos, vídeos e downloads iguais, comparados pelo conteúdo.", color: "#5b6bd6" },
  { key: "projects", icon: <CodeOutlined />, title: "Pastas de projetos", text: "node_modules, dist, .venv e outros artefatos recriáveis.", color: "#2f9e6e" },
  { key: "repo", icon: <BranchesOutlined />, title: "Sobras de repositório", text: "Worktrees integrados, clones e builds de um projeto Git.", color: "#8a6d3b" },
  { key: "organize", icon: <PartitionOutlined />, title: "Organizar pasta", text: "Proposta de subpastas e duplicados, com prévia.", color: "#1f9bb5" },
  { key: "tools", icon: <ToolOutlined />, title: "Ferramentas do Windows", text: "Restauração, serviços, SFC, DISM e outras, num lugar só.", color: "#3c8c5a" },
  { key: "history", icon: <HistoryOutlined />, title: "Histórico e desfazer", text: "Tudo o que foi feito, com desfazer em um clique.", color: "#6b7280" },
];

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

      <h2 className="about-h">O que ele faz</h2>
      <div className="about-features">
        {FEATURES.map((f) => (
          <button key={f.key} className="about-feature" onClick={() => nav.go(f.key)} style={{ ["--accent" as string]: f.color }}>
            <span className="about-feature-ico">{f.icon}</span>
            <span className="about-feature-body"><b>{f.title}</b><span>{f.text}</span></span>
            <RightOutlined className="about-feature-go" />
          </button>
        ))}
      </div>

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
