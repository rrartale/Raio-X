import { useCallback, useEffect, useState, version as reactVersion } from "react";
import { Alert, Button, Flex, Skeleton, Tag, Tooltip, Typography, version as antdVersion } from "antd";
import {
  CheckCircleFilled, CloudDownloadOutlined, CloudServerOutlined, CopyOutlined, DeleteOutlined, ExportOutlined, FileProtectOutlined, GiftOutlined, GithubOutlined, SafetyCertificateOutlined, WarningFilled,
} from "@ant-design/icons";
import { api, type AboutInfo, type UpdateInfo } from "../api";
import { PathActions } from "../components/common";
import { HelpButton } from "../components/HelpDrawer";
import { errMsg, fmtBytes, fmtDate, nf } from "../lib/format";
import { useUi } from "../lib/ui";
import { useNav } from "../Shell";
import pkg from "../../package.json";

const { Title, Text } = Typography;
const REPO = "https://github.com/rrartale/Raio-X";
const LICENSE_URL = "https://creativecommons.org/licenses/by-nc-nd/4.0/deed.pt-br";

export function AboutView({ active }: { active: boolean }) {
  const { toast } = useUi();
  const [info, setInfo] = useState<AboutInfo | null>(null);

  const load = useCallback(async () => {
    try { setInfo(await api.GetAboutInfo()); } catch (e) { toast(errMsg(e), "error"); }
  }, [toast]);
  useEffect(() => { if (active) load(); }, [active, load]);

  const open = (url: string) => api.OpenURL(url).catch((e) => toast(errMsg(e), "error"));
  // A versão nova (achada ao abrir, aqui ou no Check-up) aparece no cartão do
  // topo; o alerta embaixo fica só para “já está na mais nova” e para erros.
  const { update, noteUpdate, installUpdate } = useNav();
  const [upd, setUpd] = useState<{ busy: boolean; info?: UpdateInfo; error?: string }>({ busy: false });
  const checkUpdate = async () => {
    setUpd({ busy: true });
    try {
      const u = await api.CheckUpdate();
      noteUpdate(u);
      setUpd({ busy: false, info: u.newer ? undefined : u });
    } catch (e) { setUpd({ busy: false, error: errMsg(e) }); }
  };
  const copy = async () => {
    if (!info) return;
    const text = info.text + `Interface: React ${reactVersion} · Ant Design ${antdVersion} · AG Grid ${pkg.dependencies["ag-grid-community"]} · AG Charts ${pkg.dependencies["ag-charts-community"]}\n`;
    try { await api.CopyText(text); toast("Informações copiadas — cole onde quiser relatar um problema.", "ok"); } catch (e) { toast(errMsg(e), "error"); }
  };

  const b = info?.build, s = info?.system;
  const version = info?.version || pkg.version;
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
          {update && (
            <div className="about-update" role="status">
              <CloudDownloadOutlined className="about-update-ico" />
              <div style={{ flex: "1 1 220px", minWidth: 0 }}>
                <b>Versão {update.latest} disponível</b>
                {update.published ? <span className="muted"> · publicada em {fmtDate(update.published)}</span> : null}
                <div className="small muted">Você está usando a {update.current}. Baixar e trocar sempre pergunta antes; nada muda sozinho.</div>
              </div>
              <Flex gap={8} wrap>
                <Button onClick={() => open(update.url)}>O que mudou</Button>
                <Button type="primary" icon={<CloudDownloadOutlined />} onClick={() => installUpdate(update)}>Atualizar agora</Button>
              </Flex>
            </div>
          )}
        </div>
        <Flex vertical gap={8} className="about-hero-actions">
          <Flex justify="flex-end"><HelpButton view="about" title="Sobre" /></Flex>
          <Button icon={<CloudDownloadOutlined />} loading={upd.busy} onClick={checkUpdate}>Procurar versão nova</Button>
          <Button icon={<GithubOutlined />} onClick={() => open(REPO + "/releases")}>Versões no GitHub</Button>
          <Button icon={<CopyOutlined />} onClick={copy}>Copiar informações</Button>
        </Flex>
      </section>

      {upd.error && <Alert type="warning" showIcon closable onClose={() => setUpd({ busy: false })} style={{ marginBottom: 16 }}
        title="Não foi possível procurar uma versão nova" description={upd.error} />}
      {upd.info && !update && <Alert type="success" showIcon closable onClose={() => setUpd({ busy: false })} style={{ marginBottom: 16 }}
        title={<>Você já está com a versão mais nova{upd.info.latest ? <span className="muted"> (a última publicada é a {upd.info.latest})</span> : null}.</>} />}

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

      <section className="about-license">
        <span className="about-license-ico"><GiftOutlined /></span>
        <div style={{ flex: 1, minWidth: 0 }}>
          <b style={{ fontSize: 15 }}>Gratuito, com distribuição livre</b>
          <div style={{ marginTop: 4, lineHeight: 1.55 }}>
            Licenciado sob <b>Creative Commons Atribuição-NãoComercial-SemDerivações 4.0</b> (CC BY-NC-ND 4.0).
            Você pode copiar e redistribuir o programa em qualquer meio, desde que cite o autor, não cobre por ele e não distribua versões modificadas.
          </div>
          <div className="small muted" style={{ marginTop: 4 }}>O programa é fornecido “como está”, sem garantia de qualquer tipo.</div>
        </div>
        <Button icon={<ExportOutlined />} onClick={() => open(LICENSE_URL)}>Ler a licença</Button>
      </section>

      <footer className="about-foot">
        <img src="/appicon.png" alt="" width={20} height={20} />
        <span>Raio-X do Disco {version} · © {new Date().getFullYear()} rrartale · Gratuito, licença CC BY-NC-ND 4.0 · Feito no Brasil, em português</span>
      </footer>
    </div>
  );
}
