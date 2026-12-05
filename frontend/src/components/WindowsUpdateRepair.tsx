import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Button, Flex, Spin, Tag } from "antd";
import {
  CheckCircleFilled, ClockCircleOutlined, CloseCircleFilled, DeleteOutlined, DownOutlined, ExportOutlined, FolderOutlined, HistoryOutlined, LoadingOutlined,
  MedicineBoxOutlined, OrderedListOutlined, QuestionCircleOutlined, ReloadOutlined, SyncOutlined, UpOutlined, WarningFilled,
} from "@ant-design/icons";
import { api, type FailedUpdate, type WUOldCache, type WURepairStatus } from "../api";
import { errMsg, fmtBytes, fmtDate, nf } from "../lib/format";
import { LIMITS, wuError } from "../lib/checkup";
import { useUi } from "../lib/ui";

const DAY = 24 * 3600e3;
const CATALOG = "https://www.catalog.update.microsoft.com/Search.aspx?q=";

/** As etapas, para mostrar antes de rodar (os títulos são os mesmos do script). */
const STEPS: [string, string][] = [
  ["Parar os serviços do Windows Update", "Windows Update, BITS, Criptografia e Windows Installer."],
  ["Guardar o cache antigo do Windows Update", "As pastas SoftwareDistribution e catroot2 são renomeadas, não apagadas. O Windows cria pastas novas e baixa tudo de novo. Resolve downloads corrompidos, como o erro 0x80240034."],
  ["Ligar os serviços de novo", ""],
  ["Reparar a imagem do Windows (DISM)", "Conserta o repositório de componentes, de onde as atualizações tiram as peças. Resolve erros como o 0x800F081F. Precisa de internet; leva de 10 a 30 minutos."],
  ["Verificar os arquivos do sistema (SFC)", "Troca os arquivos do Windows corrompidos por cópias boas. Leva de 5 a 20 minutos."],
];

const STATE_ICON: Record<string, React.ReactNode> = {
  wait: <ClockCircleOutlined className="faint" />, run: <LoadingOutlined style={{ color: "#2a78d6" }} />,
  ok: <CheckCircleFilled className="ok-text" />, warn: <WarningFilled className="warn-text" />, fail: <CloseCircleFilled style={{ color: "#d33f3f" }} />,
};

type Panel = "steps" | "old" | "more" | null;

const kbOf = (title: string) => /KB\d{6,}/i.exec(title)?.[0].toUpperCase() || "";

/**
 * Reparo do Windows Update, com as atualizações que falharam, as etapas, o
 * andamento (lido do arquivo que a janela de administrador grava) e o que
 * fazer se ainda falhar.
 */
