import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Flex, Skeleton, Tag, Tooltip } from "antd";
import {
  AlertOutlined, AuditOutlined, BugOutlined, CheckCircleFilled, ClearOutlined, CodeOutlined, DashboardOutlined, DatabaseOutlined,
  DesktopOutlined, FileSearchOutlined, GlobalOutlined, HddOutlined, HistoryOutlined, InfoCircleOutlined, LineChartOutlined, PartitionOutlined,
  ProfileOutlined, SafetyOutlined, ScheduleOutlined, SettingOutlined, ThunderboltOutlined, ToolOutlined, UsbOutlined, WarningFilled,
} from "@ant-design/icons";
import { api, type RestoreStatus, type WindowsTool } from "../api";
import { PageHeader, useNav } from "../Shell";
import { errMsg, fmtDate } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";
import { WindowsUpdateRepair } from "../components/WindowsUpdateRepair";

const ICON: Record<string, React.ReactNode> = {
  protection: <SafetyOutlined />, restore: <HistoryOutlined />, services: <SettingOutlined />, tasks: <ScheduleOutlined />,
  features: <PartitionOutlined />, devices: <UsbOutlined />, cleanmgr: <ClearOutlined />, defrag: <ThunderboltOutlined />,
  diskmgmt: <HddOutlined />, resmon: <DashboardOutlined />, reliability: <LineChartOutlined />, events: <ProfileOutlined />,
  msinfo: <InfoCircleOutlined />, dxdiag: <DesktopOutlined />, sfc: <FileSearchOutlined />, dism: <DatabaseOutlined />,
  chkdsk: <BugOutlined />, dns: <GlobalOutlined />,
};

const GROUPS: { key: string; title: string; sub: string; color: string }[] = [
  { key: "system", title: "Sistema", sub: "Configurações que o Windows esconde em vários lugares.", color: "#2a78d6" },
  { key: "disk", title: "Disco", sub: "Espaço, otimização e partições.", color: "#d98a1e" },
  { key: "diag", title: "Diagnóstico", sub: "Para entender o que está deixando o computador lento ou instável.", color: "#7c5cd6" },
  { key: "repair", title: "Reparo", sub: "Comandos oficiais de verificação. Abrem numa janela do Windows, onde você acompanha tudo.", color: "#2f9e6e" },
];

