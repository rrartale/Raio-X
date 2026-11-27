import { useCallback, useEffect, useState, version as reactVersion } from "react";
import { Button, Flex, Skeleton, Tag, Tooltip, Typography, version as antdVersion } from "antd";
import {
  AppstoreOutlined, BarChartOutlined, CheckCircleFilled, ClearOutlined, CloudServerOutlined, CodeOutlined, CopyOutlined, DeleteOutlined,
  EyeOutlined, FileProtectOutlined, GithubOutlined, HddOutlined, HistoryOutlined, LockOutlined, PartitionOutlined, RightOutlined, RocketOutlined,
  SafetyCertificateOutlined, ToolOutlined, UndoOutlined, WarningFilled,
} from "@ant-design/icons";
import { api, type AboutInfo } from "../api";
import { useNav, VIEW_KEYS, type ViewKey } from "../Shell";
import { PathActions } from "../components/common";
import { errMsg, fmtBytes, fmtDate, nf } from "../lib/format";
import { useUi } from "../lib/ui";
import pkg from "../../package.json";

const { Title, Text } = Typography;
const REPO = "https://github.com/rrartale/Raio-X";

const FEATURES: { key: ViewKey; icon: React.ReactNode; title: string; text: string; color: string }[] = [
  { key: "drives", icon: <HddOutlined />, title: "Unidades", text: "Espaço de cada HD e SSD, com tipo e saúde do uso.", color: "#2a78d6" },
  { key: "scan", icon: <BarChartOutlined />, title: "Análise de espaço", text: "Pastas, categorias e os maiores arquivos, em segundos.", color: "#7c5cd6" },
  { key: "apps", icon: <AppstoreOutlined />, title: "Programas instalados", text: "Datas, tamanhos, desinstalação e limpeza de sobras.", color: "#d4669a" },
  { key: "startup", icon: <RocketOutlined />, title: "Inicialização", text: "O que abre com o Windows, com desativar e desfazer.", color: "#e0603a" },
  { key: "system", icon: <ClearOutlined />, title: "Limpeza do sistema", text: "A Limpeza de Disco do Windows, explicada e medida.", color: "#d98a1e" },
  { key: "projects", icon: <CodeOutlined />, title: "Pastas de projetos", text: "node_modules, dist, .venv e outros artefatos recriáveis.", color: "#2f9e6e" },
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

export function AboutView({ active }: { active: boolean }) {
  const { toast } = useUi();
  const nav = useNav();
  const [info, setInfo] = useState<AboutInfo | null>(null);

  const load = useCallback(async () => {
    try { setInfo(await api.GetAboutInfo()); } catch (e) { toast(errMsg(e), "error"); }
  }, [toast]);
  useEffect(() => { if (active) load(); }, [active, load]);

  const open = (url: string) => api.OpenURL(url).catch((e) => toast(errMsg(e), "error"));
  const copy = async () => {
    if (!info) return;
    const text = info.text + `Interface: React ${reactVersion} · Ant Design ${antdVersion} · AG Grid ${pkg.dependencies["ag-grid-community"]} · AG Charts ${pkg.dependencies["ag-charts-community"]}\n`;
    try { await api.CopyText(text); toast("Informações copiadas — cole onde quiser relatar um problema.", "ok"); } catch (e) { toast(errMsg(e), "error"); }
  };

  const b = info?.build, s = info?.system;
  const version = info?.version || pkg.version;
  const stack: [string, string][] = [
    ["Go", b?.goVersion || "…"], ["Wails", b?.wailsVersion || "3"], ["React", reactVersion], ["Ant Design", antdVersion],
    ["AG Grid", pkg.dependencies["ag-grid-community"]], ["AG Charts", pkg.dependencies["ag-charts-community"]],
    ["TypeScript", pkg.devDependencies.typescript.replace(/^\^/, "")], ["Vite", pkg.devDependencies.vite.replace(/^\^/, "")],
  ];
  const sysRows: [string, React.ReactNode][] = s ? [
    ["Windows", <>{s.windows}{s.displayVer && <span className="muted"> · {s.displayVer}</span>}</>],
    ["Build do Windows", <span className="mono">{s.build}</span>],
    ["Processador", <>{s.cpu || "—"}<span className="muted"> · {s.cores} núcleos lógicos</span></>],
    ["Memória", fmtBytes(s.ram)],
    ["WebView2", s.webView2 ? <span className="mono">{s.webView2}</span> : <span className="faint">não identificado</span>],
    ["Ligado desde", s.bootTime ? fmtDate(s.bootTime) + " " + new Date(s.bootTime).toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" }) : "—"],
    ["Permissões", s.elevated
      ? <span className="warn-text"><WarningFilled /> Executando como administrador — não é necessário; prefira abrir normalmente</span>
      : <span className="ok-text"><CheckCircleFilled /> Sem administrador, como deve ser</span>],
  ] : [];
  const dataRows: [string, string, string][] = info ? [
    ["Dados do aplicativo", info.dataDir, "Configurações, lista de desinstalações e tamanhos das pastas da última análise (para comparar)"],
    ["Histórico de operações", info.journalDir, nf.format(info.operations) + (info.operations === 1 ? " operação registrada" : " operações registradas")],
    ["Cópias do registro (.reg)", info.backupDir, "Feitas antes de apagar qualquer chave"],
    ["Registros da limpeza do sistema", info.systemDir, "Scripts e saídas das ferramentas do Windows"],
  ] : [];

  return (
    <div className="about">
      <section className="about-hero">
        <div className="about-hero-glow" />
        <img className="about-logo" src="/appicon.png" alt="" width={96} height={96} />
        <div className="about-hero-text">
          <Title level={1} style={{ margin: 0, letterSpacing: "-0.02em" }}>Raio-X do Disco</Title>
          <div className="about-tagline">Descubra o que ocupa o seu disco e libere espaço com segurança.</div>
          <Flex gap={8} wrap style={{ marginTop: 14 }}>
            <Tag className="about-chip strong">Versão {version}</Tag>
            {b?.commit && (
              <Tooltip title={b.modified ? "Gerado com alterações ainda não salvas no Git" : "Código-fonte desta versão"}>
                <Tag className="about-chip"><span className="mono">{b.commit}</span>{b.commitTime ? " · " + fmtDate(b.commitTime) : ""}{b.modified ? " *" : ""}</Tag>
              </Tooltip>
            )}
            <Tag className="about-chip">Windows · 64 bits</Tag>
            <Tag className="about-chip">Português do Brasil</Tag>
            {s && !s.elevated && <Tag className="about-chip ok" icon={<SafetyCertificateOutlined />}>Sem administrador</Tag>}
          </Flex>
        </div>
        <Flex vertical gap={8} className="about-hero-actions">
          <Button icon={<GithubOutlined />} onClick={() => open(REPO + "/releases")}>Versões no GitHub</Button>
          <Button icon={<CopyOutlined />} onClick={copy}>Copiar informações</Button>
        </Flex>
      </section>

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
        {[["Ctrl+F", "Pesquisar na lista da tela"], ["F5", "Atualizar a tela (ou analisar de novo)"], ...VIEW_KEYS.map((v) => [v.key, v.label])].map(([k, t]) => (
          <div key={k} className="about-key"><kbd>{k}</kbd><span>{t}</span></div>
        ))}
      </div>

      <div className="about-cols">
        <div className="about-card">
          <h3><CloudServerOutlined /> Este computador</h3>
          {s ? (
            <dl className="about-dl">
              {sysRows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
            </dl>
          ) : <Skeleton active title={false} paragraph={{ rows: 6 }} style={{ marginBottom: 12 }} />}
          <Text type="secondary" className="small">Lido localmente; nada disso sai do seu computador.</Text>
        </div>
        <div className="about-card">
          <h3><FileProtectOutlined /> Seus dados</h3>
          {!info && <Skeleton active title={false} paragraph={{ rows: 6 }} />}
          <div className="about-paths">
            {dataRows.map(([k, p, note]) => (
              <div key={k} className="about-path">
                <div style={{ minWidth: 0 }}>
                  <b>{k}</b>
                  <div className="mono small muted">{p || "—"}</div>
                  <div className="small faint">{note}</div>
                </div>
                {p && <PathActions path={p} />}
              </div>
            ))}
          </div>
          <Button size="small" icon={<DeleteOutlined />} style={{ marginTop: 10 }} onClick={() => api.OpenRecycleBin().catch((e) => toast(errMsg(e), "error"))}>Abrir a Lixeira</Button>
        </div>
      </div>

      <h2 className="about-h">Feito com</h2>
      <div className="about-stack">
        {stack.map(([n, v]) => <span key={n} className="about-tech"><b>{n}</b><span className="mono">{v}</span></span>)}
      </div>

      <footer className="about-foot">
        <img src="/appicon.png" alt="" width={20} height={20} />
        <span>Raio-X do Disco {version} · © {new Date().getFullYear()} rrartale · Feito no Brasil, em português</span>
      </footer>
    </div>
  );
}
