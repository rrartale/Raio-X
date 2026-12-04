import { createContext, lazy, Suspense, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { App as AntApp, Button, ConfigProvider, Flex, Layout, Menu, Segmented, Spin, Typography } from "antd";
import {
  AppstoreOutlined, AuditOutlined, BarChartOutlined, CloseOutlined, CloudDownloadOutlined, RollbackOutlined, ScanOutlined, BranchesOutlined, ClearOutlined, CodeOutlined, CopyOutlined, FileExclamationOutlined, FolderOpenOutlined, HddOutlined, HistoryOutlined, HomeOutlined, InfoCircleOutlined, PartitionOutlined, RocketOutlined, SettingOutlined, ToolOutlined,
} from "@ant-design/icons";
import { HelpButton } from "./components/HelpDrawer";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { api, isMock, onEvent, type UpdateInfo } from "./api";
import { useUi, useViz, type ThemeMode } from "./lib/ui";
import { errMsg } from "./lib/format";
import { getPreload, getUpdateCheck } from "./lib/prefs";
import { useSelfUpdate } from "./lib/selfupdate";
import { MENU_GAP, MENU_ITEM_MAX, menuItemHeight } from "./lib/menufit";
import { HomeView } from "./views/HomeView";

// As outras telas carregam só quando são abertas pela primeira vez: o app
// abre mais rápido, e tabelas e gráficos (os pacotes mais pesados) só vêm
// com as telas que os usam.
const CheckupView = lazy(() => import("./views/CheckupView").then((m) => ({ default: m.CheckupView })));
const DrivesView = lazy(() => import("./views/DrivesView").then((m) => ({ default: m.DrivesView })));
const ScanView = lazy(() => import("./views/ScanView").then((m) => ({ default: m.ScanView })));
const AppsView = lazy(() => import("./views/AppsView").then((m) => ({ default: m.AppsView })));
const ProjectsView = lazy(() => import("./views/ProjectsView").then((m) => ({ default: m.ProjectsView })));
const RepoView = lazy(() => import("./views/RepoView").then((m) => ({ default: m.RepoView })));
const SystemView = lazy(() => import("./views/SystemView").then((m) => ({ default: m.SystemView })));
const StartupView = lazy(() => import("./views/StartupView").then((m) => ({ default: m.StartupView })));
const ToolsView = lazy(() => import("./views/ToolsView").then((m) => ({ default: m.ToolsView })));
const OrganizeView = lazy(() => import("./views/OrganizeView").then((m) => ({ default: m.OrganizeView })));
const HistoryView = lazy(() => import("./views/HistoryView").then((m) => ({ default: m.HistoryView })));
const SettingsView = lazy(() => import("./views/SettingsView").then((m) => ({ default: m.SettingsView })));
const AboutView = lazy(() => import("./views/AboutView").then((m) => ({ default: m.AboutView })));
const JunkView = lazy(() => import("./views/JunkView").then((m) => ({ default: m.JunkView })));
const EmptyView = lazy(() => import("./views/EmptyView").then((m) => ({ default: m.EmptyView })));
const DupView = lazy(() => import("./views/DupView").then((m) => ({ default: m.DupView })));
const MsiView = lazy(() => import("./views/MsiView").then((m) => ({ default: m.MsiView })));

export type ViewKey = "home" | "checkup" | "drives" | "scan" | "apps" | "startup" | "system" | "junk" | "empty" | "dups" | "projects" | "repo" | "organize" | "tools" | "msi" | "history" | "settings" | "about";

export const TITLES: Record<ViewKey, [string, string]> = {
  home: ["Início", "Descubra o que ocupa o seu disco e libere espaço com segurança."],
  checkup: ["Check-up", "Uma varredura rápida que encontra problemas, pontos de atenção e espaço para liberar — só lê, nada é alterado."],
  drives: ["Unidades", "Veja o espaço de cada HD e SSD e escolha o que analisar."],
  scan: ["Análise de espaço", "O que ocupa espaço — somente leitura, nada é alterado."],
  apps: ["Programas instalados", "Todos os programas e apps da Store, com data de instalação, atualização e tamanho."],
  startup: ["Inicialização", "O que abre sozinho quando o Windows liga: desative o que não precisa, sem desinstalar nada."],
  system: ["Limpeza do sistema", "Arquivos que o próprio Windows sabe limpar e os grandes consumidores de espaço — o Raio-X mede, o Windows apaga."],
  junk: ["Arquivos inúteis", "Logs antigos, temporários esquecidos e relatórios de falha que os programas deixam para trás — tudo vai para a Lixeira."],
  empty: ["Pastas vazias", "Pastas sem nenhum arquivo dentro, que sobram de instalações e cópias. As escolhidas vão para a Lixeira."],
  dups: ["Arquivos repetidos", "Arquivos com exatamente o mesmo conteúdo, numa pasta ou num disco inteiro. As cópias escolhidas vão para a Lixeira; uma de cada sempre fica."],
  projects: ["Pastas de projetos", "Encontre artefatos recriáveis (node_modules, dist, .venv…) e mande para a Lixeira com segurança."],
  repo: ["Sobras de repositório", "Worktrees já integrados, clones descartáveis, builds e temporários de um projeto Git — com o motivo de cada recomendação e envio à Lixeira."],
  organize: ["Organizar pasta", "Proposta de organização em subpastas com prévia completa e desfazer."],
  tools: ["Ferramentas do Windows", "As ferramentas oficiais do Windows para sistema, disco, diagnóstico e reparo, num lugar só."],
  msi: ["Auditoria do Windows Installer", "Analise os arquivos de instalação e atualização armazenados pelo Windows, identifique vínculos com programas instalados e possíveis inconsistências, sem comprometer a integridade do sistema."],
  history: ["Histórico e desfazer", "Operações concluídas, desfazer movimentações e restaurar da Lixeira."],
  settings: ["Configurações", "Integração opcional com o Claude e regras de proteção."],
  about: ["Sobre", "Versão, informações do computador e onde ficam os seus dados."],
};

export interface ScanRequest { id: string; root: string; seq: number }

/** Um achado do Check-up que você foi resolver em outra tela. */
export interface CheckupTrip { id: string; title: string; seq: number }

interface Nav {
  view: ViewKey;
  go: (v: ViewKey) => void;
  startScan: (path: string) => Promise<void>;
  scanReq: ScanRequest | null;
  scanPath: string;
  setScanPath: (p: string) => void;
  /** Sai do Check-up para resolver um achado: as outras telas mostram a faixa de volta. */
  goFromCheckup: (v: ViewKey, finding: { id: string; title: string }) => void;
  /** Pedido de verificar de novo ao voltar ao Check-up (o Check-up atende e limpa). */
  recheck: CheckupTrip | null;
  clearRecheck: () => void;
  /** Versão nova encontrada (ao abrir, no Sobre ou no Check-up); null se não há. */
  update: UpdateInfo | null;
  noteUpdate: (u: UpdateInfo) => void;
  /** Baixa, confere e troca o programa, sempre perguntando antes. */
  installUpdate: (u: UpdateInfo) => void;
}
const NavCtx = createContext<Nav | null>(null);
export const useNav = () => useContext(NavCtx)!;

/** Cabeçalho de cada tela: título, subtítulo e ações. */
export function PageHeader({ view, actions }: { view: ViewKey; actions?: ReactNode }) {
  return (
    // O Ajuda fica sempre no canto superior direito: o título encolhe e
    // quebra linha, os botões da tela ficam à esquerda do Ajuda.
    <Flex align="flex-start" justify="space-between" gap={16} className="page-header">
      <Flex gap={14} align="center" style={{ flex: "1 1 auto", minWidth: 0 }}>
        <ViewIcon view={view} size="lg" />
        <div style={{ minWidth: 0 }}>
          <Typography.Title level={3} style={{ margin: 0 }}>{TITLES[view][0]}</Typography.Title>
          <Typography.Text type="secondary">{TITLES[view][1]}</Typography.Text>
        </div>
      </Flex>
      <Flex gap={8} align="flex-start" style={{ flex: "0 1 auto", maxWidth: "65%" }}>
        {actions && <Flex gap={8} wrap justify="flex-end">{actions}</Flex>}
        <div style={{ flex: "none" }}><HelpButton view={view} title={TITLES[view][0]} /></div>
      </Flex>
    </Flex>
  );
}

/** Grupos do menu. Cada grupo tem uma cor fixa, que aparece no ícone do menu,
 *  no título de cada tela e nos cartões do Início. */
export type GroupKey = "space" | "clean" | "windows" | "safety";
export const GROUPS: { key: GroupKey; title: string; sub: string; color: string; views: ViewKey[] }[] = [
  { key: "space", title: "Espaço", sub: "Onde o espaço está e como organizar.", color: "#2a78d6", views: ["drives", "scan", "dups", "organize"] },
  { key: "clean", title: "Limpeza", sub: "O que pode ir para a Lixeira com segurança.", color: "#d98a1e", views: ["system", "junk", "empty", "projects", "repo"] },
  { key: "windows", title: "Windows", sub: "Programas, inicialização e ferramentas do sistema.", color: "#7c5cd6", views: ["apps", "startup", "tools"] },
  { key: "safety", title: "Segurança e ajustes", sub: "O que foi feito, como desfazer e as preferências do Raio-X.", color: "#2f9e6e", views: ["history", "settings", "about"] },
];
const NEUTRAL = "#6b7280";
/** O Check-up fica fora dos grupos, com cor própria. */
const CHECKUP_COLOR = "#1f9bb5";
/** O Início usa o azul-marinho do logo (mais claro nos temas escuros, em styles.css). */
const HOME_COLOR = "var(--home-color)";

export const VIEW_ICON: Record<ViewKey, ReactNode> = {
  home: <HomeOutlined />, checkup: <ScanOutlined />, drives: <HddOutlined />, scan: <BarChartOutlined />, apps: <AppstoreOutlined />, startup: <RocketOutlined />,
  system: <ClearOutlined />, junk: <FileExclamationOutlined />, empty: <FolderOpenOutlined />, dups: <CopyOutlined />, projects: <CodeOutlined />,
  repo: <BranchesOutlined />, organize: <PartitionOutlined />, tools: <ToolOutlined />, msi: <AuditOutlined />, history: <HistoryOutlined />,
  settings: <SettingOutlined />, about: <InfoCircleOutlined />,
};

/** Cor do grupo da tela (a Auditoria do Windows Installer fica com a de Ferramentas). */
export function viewColor(v: ViewKey): string {
  if (v === "checkup") return CHECKUP_COLOR;
  if (v === "home") return HOME_COLOR;
  const k = v === "msi" ? "tools" : v;
  return GROUPS.find((g) => g.views.includes(k))?.color ?? NEUTRAL;
}

/** Ícone da tela num quadradinho com a cor do grupo. */
export function ViewIcon({ view, size = "sm" }: { view: ViewKey; size?: "sm" | "lg" }) {
  return <span className={"view-ico " + size} style={{ ["--accent" as string]: viewColor(view) }}>{VIEW_ICON[view]}</span>;
}

const item = (k: ViewKey) => ({ key: k, icon: <ViewIcon view={k} />, label: TITLES[k][0] });
const MENU = [
  item("home"),
  item("checkup"),
  ...GROUPS.map((g) => ({ type: "group" as const, key: "g-" + g.key, label: g.title, children: g.views.map(item) })),
];
const MENU_VIEWS: ViewKey[] = ["home", "checkup", ...GROUPS.flatMap((g) => g.views)];
/** Altura de cada título de grupo no menu (igual ao CSS de .sider .ant-menu-item-group-title). */
const GROUP_TITLE_H = 26;

// A Auditoria do Windows Installer ("msi") não tem item próprio: abre de dentro
// de Ferramentas do Windows, que fica marcada no menu enquanto ela está aberta.

/** Atalhos: Alt+1…9 e Alt+0 trocam entre as telas principais. A ordem é fixa
 *  (a do menu antigo, antes dos grupos), para os atalhos de sempre não mudarem. */
const ALT_ORDER: ViewKey[] = ["drives", "scan", "apps", "startup", "system", "junk", "projects", "repo", "organize", "tools"];
export const VIEW_KEYS = ALT_ORDER.map((v, i) => ({ view: v, label: TITLES[v][0], key: "Alt+" + ((i + 1) % 10) }));

/** Telas que buscam os próprios dados ao serem abertas: entram na pré-carga. */
const PRELOAD: ViewKey[] = ["apps", "startup", "system", "tools", "history", "settings", "about"];

const modalOpen = () => [...document.querySelectorAll<HTMLElement>(".ant-modal-wrap")].some((w) => getComputedStyle(w).display !== "none");

export function Shell() {
  const { mode, dark, setMode } = useViz();
  const { showError } = useUi();
  const [view, setView] = useState<ViewKey>("home");
  const [visited, setVisited] = useState<Set<ViewKey>>(new Set(["home"]));
  const [scanReq, setScanReq] = useState<ScanRequest | null>(null);
  const [scanPath, setScanPath] = useState("");
  const [warm, setWarm] = useState<ViewKey | null>(null);

  // Pré-carga: logo depois de o Início aparecer, todas as telas são montadas
  // escondidas e as que buscam dados sozinhas são "acordadas" uma de cada vez,
  // para já estarem prontas quando forem abertas. As buscas que você dispara
  // (análise, arquivos inúteis, projetos…) continuam esperando o seu clique.
  // Dá para desligar em Configurações.
  useEffect(() => {
    if (!getPreload()) return;
    let alive = true;
    const timers: number[] = [];
    timers.push(window.setTimeout(() => {
      if (!alive) return;
      setVisited(new Set(MENU_VIEWS));
      PRELOAD.forEach((k, i) => timers.push(window.setTimeout(() => alive && setWarm(k), 400 + i * 700)));
      timers.push(window.setTimeout(() => alive && setWarm(null), 400 + PRELOAD.length * 700));
    }, 800));
    return () => { alive = false; timers.forEach(clearTimeout); };
  }, []);
  const on = (k: ViewKey) => view === k || warm === k;

  // Versão nova: consulta toda vez que o app abre (dá para desligar em
  // Configurações). Só avisa, com uma faixa no topo de todas as telas; baixar
  // e trocar o programa fica com você. Falhas ficam em silêncio (a tela Sobre
  // tem o botão para consultar e ver o motivo).
  const { notification } = AntApp.useApp();
  const selfUpdate = useSelfUpdate();
  const [update, setUpdate] = useState<UpdateInfo | null>(null);
  const [updateHidden, setUpdateHidden] = useState(false);
  const noteUpdate = useCallback((u: UpdateInfo) => setUpdate(u.newer ? u : null), []);
  useEffect(() => {
    if (!getUpdateCheck()) return;
    const t = window.setTimeout(async () => {
      try { noteUpdate(await api.CheckUpdate()); } catch { /* sem internet ou sem acesso: tenta de novo na próxima abertura */ }
    }, 2500);
    return () => clearTimeout(t);
  }, [noteUpdate]);

  // O Histórico não gravou um passo já feito: avisa, porque esse passo não
  // poderá ser desfeito pelo aplicativo (o item continua na Lixeira).
  useEffect(() => onEvent<string>("journal:error", (why) => {
    notification.warning({
      key: "journal", duration: 0, placement: "bottomRight",
      title: "Parte desta ação não ficou no Histórico",
      description: `A ação foi feita, mas o Raio-X não conseguiu anotar todos os itens, então eles não poderão ser desfeitos pela tela Histórico. O que foi apagado continua na Lixeira do Windows e pode ser restaurado por lá. Motivo: ${why}`,
    });
  }), [notification]);

  // Os itens do menu encolhem para caber todos na janela, sem barra de rolagem.
  const menuBox = useRef<HTMLDivElement>(null);
  const [itemH, setItemH] = useState(MENU_ITEM_MAX);
  useEffect(() => {
    const el = menuBox.current;
    if (!el) return;
    const fit = () => setItemH(menuItemHeight(el.clientHeight, MENU_VIEWS.length, GROUPS.length * GROUP_TITLE_H));
    const ro = new ResizeObserver(fit);
    ro.observe(el);
    fit();
    return () => ro.disconnect();
  }, []);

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

  // Ida e volta do Check-up: a faixa aparece nas outras telas até você voltar
  // (ou fechar); ao voltar por ela, o Check-up verifica de novo.
  const [trip, setTrip] = useState<CheckupTrip | null>(null);
  const [recheck, setRecheck] = useState<CheckupTrip | null>(null);
  const goFromCheckup = useCallback((v: ViewKey, f: { id: string; title: string }) => {
    setTrip((t) => ({ id: f.id, title: f.title, seq: (t?.seq ?? 0) + 1 }));
    go(v);
  }, [go]);
  const backToCheckup = () => { setRecheck(trip); setTrip(null); go("checkup"); };
  const clearRecheck = useCallback(() => setRecheck(null), []);

  const nav: Nav = { view, go, startScan, scanReq, scanPath, setScanPath, goFromCheckup, recheck, clearRecheck, update, noteUpdate, installUpdate: selfUpdate.install };
  const showUpdate = !!update && !updateHidden && view !== "about";
  const showTrip = !!trip && view !== "checkup";
  // As telas ficam montadas depois da primeira visita (mantêm filtros, seleção e rolagem).
  // Cada tela tem a própria proteção: um erro numa delas não apaga a janela inteira.
  const pane = (k: ViewKey, node: ReactNode) => (visited.has(k) || k === "scan" ? <div key={k} data-pane={k} style={{ display: view === k ? "block" : "none", ["--accent" as string]: viewColor(k) }}><ErrorBoundary name={TITLES[k][0]}><Suspense fallback={<Flex justify="center" style={{ padding: 64 }}><Spin size="large" /></Flex>}>{node}</Suspense></ErrorBoundary></div> : null);

  return (
    <NavCtx.Provider value={nav}>
      {selfUpdate.node}
      <Layout style={{ height: "100vh" }}>
        <Layout.Sider width={248} className="sider" theme={dark ? "dark" : "light"}>
          <div className="brand">
            <img src="/appicon.png" alt="" width={34} height={34} />
            <div>
              <div className="brand-name">Raio-X do Disco</div>
              <div className="brand-sub">{isMock ? "Prévia com dados simulados" : "Espaço, programas e limpeza"}</div>
            </div>
          </div>
          {/* Logo e Tema ficam no lugar; o menu se ajusta à altura que sobra e só rola em janelas muito baixas. */}
          <div ref={menuBox} style={{ flex: 1, minHeight: 0, overflowY: "auto", scrollbarWidth: "thin" }}>
            <ConfigProvider theme={{ components: { Menu: { itemHeight: itemH, itemMarginBlock: MENU_GAP } } }}>
              <Menu mode="inline" inlineIndent={18} selectedKeys={[view === "msi" ? "tools" : view]} items={MENU} onClick={(e) => go(e.key as ViewKey)} style={{ borderInlineEnd: 0, background: "transparent" }} />
            </ConfigProvider>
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
            {(showUpdate || showTrip) && (
              <div className="top-bars">
                {/* Na tela Sobre o aviso fica no cartão do topo, sem repetir aqui. */}
                {showUpdate && update && (
                  <div className="top-bar update-bar" role="status" style={{ ["--accent" as string]: "#2a78d6" }}>
                    <span className="view-ico sm"><CloudDownloadOutlined /></span>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <b>Versão nova do Raio-X: {update.latest}</b>
                      <span className="muted"> · você está usando a {update.current}. Baixar e trocar sempre pergunta antes.</span>
                    </div>
                    <Button onClick={() => api.OpenURL(update.url).catch(() => {})}>O que mudou</Button>
                    <Button type="primary" icon={<CloudDownloadOutlined />} onClick={() => selfUpdate.install(update)}>Atualizar agora</Button>
                    <Button type="text" aria-label="Fechar este aviso" title="Fechar (volta na próxima abertura)" icon={<CloseOutlined />} onClick={() => setUpdateHidden(true)} />
                  </div>
                )}
                {showTrip && trip && (
                  <div className="top-bar" style={{ ["--accent" as string]: viewColor("checkup") }}>
                    <ViewIcon view="checkup" />
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <b>Você veio do Check-up</b>
                      <span className="muted"> para resolver: {trip.title}</span>
                    </div>
                    <Button type="primary" icon={<RollbackOutlined />} onClick={backToCheckup}>Voltar e verificar de novo</Button>
                    <Button type="text" aria-label="Fechar esta faixa" icon={<CloseOutlined />} onClick={() => setTrip(null)} />
                  </div>
                )}
              </div>
            )}
            {pane("home", <HomeView />)}
            {pane("checkup", <CheckupView />)}
            {pane("drives", <DrivesView />)}
            {pane("scan", <ScanView active={view === "scan"} />)}
            {pane("apps", <AppsView active={on("apps")} />)}
            {pane("startup", <StartupView active={on("startup")} />)}
            {pane("system", <SystemView active={on("system")} />)}
            {pane("junk", <JunkView />)}
            {pane("empty", <EmptyView />)}
            {pane("dups", <DupView />)}
            {pane("projects", <ProjectsView />)}
            {pane("repo", <RepoView />)}
            {pane("organize", <OrganizeView active={on("organize")} />)}
            {pane("tools", <ToolsView active={on("tools")} />)}
            {pane("msi", <MsiView />)}
            {pane("history", <HistoryView active={on("history")} />)}
            {pane("settings", <SettingsView active={on("settings")} />)}
            {pane("about", <AboutView active={on("about")} />)}
          </div>
        </Layout.Content>
      </Layout>
    </NavCtx.Provider>
  );
}