export function ToolsView({ active }: { active: boolean }) {
  const { toast, showError, confirm } = useUi();
  const busy = useBusy();
  const { go } = useNav();
  const [tools, setTools] = useState<WindowsTool[] | null>(null);
  const [rs, setRs] = useState<RestoreStatus | null>(null);

  const load = useCallback(async () => {
    try {
      const [t, r] = await Promise.all([api.ListWindowsTools(), api.GetRestoreStatus()]);
      setTools(t || []); setRs(r);
    } catch (e) { toast(errMsg(e), "error"); setTools((t) => t || []); }
  }, [toast]);
  useEffect(() => { if (active) load(); }, [active, load]);

  const run = useCallback(async (t: WindowsTool) => {
    if (t.console && t.admin) {
      const ok = await confirm({
        title: t.name, okText: "Abrir (pede administrador)", icon: ICON[t.id],
        content: (
          <>
            <p>{t.description}</p>
            <p>O Raio-X abre uma janela do Prompt de Comando como administrador e roda:</p>
            <div className="current-path">{t.command}</div>
            <p className="muted" style={{ marginTop: 12 }}>Acompanhe o andamento na própria janela. Ao terminar, ela continua aberta para você ler o resultado; feche quando quiser.</p>
          </>
        ),
      });
      if (!ok) return;
    }
    try {
      await api.RunWindowsTool(t.id);
      toast(t.admin ? `${t.name}: aprove o aviso do Windows para abrir.` : `${t.name} aberto.`, "ok");
    } catch (e) { toast(errMsg(e), "error"); }
  }, [confirm, toast]);

  const createPoint = useCallback(async () => {
    busy.open("Criando ponto de restauração", "Aprove o aviso de administrador do Windows. Pode levar alguns minutos…");
    try {
      const r = await api.CreateRestorePoint("Raio-X: ponto criado manualmente");
      busy.close();
      if (r.status === "created") toast(r.message, "ok");
      else if (r.status === "recent") toast(r.message + (r.when ? " Ponto mais recente: " + fmtDate(r.when, true) + "." : ""), "info");
      else showError("O ponto de restauração não foi criado", r.message);
    } catch (e) { busy.close(); showError("O ponto de restauração não foi criado", e); }
    load();
  }, [busy, toast, showError, load]);

  const header = <PageHeader view="tools" />;
  if (!tools) return <>{header}<Skeleton active /></>;

  return (
    <>
      {header}
      <div className={"tools-restore" + (rs?.enabled ? "" : " off")}>
        <span className="tools-restore-ico">{rs?.enabled ? <SafetyOutlined /> : <AlertOutlined />}</span>
        <div style={{ flex: 1, minWidth: 0 }}>
          <b style={{ fontSize: 15 }}>Pontos de restauração</b>
          <div className="small" style={{ marginTop: 2 }}>
            {rs?.enabled
              ? <span className="ok-text"><CheckCircleFilled /> A Proteção do Sistema está ligada.</span>
              : <span className="warn-text"><WarningFilled /> A Proteção do Sistema está desligada: o Windows não guarda pontos para voltar atrás.</span>}
            <span className="muted"> Um ponto de restauração permite desfazer mudanças no Windows (registro, drivers, programas) sem tocar nos seus documentos.</span>
          </div>
        </div>
        <Flex gap={8} wrap>
          {rs?.enabled ? (
            <Tooltip title="O Windows cria no máximo um ponto por programa a cada 24 horas; se já houver um recente, ele é mantido.">
              <Button type="primary" icon={<SafetyOutlined />} onClick={createPoint}>Criar ponto agora 🛡</Button>
            </Tooltip>
          ) : (
            <Button type="primary" icon={<SafetyOutlined />} onClick={() => run(tools.find((t) => t.id === "protection")!)}>Ligar a Proteção do Sistema 🛡</Button>
          )}
          <Button icon={<HistoryOutlined />} onClick={() => run(tools.find((t) => t.id === "restore")!)} disabled={!tools.some((t) => t.id === "restore")}>Voltar a um ponto 🛡</Button>
        </Flex>
      </div>
      <WindowsUpdateRepair active={active} />

      {GROUPS.map((g) => {
        const list = tools.filter((t) => t.group === g.key);
        if (!list.length) return null;
        return (
          <section key={g.key} style={{ marginTop: 24 }}>
            <h2 className="about-h" style={{ margin: "0 0 2px" }}>{g.title}</h2>
            <div className="small muted" style={{ marginBottom: 12 }}>{g.sub}</div>
            {g.key === "repair" && (
              <Alert type="info" showIcon icon={<ToolOutlined />} style={{ marginBottom: 12 }}
                title="Ordem recomendada quando o Windows está com problemas: DISM, depois SFC."
                description="O DISM conserta o repositório de onde o SFC tira as cópias boas. Nenhum dos dois mexe nos seus arquivos pessoais." />
            )}
            <div className="about-features">
              {g.key === "diag" && (
                <button className="about-feature" onClick={() => go("msi")} style={{ ["--accent" as string]: g.color, gridColumn: "span 2" }}>
                  <span className="about-feature-ico"><AuditOutlined /></span>
                  <span className="about-feature-body">
                    <b>Auditoria do Windows Installer<Tag variant="filled" style={{ marginLeft: 6, marginInlineEnd: 0, fontWeight: 400 }}>do Raio-X · somente leitura</Tag></b>
                    <span>Analise os arquivos de instalação e atualização armazenados pelo Windows, identifique vínculos com programas instalados e possíveis inconsistências, sem comprometer a integridade do sistema.</span>
                  </span>
                </button>
              )}
              {list.map((t) => (
                <button key={t.id} className="about-feature" onClick={() => run(t)} style={{ ["--accent" as string]: g.color }}>
                  <span className="about-feature-ico">{ICON[t.id] || <CodeOutlined />}</span>
                  <span className="about-feature-body">
                    <b>{t.name}{t.admin && <Tag variant="filled" style={{ marginLeft: 6, marginInlineEnd: 0, fontWeight: 400 }}>🛡 administrador</Tag>}</b>
                    <span>{t.description}</span>
                    {t.console && <span className="mono" style={{ wordBreak: "normal", marginTop: 2 }}>{t.command}</span>}
                  </span>
                </button>
              ))}
            </div>
          </section>
        );
      })}
      <p className="small faint" style={{ marginTop: 24 }}>🛡 O próprio Windows pede permissão de administrador para essas ferramentas. O Raio-X continua rodando sem administrador.</p>
    </>
  );
}