export function WindowsUpdateRepair({ active }: { active: boolean }) {
  const { confirm, toast, showError } = useUi();
  const [failed, setFailed] = useState<FailedUpdate[] | null>(null);
  const [failedErr, setFailedErr] = useState("");
  const [st, setSt] = useState<WURepairStatus | null>(null);
  const [starting, setStarting] = useState(false);
  const [old, setOld] = useState<WUOldCache[]>([]);
  const [deleting, setDeleting] = useState(false);
  const [lastUpdate, setLastUpdate] = useState(0);
  const loadedHealth = useRef(false);
  const [panel, setPanel] = useState<Panel>(null);

  const loadStatus = useCallback(async () => {
    try { setSt(await api.GetWindowsUpdateRepair()); } catch { /* sem pasta de dados: fica sem histórico */ }
    try { setOld((await api.ListWUOldCaches()) || []); } catch { /* sem permissão de leitura: não mostra */ }
  }, []);
  const loadHealth = useCallback(async () => {
    setFailed(null); setFailedErr("");
    try {
      const h = await api.GetWindowsHealth();
      setLastUpdate(h.lastUpdate || 0);
      if (h.updateNote) setFailedErr(h.updateNote);
      const now = Date.now();
      setFailed((h.failedUpdates || []).filter((x) => now - x.at <= LIMITS.failedUpdateDays * DAY));
    } catch (e) { setFailedErr(errMsg(e)); setFailed([]); }
  }, []);

  useEffect(() => {
    if (!active) return;
    loadStatus();
    if (!loadedHealth.current) { loadedHealth.current = true; loadHealth(); }
  }, [active, loadStatus, loadHealth]);

  // Enquanto o reparo roda, relê o andamento.
  const running = !!st && !st.done && !st.stale;
  // Com o reparo rodando ou interrompido, as etapas aparecem abertas.
  useEffect(() => { if (running || st?.stale) setPanel("steps"); }, [running, st?.stale]);
  useEffect(() => {
    if (!active || !running) return;
    const t = window.setInterval(loadStatus, 4000);
    return () => clearInterval(t);
  }, [active, running, loadStatus]);

  const start = async () => {
    const ok = await confirm({
      title: "Reparar o Windows Update", icon: <MedicineBoxOutlined />, okText: "Reparar (pede administrador)", width: 640,
      content: (
        <>
          <p>O Raio-X abre uma janela do PowerShell como administrador e faz, nesta ordem:</p>
          <ol style={{ paddingLeft: 20, margin: "0 0 10px" }}>{STEPS.map(([t]) => <li key={t}>{t}</li>)}</ol>
          <ul style={{ paddingLeft: 20, margin: 0 }}>
            <li>Seus arquivos pessoais e programas não são alterados. As pastas do cache são renomeadas, não apagadas.</li>
            <li>Leva de 20 a 60 minutos. Deixe a janela aberta até aparecer “Pronto”; o andamento também aparece aqui.</li>
            <li>No fim, reinicie o computador e clique em “Tentar novamente” no Windows Update.</li>
          </ul>
        </>
      ),
    });
    if (!ok) return;
    setStarting(true);
    try {
      setSt(await api.RepairWindowsUpdate());
      toast("Aprove o aviso do Windows: o reparo roda numa janela própria.", "ok");
    } catch (e) { showError("O reparo do Windows Update não começou", e); }
    setStarting(false);
  };

  const open = (page: string) => api.OpenWindowsUpdateSettings(page).catch((e) => toast(errMsg(e), "error"));

  // Pastas antigas do cache: só depois que a pasta nova existe; o ideal é
  // esperar uma atualização instalar depois do reparo.
  const oldTotal = old.reduce((s, c) => s + c.size, 0);
  const newestSaved = Math.max(0, ...old.map((c) => c.saved));
  const updatedSince = lastUpdate > 0 && lastUpdate > newestSaved;
  const deletable = old.filter((c) => c.live);
  const removeOld = async () => {
    const ok = await confirm({
      title: "Apagar as pastas antigas do cache", icon: <DeleteOutlined />, okText: "Apagar de vez (pede administrador)", danger: true,
      content: (
        <>
          <p>Estas pastas são o cache antigo do Windows Update que o reparo guardou. O Windows já criou pastas novas e não usa mais estas.</p>
          <ul style={{ paddingLeft: 20 }}>{deletable.map((c) => <li key={c.path}><span className="mono">{c.path}</span> · {fmtBytes(c.size)}</li>)}</ul>
          <p>Elas são <b>apagadas de vez, sem passar pela Lixeira</b>, e liberam {fmtBytes(deletable.reduce((s, c) => s + c.size, 0))}. Como ficam na pasta do Windows, o Windows pede permissão de administrador.</p>
          {!updatedSince && <p className="warn-text"><WarningFilled /> Nenhuma atualização instalou depois do reparo ainda. O recomendado é apagar só depois que o Windows Update funcionar.</p>}
        </>
      ),
    });
    if (!ok) return;
    setDeleting(true);
    try {
      const r = await api.DeleteWUOldCaches(deletable.map((c) => c.path));
      if (r.failed) showError(`${r.removed} de ${r.removed + r.failed} pastas apagadas`, (r.items || []).filter((x) => !x.ok).map((x) => `${x.path}: ${x.note}`).join("\n"));
      else toast(`Pastas antigas apagadas: ${fmtBytes(r.freed)} liberados.`, "ok");
    } catch (e) { showError("As pastas antigas não foram apagadas", e); }
    setDeleting(false);
    loadStatus();
  };
  /** Botão que abre um painel e fecha o que estiver aberto. */
  const toggle = (p: Exclude<Panel, null>, icon: React.ReactNode, label: string, dot = false) => (
    <Button size="small" icon={icon} type={panel === p ? "primary" : "default"} ghost={panel === p}
      onClick={() => setPanel(panel === p ? null : p)}>
      {label}{dot && <span className="wu-dot" title="Já dá para apagar" />} {panel === p ? <UpOutlined style={{ fontSize: 10 }} /> : <DownOutlined style={{ fontSize: 10 }} />}
    </Button>
  );
  const real = (failed || []).filter((x) => !x.preview);
  const kbs = [...new Set((failed || []).map((x) => kbOf(x.title)).filter(Boolean))];

  return (
    <section className="wu-repair" id="wu-repair">
      <Flex gap={14} align="flex-start" wrap>
        <span className="tools-restore-ico wu-ico"><SyncOutlined /></span>
        <div style={{ flex: "1 1 320px", minWidth: 0 }}>
          <b style={{ fontSize: 15 }}>Reparar o Windows Update</b>
          <div className="small muted" style={{ marginTop: 2 }}>
            Quando uma atualização falha (0x80240034, 0x800F081F e parecidos), estes passos resolvem a maioria dos casos. Rodam numa janela de administrador que você acompanha.
          </div>
        </div>
        <Flex gap={8} wrap>
          <Button icon={<ExportOutlined />} onClick={() => open("windowsupdate")}>Abrir o Windows Update</Button>
          <Button type="primary" icon={<MedicineBoxOutlined />} loading={starting} disabled={running} onClick={start}>
            {running ? "Reparo rodando…" : "Reparar o Windows Update 🛡"}
          </Button>
        </Flex>
      </Flex>

      <div className="wu-failed">
        {failed === null ? <span className="small muted"><Spin size="small" /> Consultando o histórico do Windows Update…</span>
          : failedErr && !failed.length ? <span className="small muted">Não foi possível ler o histórico do Windows Update: {failedErr}</span>
          : !failed.length ? <span className="small ok-text"><CheckCircleFilled /> Nenhuma atualização falhou nos últimos {LIMITS.failedUpdateDays} dias.</span>
          : (
            <>
              <div className="small" style={{ marginBottom: 4 }}>
                <b>{real.length ? <span className="warn-text"><WarningFilled /> </span> : null}Atualizações que falharam nos últimos {LIMITS.failedUpdateDays} dias</b>
                <Button size="small" type="link" icon={<ReloadOutlined />} onClick={loadHealth}>Consultar de novo</Button>
              </div>
              {failed.map((x) => (
                <div key={x.title + x.at} className="small wu-failed-item">
                  <span>{x.title}</span>
                  {x.preview && <Tag style={{ marginLeft: 6 }}>prévia · opcional</Tag>}
                  <span className="muted"> · {fmtDate(x.at)}{x.code ? <> · <span className="mono">{x.code}</span>: {wuError(x.code)}</> : null}</span>
                </div>
              ))}
            </>
          )}
      </div>

      {st?.done && (
        <div className="small ok-text wu-line">
          <CheckCircleFilled /> Reparo concluído em {fmtDate(st.finished || st.started, true)}. Se ainda não reiniciou, <b>reinicie o computador</b> e clique em “Tentar novamente” no Windows Update.
        </div>
      )}

      <Flex gap={8} wrap className="wu-toggles">
        {toggle("steps", <OrderedListOutlined />, "Etapas do reparo")}
        {old.length > 0 && toggle("old", <FolderOutlined />, `Pastas antigas do cache · ${fmtBytes(oldTotal)}`, updatedSince && deletable.length > 0)}
        {toggle("more", <QuestionCircleOutlined />, "Se ainda falhar")}
      </Flex>

      {panel === "steps" && (
        <ol className="wu-steps">
          {STEPS.map(([title, sub], i) => {
            const s = st?.steps?.[i];
            return (
              <li key={title} className={s ? "wu-step " + s.state : "wu-step"}>
                <span className="wu-step-ico">{s ? STATE_ICON[s.state] || STATE_ICON.wait : <span className="wu-step-n">{i + 1}</span>}</span>
                <div style={{ minWidth: 0 }}>
                  <div>{title}</div>
                  {(s?.note || sub) && <div className="small muted">{s?.note || sub}</div>}
                </div>
              </li>
            );
          })}
        </ol>
      )}

      {st && !st.done && (st.stale ? (
        <Alert type="warning" showIcon style={{ marginTop: 12 }}
          title={`O reparo começado em ${fmtDate(st.started, true)} não chegou ao fim`}
          description="A janela foi fechada no meio ou o computador foi desligado. Pode rodar de novo: as etapas que já deram certo não atrapalham." />
      ) : (
        <Alert type="info" showIcon icon={<LoadingOutlined />} style={{ marginTop: 12 }}
          title="Reparo rodando na janela de administrador"
          description="Acompanhe por lá ou aqui. Não feche a janela até aparecer “Pronto”. Se o aviso do Windows foi recusado, nada foi alterado." />
      ))}

      {panel === "old" && old.length > 0 && (
        <div className="wu-old">
          <Flex gap={12} align="flex-start" wrap>
            <div style={{ flex: "1 1 320px", minWidth: 0 }}>
              <b className="small">Pastas antigas do cache · {fmtBytes(oldTotal)}</b>
              <div className="small" style={{ marginTop: 2 }}>
                {updatedSince
                  ? <span className="ok-text"><CheckCircleFilled /> Uma atualização já instalou depois do reparo: estas pastas não fazem mais falta.</span>
                  : <span className="warn-text"><WarningFilled /> Nenhuma atualização instalou depois do reparo ainda. Apague depois que o Windows Update funcionar.</span>}
              </div>
              {old.map((c) => (
                <div key={c.path} className="small wu-failed-item">
                  <FolderOutlined className="muted" /> <span className="mono">{c.path}</span>
                  <span className="muted"> · {fmtBytes(c.size)} em {nf.format(c.files)} {c.files === 1 ? "arquivo" : "arquivos"}{c.saved ? ` · guardada em ${fmtDate(c.saved, true)}` : ""}</span>
                  {!c.live && <Tag color="warning" style={{ marginLeft: 6 }}>a pasta nova ainda não existe</Tag>}
                </div>
              ))}
            </div>
            <Button danger icon={<DeleteOutlined />} loading={deleting} disabled={!deletable.length || running} onClick={removeOld}>Apagar as pastas antigas 🛡</Button>
          </Flex>
        </div>
      )}

      {panel === "more" && (
      <div className="wu-more">
        <div className="small muted">Se o Windows Update ainda falhar depois do reparo e de reiniciar:</div>
        <div className="wu-more-grid">
          <div>
            <div className="small"><b>Reinstalar o Windows mantendo tudo.</b> Em Recuperação, “Corrigir problemas usando o Windows Update” baixa a versão atual e reinstala por cima, mantendo arquivos, programas e configurações. Leva cerca de uma hora e resolve quase sempre.</div>
            <Button size="small" style={{ marginTop: 6 }} icon={<ExportOutlined />} onClick={() => open("recovery")}>Abrir a Recuperação</Button>
          </div>
          <div>
            <div className="small"><b>Instalar a atualização à mão.</b> No Microsoft Update Catalog, procure o número KB, baixe o arquivo .msu da versão x64 e dê dois cliques nele.</div>
            <Flex gap={6} wrap style={{ marginTop: 6 }}>
              {(kbs.length ? kbs : [""]).map((kb) => (
                <Button key={kb || "catalogo"} size="small" icon={<ExportOutlined />} onClick={() => api.OpenURL(kb ? CATALOG + kb : "https://www.catalog.update.microsoft.com/").catch((e) => toast(errMsg(e), "error"))}>
                  {kb ? `Procurar ${kb}` : "Abrir o Catalog"}
                </Button>
              ))}
            </Flex>
          </div>
          <div>
            <div className="small"><b>Ver o histórico.</b> O Windows mostra cada tentativa com o código do erro, para comparar depois do reparo.</div>
            <Button size="small" style={{ marginTop: 6 }} icon={<HistoryOutlined />} onClick={() => open("history")}>Histórico de atualizações</Button>
          </div>
        </div>
      </div>
      )}
    </section>
  );
}
