import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { Flex, Layout, Menu, Segmented, Typography } from "antd";
import {
  AppstoreOutlined, BarChartOutlined, BranchesOutlined, ClearOutlined, CodeOutlined, FileExclamationOutlined, HddOutlined, HistoryOutlined, HomeOutlined, InfoCircleOutlined, PartitionOutlined, RocketOutlined, SettingOutlined, ToolOutlined,
} from "@ant-design/icons";
import { HelpButton } from "./components/HelpDrawer";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { api, isMock } from "./api";
import { useUi, useViz, type ThemeMode } from "./lib/ui";
import { errMsg } from "./lib/format";
import { DrivesView } from "./views/DrivesView";
import { ScanView } from "./views/ScanView";
import { AppsView } from "./views/AppsView";
import { ProjectsView } from "./views/ProjectsView";
import { RepoView } from "./views/RepoView";
import { SystemView } from "./views/SystemView";
import { StartupView } from "./views/StartupView";
import { ToolsView } from "./views/ToolsView";
import { OrganizeView } from "./views/OrganizeView";
import { HistoryView } from "./views/HistoryView";
import { SettingsView } from "./views/SettingsView";
import { AboutView } from "./views/AboutView";
import { HomeView } from "./views/HomeView";
import { JunkView } from "./views/JunkView";

export type ViewKey = "home" | "drives" | "scan" | "apps" | "startup" | "system" | "junk" | "projects" | "repo" | "organize" | "tools" | "history" | "settings" | "about";

export const TITLES: Record<ViewKey, [string, string]> = {
  home: ["Início", "Descubra o que ocupa o seu disco e libere espaço com segurança."],
  drives: ["Unidades", "Veja o espaço de cada HD e SSD e escolha o que analisar."],
  scan: ["Análise de espaço", "O que ocupa espaço — somente leitura, nada é alterado."],
  apps: ["Programas instalados", "Todos os programas e apps da Store, com data de instalação, atualização e tamanho."],
  startup: ["Inicialização", "O que abre sozinho quando o Windows liga: desative o que não precisa, sem desinstalar nada."],
  system: ["Limpeza do sistema", "Arquivos que o próprio Windows sabe limpar e os grandes consumidores de espaço — o Raio-X mede, o Windows apaga."],
  junk: ["Arquivos inúteis", "Logs antigos, temporários esquecidos e relatórios de falha que os programas deixam para trás — tudo vai para a Lixeira."],
  projects: ["Pastas de projetos", "Encontre artefatos recriáveis (node_modules, dist, .venv…) e mande para a Lixeira com segurança."],
  repo: ["Sobras de repositório", "Worktrees já integrados, clones descartáveis, builds e temporários de um projeto Git — com o motivo de cada recomendação e envio à Lixeira."],
  organize: ["Organizar pasta", "Proposta de organização em subpastas com prévia completa e desfazer."],
  tools: ["Ferramentas do Windows", "As ferramentas oficiais do Windows para sistema, disco, diagnóstico e reparo, num lugar só."],
  history: ["Histórico e desfazer", "Operações concluídas, desfazer movimentações e restaurar da Lixeira."],
  settings: ["Configurações", "Integração opcional com o Claude e regras de proteção."],
  about: ["Sobre", "Versão, informações do computador e onde ficam os seus dados."],
};

export interface ScanRequest { id: string; root: string; seq: number }

interface Nav {
  view: ViewKey;
  go: (v: ViewKey) => void;
  startScan: (path: string) => Promise<void>;
  scanReq: ScanRequest | null;
  scanPath: string;
  setScanPath: (p: string) => void;
}
const NavCtx = createContext<Nav | null>(null);
export const useNav = () => useContext(NavCtx)!;

/** Cabeçalho de cada tela: título, subtítulo e ações. */
export function PageHeader({ view, actions }: { view: ViewKey; actions?: ReactNode }) {
  return (
    <Flex align="flex-start" justify="space-between" gap={16} wrap className="page-header">
      <div>
        <Typography.Title level={3} style={{ margin: 0 }}>{TITLES[view][0]}</Typography.Title>
        <Typography.Text type="secondary">{TITLES[view][1]}</Typography.Text>
      </div>
      <Flex gap={8} wrap>
        {actions}
        <HelpButton view={view} title={TITLES[view][0]} />
      </Flex>
    </Flex>
  );
}

const MENU = [
  { key: "home", icon: <HomeOutlined />, label: "Início" },
  { key: "drives", icon: <HddOutlined />, label: "Unidades" },
  { key: "scan", icon: <BarChartOutlined />, label: "Análise de espaço" },
  { key: "apps", icon: <AppstoreOutlined />, label: "Programas instalados" },
  { key: "startup", icon: <RocketOutlined />, label: "Inicialização" },
  { key: "system", icon: <ClearOutlined />, label: "Limpeza do sistema" },
  { key: "junk", icon: <FileExclamationOutlined />, label: "Arquivos inúteis" },
  { key: "projects", icon: <CodeOutlined />, label: "Pastas de projetos" },
  { key: "repo", icon: <BranchesOutlined />, label: "Sobras de repositório" },
  { key: "organize", icon: <PartitionOutlined />, label: "Organizar pasta" },
  { key: "tools", icon: <ToolOutlined />, label: "Ferramentas do Windows" },
  { key: "history", icon: <HistoryOutlined />, label: "Histórico e desfazer" },
  { key: "settings", icon: <SettingOutlined />, label: "Configurações" },
  { key: "about", icon: <InfoCircleOutlined />, label: "Sobre" },
];

/** Atalhos: Alt+1…9 e Alt+0 trocam de tela (na ordem do menu, sem contar o Início). */
export const VIEW_KEYS = MENU.filter((m) => m.key !== "home").slice(0, 10).map((m, i) => ({ view: m.key as ViewKey, label: m.label, key: "Alt+" + ((i + 1) % 10) }));

const modalOpen = () => [...document.querySelectorAll<HTMLElement>(".ant-modal-wrap")].some((w) => getComputedStyle(w).display !== "none");

export function Shell() {
  const { mode, dark, setMode } = useViz();
  const { showError } = useUi();
  const [view, setView] = useState<ViewKey>("home");
  const [visited, setVisited] = useState<Set<ViewKey>>(new Set(["home"]));
  const [scanReq, setScanReq] = useState<ScanRequest | null>(null);
  const [scanPath, setScanPath] = useState("");

  const go = useCallback((v: ViewKey) => {
    setView(v);
    setVisited((s) => (s.has(v) ? s : new Set(s).add(v)));
    document.querySelector(".content")?.scrollTo({ top: 0 });
  }, []);

  const startScan = useCallback(async (path: string) => {
    const p = (path || "").trim();
    if (!p) { showError("Informe uma pasta", "Digite um caminho ou escolha uma unidade."); return; }
    try {
      const id = await api.StartScan(p);
      setScanReq((r) => ({ id, root: p, seq: (r?.seq ?? 0) + 1 }));
      go("scan");
    } catch (e) { showError("Não foi possível iniciar a análise", errMsg(e)); }
  }, [go, showError]);

  // Atalhos de teclado. F5 e Ctrl+R recarregariam a página inteira (perdendo
  // análises e filtros): viram o "Atualizar" da tela aberta.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const pane = () => document.querySelector<HTMLElement>(`[data-pane="${view}"]`);
      const k = e.key.toLowerCase();
      if (e.altKey && !e.ctrlKey && !e.shiftKey && /^Digit[0-9]$/.test(e.code)) {
        const d = Number(e.code.slice(5));
        const target = VIEW_KEYS[(d + 9) % 10];
        if (target && !modalOpen()) { e.preventDefault(); go(target.view); }
        return;
      }
      if (e.key === "F1") {
        e.preventDefault();
        if (!modalOpen()) pane()?.querySelector<HTMLButtonElement>('button[data-hotkey="help"]')?.click();
        return;
      }
      if (e.key === "F5" || (e.ctrlKey && !e.altKey && k === "r")) {
        e.preventDefault();
        if (modalOpen()) return;
        const b = pane()?.querySelector<HTMLButtonElement>('button[data-hotkey="refresh"]:not([disabled])');
        b?.click();
        return;
      }
      if (e.ctrlKey && !e.altKey && !e.shiftKey && k === "f") {
        if (modalOpen()) return;
        const inp = pane()?.querySelector<HTMLInputElement>('input[data-hotkey="search"]');
        if (inp) { e.preventDefault(); inp.focus(); inp.select(); }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [view, go]);

  const nav: Nav = { view, go, startScan, scanReq, scanPath, setScanPath };
  // As telas ficam montadas depois da primeira visita (mantêm filtros, seleção e rolagem).
  // Cada tela tem a própria proteção: um erro numa delas não apaga a janela inteira.
  const pane = (k: ViewKey, node: ReactNode) => (visited.has(k) || k === "scan" ? <div key={k} data-pane={k} style={{ display: view === k ? "block" : "none" }}><ErrorBoundary name={TITLES[k][0]}>{node}</ErrorBoundary></div> : null);

  return (
    <NavCtx.Provider value={nav}>
      <Layout style={{ height: "100vh" }}>
        <Layout.Sider width={248} className="sider" theme={dark ? "dark" : "light"}>
          <div className="brand">
            <img src="/appicon.png" alt="" width={34} height={34} />
            <div>
              <div className="brand-name">Raio-X do Disco</div>
              <div className="brand-sub">{isMock ? "Prévia com dados simulados" : "Espaço, programas e limpeza"}</div>
            </div>
          </div>
          {/* Em janelas baixas só o menu rola; logo e Tema ficam no lugar. */}
          <div style={{ flex: 1, minHeight: 0, overflowY: "auto", scrollbarWidth: "thin" }}>
            <Menu mode="inline" selectedKeys={[view]} items={MENU} onClick={(e) => go(e.key as ViewKey)} style={{ borderInlineEnd: 0, background: "transparent" }} />
          </div>
          <div className="sider-foot">
            <div className="theme-label">Tema</div>
            <Segmented<ThemeMode> block size="small" value={mode} onChange={setMode} options={[
              { value: "light", label: "Claro" },
              { value: "gray", label: "Cinza" },
              { value: "dark", label: "Escuro" },
            ]} />
          </div>
        </Layout.Sider>
        <Layout.Content className="content">
          <div className="content-inner">
            {pane("home", <HomeView />)}
            {pane("drives", <DrivesView />)}
            {pane("scan", <ScanView active={view === "scan"} />)}
            {pane("apps", <AppsView active={view === "apps"} />)}
            {pane("startup", <StartupView active={view === "startup"} />)}
            {pane("system", <SystemView active={view === "system"} />)}
            {pane("junk", <JunkView />)}
            {pane("projects", <ProjectsView />)}
            {pane("repo", <RepoView />)}
            {pane("organize", <OrganizeView active={view === "organize"} />)}
            {pane("tools", <ToolsView active={view === "tools"} />)}
            {pane("history", <HistoryView active={view === "history"} />)}
            {pane("settings", <SettingsView active={view === "settings"} />)}
            {pane("about", <AboutView active={view === "about"} />)}
          </div>
        </Layout.Content>
      </Layout>
    </NavCtx.Provider>
  );
}

