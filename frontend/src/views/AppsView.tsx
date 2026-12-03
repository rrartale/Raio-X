import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Card, Checkbox, Dropdown, Flex, Input, Modal, Segmented, Select, Space, Tag, Tooltip, Typography } from "antd";
import {
  AppstoreOutlined, BarChartOutlined, ClearOutlined, CheckCircleOutlined, CloseOutlined, FileOutlined, FolderOpenOutlined, FolderOutlined,
  InfoCircleOutlined, KeyOutlined, ReloadOutlined, SearchOutlined, SettingOutlined, DeleteOutlined, WarningOutlined,
  DatabaseOutlined, DownloadOutlined, ShopOutlined, SyncOutlined, DownOutlined, ExportOutlined, FileExcelOutlined, GlobalOutlined, Html5Outlined, LinkOutlined, MoreOutlined, ToolOutlined, PoweroffOutlined, SafetyOutlined, UndoOutlined,
} from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, onEvent, type InstalledApp, type Leftover, type LeftoverView, type OrphanPlan, type RestoreStatus } from "../api";
import { appsToCSV, appsToHTML } from "../lib/exportApps";
import { appsIntent } from "../lib/navShared";
import { PageHeader } from "../Shell";
import { EmptyState, Kpis, PathActions, Section } from "../components/common";
import { ColumnPicker, Grid } from "../components/Grid";
import { MonthList } from "../components/MonthList";
import { appsByMonth } from "../lib/months";
import { errMsg, fmtBytes, fmtDate, fmtDuration, nf, norm, plural, relDays } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";

const DAY = 86400000;

/** Aviso do backend: desinstalação concluída, com a busca de sobras já feita. */
interface UninstalledEvent { id: string; name: string; recordId: string; view: LeftoverView | null; error: string }
const lastChange = (x: InstalledApp) => Math.max(x.installed || 0, x.updated || 0);

function DateCell({ ms, note, estimated, empty }: { ms: number; note?: string; estimated?: boolean; empty?: string }) {
  if (!ms) return <Tooltip title={empty || note || "Data não informada"}><span className="faint">—{empty && note ? <> <InfoCircleOutlined /></> : null}</span></Tooltip>;
  return (
    <Tooltip title={note || undefined}>
      <div className="cell-2">
        <b>{fmtDate(ms)}</b>{estimated && <Tag style={{ marginLeft: 6, marginInlineEnd: 0 }} variant="filled">estimada</Tag>}
        <div className="sub">{relDays(ms)}</div>
      </div>
    </Tooltip>
  );
}

const KIND_LABEL: Record<string, [string, React.ReactNode]> = { folder: ["Pasta", <FolderOutlined />], file: ["Atalho/arquivo", <FileOutlined />], regkey: ["Registro", <KeyOutlined />] };
const ORPHAN_KIND: Record<string, [string, React.ReactNode]> = {
  uninstall: ["Aplicativos", <AppstoreOutlined />], regkey: ["Registro", <KeyOutlined />], service: ["Serviço", <SettingOutlined />],
  shortcut: ["Atalho", <FileOutlined />], folder: ["Pasta vazia", <FolderOutlined />],
};

const RP_KEY = "raiox.restorePoint";

/** Opção "criar ponto de restauração antes", lembrada entre usos. */
function RestoreOption({ status, onChange }: { status: RestoreStatus; onChange: (v: boolean) => void }) {
  const [on, setOn] = useState(() => status.enabled && localStorage.getItem(RP_KEY) !== "0");
  useEffect(() => { onChange(on); }, [on, onChange]);
  if (!status.enabled) {
    return (
      <div className="rp-option off">
        <SafetyOutlined />
        <div>
          <b>Sem ponto de restauração</b>
          <div className="small muted">A Proteção do Sistema está desligada neste computador, então o Windows não guarda pontos de restauração. Ela pode ser ligada em <b>Ferramentas do Windows › Proteção do Sistema</b>.</div>
        </div>
      </div>
    );
  }
  return (
    <label className="rp-option">
      <Checkbox checked={on} onChange={(e) => { setOn(e.target.checked); localStorage.setItem(RP_KEY, e.target.checked ? "1" : "0"); }} />
      <div>
        <b>Criar um ponto de restauração antes</b> <Tag variant="filled" style={{ marginInlineEnd: 0 }}>🛡 pede administrador</Tag>
        <div className="small muted">Permite voltar o Windows (registro, drivers, arquivos do sistema) a como estava, se a desinstalação der problema. Seus documentos não são afetados. Se já houver um ponto recente, o Windows não cria outro.</div>
      </div>
    </label>
  );
}

export function AppsView({ active }: { active: boolean }) {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [list, setList] = useState<InstalledApp[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [storeError, setStoreError] = useState("");
  const [ms, setMs] = useState(0);
  const [left, setLeft] = useState<LeftoverView | null>(null);
  const [leftSel, setLeftSel] = useState<Leftover[]>([]);
  const [manual, setManual] = useState<{ name: string; folder: string } | null>(null);
  const leftApi = useRef<GridApi<Leftover> | null>(null);
  const [q, setQ] = useState("");
  const [kind, setKind] = useState<"all" | "win32" | "store">("all");
  const [period, setPeriod] = useState<string>("");
  const [showSystem, setShowSystem] = useState(false);
  const appsApi = useRef<GridApi<InstalledApp> | null>(null);
  const icons = useRef<Record<string, string>>({});
  const iconRun = useRef(0);

  // Ícones em lotes, depois da lista: a grade aparece na hora e os ícones vão chegando.
  const loadIcons = useCallback(async (apps: InstalledApp[]) => {
    const run = ++iconRun.current;
    const ids = apps.filter((x) => !x.system && !(x.id in icons.current)).map((x) => x.id);
    for (let i = 0; i < ids.length; i += 24) {
      const chunk = ids.slice(i, i + 24);
      try {
        const got = (await api.GetAppIcons(chunk)) || {};
        for (const id of chunk) icons.current[id] = got[id] || "";
      } catch { return; }
      if (run !== iconRun.current) return;
      appsApi.current?.refreshCells({ columns: ["name"], force: true });
    }
  }, []);

  const loadApps = useCallback(async (notify = false) => {
    setLoading(true);
    try {
      const r = await api.ListInstalledApps();
      setList(r.apps || []);
      setStoreError(r.storeError || "");
      setMs(r.durationMs);
      if (notify) toast("Lista de programas atualizada.", "ok");
    } catch (e) { toast(errMsg(e), "error"); setList((l) => l || []); }
    setLoading(false);
  }, [toast]);
  useEffect(() => { if (list?.length) loadIcons(list); }, [list, loadIcons]);

  // A desinstalação terminou: o backend já procurou as sobras. Mostra na hora
  // o que ficou para trás (nada vem marcado para remover).
  useEffect(() => onEvent<UninstalledEvent>("apps:uninstalled", (e) => {
    loadApps();
    if (e.error || !e.view) {
      showError(`“${e.name}” foi desinstalado, mas as sobras não puderam ser procuradas`, (e.error || "Erro desconhecido.") + " Você pode tentar de novo em “Procurar sobras de outro programa”, com o nome dele.");
      return;
    }
    setLeft(e.view); setLeftSel([]);
  }), [loadApps, showError]);

  const started = useRef(false);
  useEffect(() => { if (active && !started.current) { started.current = true; loadApps(); } }, [active, loadApps]);

  const visible = useMemo(() => (list || []).filter((x) => showSystem || !x.system), [list, showSystem]);
  const rows = useMemo(() => {
    const nq = norm(q);
    const since = period ? Date.now() - Number(period) * DAY : 0;
    return visible.filter((x) => (kind === "all" || x.kind === kind) && (!nq || norm(x.name + " " + x.publisher + " " + x.version).includes(nq)) && (!since || lastChange(x) >= since));
  }, [visible, q, kind, period]);

  const months = useMemo(() => appsByMonth(visible), [visible]);
  // clicar num nome da lista por mês acha o programa na tabela
  const listTop = useRef<HTMLDivElement>(null);
  const findApp = useCallback((name: string) => {
    setQ(name); setKind("all"); setPeriod("");
    listTop.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }, []);

  // Pedido do Check-up: achar um programa na lista ou abrir as sobras de uma desinstalação.
  useEffect(() => {
    if (!active) return;
    const { findName, leftoverRecord } = appsIntent;
    delete appsIntent.findName; delete appsIntent.leftoverRecord;
    if (findName) findApp(findName);
    if (leftoverRecord) {
      busy.open("Procurando sobras", "Procurando pastas, atalhos e chaves do registro (somente leitura)…");
      api.ScanLeftovers(leftoverRecord)
        .then((v) => { busy.close(); setLeft(v); setLeftSel([]); })
        .catch((e) => { busy.close(); showError("Não foi possível procurar as sobras", e); });
    }
  }, [active, findApp, busy, showError]);

  // Ponto de restauração antes de desinstalar. Devolve false se o usuário preferir parar.
  const restorePoint = useCallback(async (name: string) => {
    busy.open("Criando ponto de restauração", "Aprove o aviso de administrador do Windows. Pode levar alguns minutos…");
    let msg = "";
    try {
      const r = await api.CreateRestorePoint("Raio-X: antes de desinstalar " + name);
      busy.close();
      if (r.status === "created") { toast(r.message, "ok"); return true; }
      if (r.status === "recent") {
        toast(r.message + (r.when ? " Ponto mais recente: " + fmtDate(r.when, true) + "." : ""), "info");
        return true;
      }
      msg = r.message;
    } catch (e) { busy.close(); msg = errMsg(e); }
    return confirm({
      title: "O ponto de restauração não foi criado", okText: "Desinstalar mesmo assim", icon: <SafetyOutlined />,
      content: <><p>{msg}</p><p className="muted">Você pode continuar sem ele ou cancelar e tentar depois.</p></>,
    });
  }, [busy, toast, confirm]);

  const uninstallApp = useCallback(async (x: InstalledApp) => {
    const store = x.kind === "store";
    let rs: RestoreStatus = { enabled: false, frequencyMin: 1440 };
    if (!store) { try { rs = await api.GetRestoreStatus(); } catch { /* segue sem a opção */ } }
    let wantRP = false;
    const onRP = (v: boolean) => { wantRP = v; };
    const ok = await confirm({
      title: "Desinstalar " + x.name,
      okText: store ? "Desinstalar" : "Abrir desinstalador",
      danger: true,
      content: store ? (
        <>
          <p>O Windows vai remover <b>{x.name}</b>{x.version ? ` (versão ${x.version})` : ""} da sua conta, com o mesmo comando usado por Configurações › Aplicativos. Não precisa de administrador.</p>
          <Alert type="warning" showIcon title={<>Os dados do app na sua conta (configurações, login, cache) também são apagados e <b>não vão para a Lixeira</b>. Para voltar a usá-lo, reinstale pela Microsoft Store.</>} />
        </>
      ) : (
        <>
          <p>O Raio-X vai abrir o <b>desinstalador oficial</b> de <b>{x.name}</b>{x.version ? ` (versão ${x.version})` : ""}, o mesmo que o Windows usa em Configurações › Aplicativos.</p>
          <Alert type="warning" showIcon title={<>A desinstalação é feita pelo próprio programa, que pode pedir permissão de administrador. <b>Ela não pode ser desfeita pelo Raio-X</b>, e os arquivos removidos não vão para a Lixeira.</>} />
          <RestoreOption status={rs} onChange={onRP} />
          <p className="muted" style={{ marginTop: 12 }}>Assim que o desinstalador terminar, o Raio-X procura na hora as pastas, atalhos e chaves do registro que ficaram para trás e mostra o que achou, para você escolher o que remover.</p>
        </>
      ),
    });
    if (!ok) return;
    if (store) {
      busy.open("Desinstalando " + x.name, "O Windows está removendo o app…");
      try {
        const r = await api.StoreAppAction(x.id, "uninstall");
        busy.close();
        if (r.ok) toast(`“${x.name}” foi desinstalado. Procurando as sobras…`, "ok");
        else showError("O Windows não desinstalou " + x.name, r.message);
      } catch (e) { busy.close(); showError("Não foi possível desinstalar", e); }
      await loadApps();
      return;
    }
    if (wantRP && !(await restorePoint(x.name))) return;
    try {
      if ((await api.UninstallApp(x.id)) === "gone") {
        toast(`“${x.name}” já não está instalado (foi removido antes ou por fora do Raio-X). Procurando as sobras…`, "info");
        await loadApps();
        return;
      }
      toast(`Desinstalador de “${x.name}” aberto. Quando ele terminar, o Raio-X procura as sobras na hora.`, "ok");
    } catch (e) { showError("Não foi possível abrir o desinstalador", e); }
  }, [confirm, toast, showError, loadApps, busy, restorePoint]);

  // Redefinir ou encerrar um app da Store.
  const storeAction = useCallback(async (x: InstalledApp, action: "reset" | "terminate") => {
    const reset = action === "reset";
    const ok = await confirm({
      title: (reset ? "Redefinir " : "Encerrar ") + x.name, danger: reset, okText: reset ? "Redefinir" : "Encerrar",
      icon: reset ? <UndoOutlined /> : <PoweroffOutlined />,
      content: reset ? (
        <>
          <p>Redefinir faz <b>{x.name}</b> voltar ao estado de recém-instalado: é o que resolve a maioria dos apps da Store que não abrem ou travam.</p>
          <Alert type="warning" showIcon title={<>Os dados do app na sua conta (configurações, login, cache, arquivos guardados por ele) são apagados e <b>não podem ser recuperados</b>. O app continua instalado.</>} />
        </>
      ) : (
        <p>Fecha imediatamente todas as janelas e processos de <b>{x.name}</b>, como em Configurações › Aplicativos › Opções avançadas › Encerrar. O que não estiver salvo no app será perdido.</p>
      ),
    });
    if (!ok) return;
    busy.open(reset ? "Redefinindo " + x.name : "Encerrando " + x.name, "Aguardando o Windows…");
    try {
      const r = await api.StoreAppAction(x.id, action);
      busy.close();
      if (r.ok) toast(r.message, "ok");
      else showError(reset ? "O Windows não redefiniu " + x.name : "O Windows não encerrou " + x.name, r.message);
    } catch (e) { busy.close(); showError("A ação não foi feita", e); }
  }, [confirm, busy, toast, showError]);

  const cleanOrphan = useCallback(async (x: InstalledApp) => {
    let plan: OrphanPlan | null;
    busy.open("Preparando a limpeza", "Conferindo o registro, os serviços e os atalhos de " + x.name + "…");
    try { plan = await api.PlanOrphanCleanup(x.id); } catch (e) { busy.close(); showError("Não foi possível preparar a limpeza", e); return; }
    busy.close();
    if (!plan) return;
    const items = plan.items || [];
    const ok = await confirm({
      title: "Limpar o registro de " + x.name, width: 780, danger: true, icon: <ClearOutlined />,
      okText: plan.needsAdmin ? "Limpar (pede administrador)" : "Limpar",
      content: (
        <>
          <p>A pasta {(plan.dirs || []).map((d, i) => <span key={i} className="mono">{i ? ", " : ""}{d}</span>)} não existe mais. O Raio-X vai remover só o que aponta para ela:</p>
          <div className="result-list">
            {items.map((it) => {
              const [label, icon] = ORPHAN_KIND[it.kind] || [it.kind, null];
              return <div key={it.id}><Tag icon={icon}>{label}</Tag><span className="mono">{it.path}</span><div className="small muted">{it.detail}</div></div>;
            })}
          </div>
          <ul style={{ marginTop: 12 }}>
            <li>Antes de apagar, cada chave e serviço é salvo em uma cópia <b>.reg</b>; o <b>Histórico</b> permite restaurar.</li>
            <li>Atalhos vão para a <b>Lixeira</b>.</li>
            {plan.needsAdmin && <li>Alguns itens são do sistema: o Windows vai pedir <b>permissão de administrador</b> só para esta limpeza. O Raio-X continua sem administrador.</li>}
          </ul>
          {(plan.kept || []).length > 0 && <Alert type="info" showIcon title={<>Não são tocados (dados e configurações do programa): {(plan.kept || []).map((k, i) => <span key={i} className="mono">{i ? "; " : ""}{k}</span>)}</>} />}
        </>
      ),
    });
    if (!ok) return;
    busy.open("Limpando o registro", plan.needsAdmin ? "Aprove o aviso de administrador do Windows para continuar…" : "Removendo os itens…");
    let r;
    try { r = await api.CleanOrphan(x.id, items.map((i) => i.id)); } catch (e) { busy.close(); showError("A limpeza não foi feita", e); await loadApps(); return; }
    busy.close();
    const problems = (r.items || []).filter((i) => i.status === "failed" || (i.status !== "removed" && i.note));
    await info({
      title: r.failed ? "Limpeza concluída com pendências" : "Registro limpo", width: 720,
      extra: r.backupDir ? <Button icon={<FolderOpenOutlined />} onClick={() => api.OpenFolder(r.backupDir).catch((e) => toast(errMsg(e), "error"))}>Abrir cópias de segurança</Button> : undefined,
      content: (
        <>
          <Kpis card={false} items={[{ label: "Itens removidos", value: nf.format(r.removed) }, { label: "Com problema", value: nf.format(r.failed) }]} />
          {problems.length > 0 && <div className="result-list">{problems.map((p) => <div key={p.id}><span className="mono">{p.path}</span><div className={"small " + (p.status === "failed" ? "warn-text" : "muted")}>{p.note}</div></div>)}</div>}
          <p className="muted" style={{ marginTop: 12 }}>Cópias .reg em <span className="mono">{r.backupDir}</span>. Para desfazer, use <b>Histórico e desfazer</b>.</p>
        </>
      ),
    });
    await loadApps();
  }, [busy, confirm, info, showError, toast, loadApps]);

  const measure = useCallback(async () => {
    const ids = (list || []).filter((x) => !x.size && x.location && !x.locationMissing && (showSystem || !x.system)).map((x) => x.id);
    if (!ids.length) return;
    busy.open("Medindo pastas de instalação", "Somando os arquivos de " + plural(ids.length, "pasta", "pastas") + " (somente leitura)…", () => api.CancelAppSizes());
    try {
      const res = (await api.MeasureAppSizes(ids)) || [];
      const by = new Map(res.map((r) => [r.id, r]));
      let n = 0;
      setList((l) => (l || []).map((x) => {
        const r = by.get(x.id);
        if (!r) return x;
        if (r.size > 0) { n++; return { ...x, size: r.size, sizeSource: r.note + " (" + plural(r.files, "arquivo", "arquivos") + ")" }; }
        return { ...x, sizeSource: r.note };
      }));
      setTimeout(() => toast(plural(n, "tamanho medido", "tamanhos medidos") + ". Pastas genéricas (como Arquivos de Programas inteira) não são medidas.", "ok"));
    } catch (e) { toast(errMsg(e), "error"); }
    busy.close();
  }, [list, showSystem, busy, toast]);

  const moreAction = useCallback((x: InstalledApp, key: string) => {
    const fail = (e: unknown) => toast(errMsg(e), "error");
    switch (key) {
      case "reset": case "terminate": storeAction(x, key); break;
      case "modify":
        api.ModifyApp(x.id).then(() => toast("Instalador de " + x.name + " aberto. Siga as opções dele para modificar ou reparar.", "ok")).catch(fail); break;
      case "regedit":
        api.OpenAppRegistryKey(x.id).then(() => toast("O Editor do Registro abre na chave de " + x.name + ". Ele pede administrador; só olhe, a menos que saiba o que está fazendo.", "ok")).catch(fail); break;
      case "web":
        api.OpenURL("https://www.google.com/search?q=" + encodeURIComponent([x.name, x.publisher].filter(Boolean).join(" "))).catch(fail); break;
      case "site":
        api.OpenURL(x.helpLink).catch(fail); break;
    }
  }, [toast, storeAction]);

  const searchManual = useCallback(async () => {
    if (!manual) return;
    busy.open("Procurando sobras", "Relendo a lista de programas e procurando pastas, atalhos e chaves do registro (somente leitura)…");
    try {
      const v = await api.SearchLeftoversFor(manual.name, manual.folder);
      setManual(null); setLeft(v); setLeftSel([]);
    } catch (e) { busy.close(); showError("Não foi possível procurar as sobras", e); return; }
    busy.close();
  }, [manual, busy, showError]);

  const pickManualFolder = async () => {
    try {
      const p = await api.PickFolder("Pasta do programa");
      if (p) setManual((m) => ({ name: m?.name || "", folder: p }));
    } catch (e) { toast(errMsg(e), "error"); }
  };

  const removeLeftovers = useCallback(async () => {
    if (!left) return;
    const sel = leftSel.filter((i) => i.removable && !i.sent);
    if (!sel.length) return;
    const files = sel.filter((i) => i.kind !== "regkey");
    const keys = sel.filter((i) => i.kind === "regkey");
    const ok = await confirm({
      title: "Remover sobras de " + left.record.name, okText: "Remover " + plural(sel.length, "sobra", "sobras"), danger: true, width: 760,
      content: (
        <>
          <div className="result-list">{sel.map((i) => <div key={i.id}>{KIND_LABEL[i.kind]?.[1]} <span className="mono">{i.path}</span>{i.size ? <> · <b>{fmtBytes(i.size)}</b></> : null}</div>)}</div>
          {files.length > 0 && <Alert type="info" showIcon style={{ marginBottom: 8 }} title={<>{plural(files.length, "pasta ou atalho vai", "pastas ou atalhos vão")} para a <b>Lixeira</b> (dá para restaurar por ela).</>} />}
          {keys.length > 0 && <Alert type="info" showIcon icon={<KeyOutlined />} style={{ marginBottom: 8 }} title={<>{plural(keys.length, "chave do registro será copiada", "chaves do registro serão copiadas")} para um arquivo .reg e depois apagada(s). Para voltar atrás, use <b>Histórico e desfazer › Restaurar chaves</b>.</>} />}
          <p className="muted small">Cada item é conferido de novo antes da remoção: se o programa tiver sido reinstalado ou se algo mudou desde a busca, o item é preservado.</p>
        </>
      ),
    });
    if (!ok) return;
    busy.open("Removendo sobras", "Conferindo e removendo " + plural(sel.length, "item", "itens") + "…");
    let r;
    try { r = await api.RemoveLeftovers(left.id, sel.map((i) => i.id)); } catch (e) { busy.close(); showError("As sobras não foram removidas", e); return; }
    busy.close();
    const done = new Set((r.removed || []).map((x) => x.kind + "|" + x.path.toLowerCase()));
    const items = (left.items || []).map((i) => (done.has(i.kind + "|" + i.path.toLowerCase()) ? { ...i, sent: true } : i));
    // Sem nada para conferir, a janela de sobras fecha: o resumo abaixo já diz o que foi feito.
    setLeft(items.some((i) => !i.sent) ? { ...left, items } : null);
    setLeftSel([]);
    await info({
      title: "Sobras removidas",
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Removidas", value: nf.format((r.removed || []).length), sub: fmtBytes(r.sentBytes) + " na Lixeira" },
            { label: "Preservadas", value: nf.format((r.preserved || []).length) },
          ]} />
          {(r.preserved || []).length > 0 && <div className="result-list">{r.preserved!.map((p) => <div key={p.path}><span className="mono">{p.path}</span><div className="small warn-text">{p.reason}</div></div>)}</div>}
          <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>Para desfazer: pastas e atalhos voltam pela Lixeira (botão direito › Restaurar); chaves do registro voltam em <b>Histórico e desfazer</b>.</>} />
        </>
      ),
    });
  }, [left, leftSel, confirm, busy, showError, info]);

  const appCols = useMemo<ColDef<InstalledApp>[]>(() => [
    {
      headerName: "Programa", field: "name", flex: 2.2, minWidth: 200, comparator: (a: string, b: string) => norm(a).localeCompare(norm(b), "pt-BR"),
      cellRenderer: (p: { data: InstalledApp }) => {
        const ic = icons.current[p.data.id];
        return (
          <div className="app-cell" title={p.data.source}>
            <span className="app-icon">{ic ? <img src={ic} alt="" draggable={false} /> : <AppstoreOutlined />}</span>
            <div className="cell-2">
              <span className="cell-name">{p.data.name}</span>{p.data.system && <Tag style={{ marginLeft: 6 }}>Windows</Tag>}
              {p.data.orphan && (
                <Tooltip title="A pasta e o desinstalador deste programa não existem mais: ele foi apagado sem passar pelo desinstalador e só sobrou o registro no Windows (que continua aparecendo em Configurações › Aplicativos).">
                  <Tag color="warning" icon={<WarningOutlined />} style={{ marginLeft: 6 }}>Só o registro</Tag>
                </Tooltip>
              )}
              <div className="sub">{p.data.publisher || "Editor não informado"}</div>
            </div>
          </div>
        );
      },
    },
    { headerName: "Versão", field: "version", width: 120, cellClass: "mono", tooltip: (p) => p.data?.version, valueFormatter: (p) => p.value || "—" },
    {
      headerName: "Tipo", field: "kind", width: 120,
      cellRenderer: (p: { data: InstalledApp }) => (
        <Tooltip title={p.data.scope || undefined}><div className="cell-2">{p.data.kind === "store" ? <Tag color="blue">Store</Tag> : <Tag>Programa</Tag>}<div className="sub">{p.data.arch}</div></div></Tooltip>
      ),
    },
    {
      headerName: "Instalado em", field: "installed", width: 130, sort: "desc", sortingOrder: ["desc", "asc"],
      cellRenderer: (p: { data: InstalledApp }) => <DateCell ms={p.data.installed} note={p.data.installedNote} estimated={!!p.data.installedNote?.startsWith("Estimada")} />,
    },
    {
      headerName: "Atualizado em", colId: "updated", valueGetter: (p) => (p.data ? p.data.updated || 0 : 0), width: 130, sortingOrder: ["desc", "asc"],
      cellRenderer: (p: { data: InstalledApp }) => <DateCell ms={p.data.updated} note={p.data.updatedNote}
        empty={p.data.updatedNote || (p.data.kind === "store" ? "Nos apps da Store, a data de instalação já é a da versão atual." : "Sem atualização registrada depois da instalação.")} />,
    },
    {
      headerName: "Tamanho", field: "size", width: 110, type: "rightAligned", sortingOrder: ["desc", "asc"],
      cellRenderer: (p: { data: InstalledApp }) => (p.data.size ? <Tooltip title={p.data.sizeSource}><b>{fmtBytes(p.data.size)}</b></Tooltip> : <Tooltip title="O instalador não informou o tamanho"><span className="faint">—</span></Tooltip>),
    },
    {
      headerName: "", colId: "act", width: 180, sortable: false, resizable: false,
      cellRenderer: (p: { data: InstalledApp }) => (
        <Space size={4}>
          {p.data.location && (
            <Tooltip title={p.data.locationMissing ? `A pasta de instalação não existe mais: ${p.data.location}` : "Abrir a pasta de instalação"}>
              <Button type="text" size="small" aria-label="Abrir a pasta de instalação" icon={<FolderOpenOutlined />} disabled={p.data.locationMissing} onClick={() => api.OpenFolder(p.data.location).catch((e) => toast(errMsg(e), "error"))} />
            </Tooltip>
          )}
          {p.data.orphan ? (
            <Tooltip title="Limpar registro: remove a entrada de Aplicativos e o que ainda aponta para a pasta apagada, com cópia de segurança">
              <Button size="small" icon={<ClearOutlined />} onClick={() => cleanOrphan(p.data)}>Limpar</Button>
            </Tooltip>
          ) : (
            <Tooltip title={p.data.canUninstall ? undefined : p.data.uninstallNote}>
              <Button size="small" icon={<DeleteOutlined />} disabled={!p.data.canUninstall} onClick={() => uninstallApp(p.data)}>Desinstalar</Button>
            </Tooltip>
          )}
          <Dropdown trigger={["click"]} menu={{
            items: p.data.kind === "store" ? [
              { key: "reset", icon: <UndoOutlined />, label: "Redefinir (apaga os dados do app)", disabled: p.data.system },
              { key: "terminate", icon: <PoweroffOutlined />, label: "Encerrar o app" },
              { type: "divider" },
              { key: "web", icon: <GlobalOutlined />, label: "Pesquisar na web" },
            ] : [
              { key: "modify", icon: <ToolOutlined />, label: p.data.canModify ? "Modificar ou reparar…" : "Modificar ou reparar (o instalador não oferece)", disabled: !p.data.canModify || p.data.orphan },
              { key: "regedit", icon: <KeyOutlined />, label: "Abrir no Editor do Registro" },
              { type: "divider" },
              { key: "web", icon: <GlobalOutlined />, label: "Pesquisar na web" },
              ...(p.data.helpLink?.startsWith("https://") ? [{ key: "site", icon: <LinkOutlined />, label: "Site do programa" }] : []),
            ],
            onClick: ({ key }) => moreAction(p.data, key),
          }}>
            <Button type="text" size="small" icon={<MoreOutlined />} aria-label="Mais ações" />
          </Dropdown>
        </Space>
      ),
    },
  ], [toast, uninstallApp, cleanOrphan, moreAction]);

  const leftCols = useMemo<ColDef<Leftover>[]>(() => [
    { headerName: "Tipo", field: "kind", width: 125, cellRenderer: (p: { data: Leftover }) => <span>{KIND_LABEL[p.data.kind]?.[1]} {KIND_LABEL[p.data.kind]?.[0]}</span> },
    { headerName: "Local", field: "path", flex: 3, minWidth: 280, wrapText: true, autoHeight: true, tooltip: (p) => p.data?.path,
      cellRenderer: (p: { data: Leftover }) => <div className="cell-2 mono dest-rel">{p.data.path}</div> },
    {
      headerName: "Tamanho", field: "size", width: 115, type: "rightAligned",
      cellRenderer: (p: { data: Leftover }) => (p.data.kind === "regkey" ? <span>{plural(p.data.files, "item", "itens")}</span> : <div className="cell-2">{fmtBytes(p.data.size)}<div className="sub">{plural(p.data.files, "arquivo", "arquivos")}</div></div>),
    },
    { headerName: "Confiança", field: "confidence", width: 110, cellRenderer: (p: { data: Leftover }) => (p.data.confidence === "alta" ? <Tag color="success" icon={<CheckCircleOutlined />}>alta</Tag> : <Tag color="warning" icon={<WarningOutlined />}>média</Tag>) },
    {
      headerName: "Por que", field: "reason", flex: 2, minWidth: 220, wrapText: true, autoHeight: true, sortable: false,
      cellRenderer: (p: { data: Leftover }) => <div className="cell-2">{p.data.reason}{p.data.note && <div className="small warn-text">{p.data.note}</div>}</div>,
    },
    { headerName: "", colId: "act", width: 80, sortable: false, cellRenderer: (p: { data: Leftover }) => <PathActions path={p.data.path} kind={p.data.kind === "regkey" ? "reg" : p.data.kind === "file" ? "file" : "dir"} /> },
  ], []);

  const exportList = async (fmt: "csv" | "html") => {
    const d = new Date();
    const stamp = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    const filter = [kind === "win32" ? "só programas" : kind === "store" ? "só apps da Store" : "", period ? `instalados ou atualizados nos últimos ${period} dias` : "", q ? `busca “${q}”` : "", showSystem ? "com componentes do Windows" : ""].filter(Boolean).join(" · ");
    try {
      const path = await api.SaveTextFile("Exportar a lista de programas", `programas-${stamp}.${fmt}`, fmt === "csv" ? appsToCSV(rows) : appsToHTML(rows, filter));
      if (!path) return;
      toast(plural(rows.length, "item exportado", "itens exportados") + " para " + path, "ok");
      api.RevealInExplorer(path).catch(() => {});
    } catch (e) { showError("Não foi possível exportar", e); }
  };

  const header = (
    <PageHeader view="apps" actions={<>
      <Dropdown trigger={["click"]} disabled={!rows.length} menu={{
        items: [
          { key: "csv", icon: <FileExcelOutlined />, label: "Planilha (CSV, abre no Excel)" },
          { key: "html", icon: <Html5Outlined />, label: "Página HTML (para ler ou imprimir)" },
        ],
        onClick: ({ key }) => exportList(key as "csv" | "html"),
      }}>
        <Button icon={<ExportOutlined />}>Exportar <DownOutlined /></Button>
      </Dropdown>
      <Tooltip title="Para um programa removido antes do Raio-X ou que sumiu da lista: procura pastas, atalhos e chaves com o nome dele">
        <Button icon={<SearchOutlined />} onClick={() => setManual({ name: "", folder: "" })}>Procurar sobras de outro programa…</Button>
      </Tooltip>
      <Button icon={<SettingOutlined />} onClick={() => api.OpenAppsSettings().catch((e) => toast(errMsg(e), "error"))}>Abrir Configurações do Windows</Button>
      <Button data-hotkey="refresh" icon={<ReloadOutlined />} loading={loading} onClick={() => loadApps(true)}>Atualizar lista</Button>
    </>} />
  );

  if (!list) return <>{header}<Card loading style={{ minHeight: 200 }}><EmptyState text="Lendo os programas registrados no Windows e os apps da Microsoft Store…" /></Card></>;

  const d30 = Date.now() - 30 * DAY;
  const win = visible.filter((x) => x.kind === "win32").length;
  const store = visible.length - win;
  const inst30 = visible.filter((x) => x.kind !== "store" && x.installed >= d30).length;
  const store30 = visible.filter((x) => x.kind === "store" && x.installed >= d30).length;
  const upd30 = visible.filter((x) => x.kind !== "store" && x.updated >= d30).length;
  const sizeKnown = visible.reduce((s, x) => s + (x.size || 0), 0);
  const missing = visible.filter((x) => !x.size && x.location && !x.locationMissing).length;
  const leftItems = (left?.items || []).filter((i) => !i.sent);
  const leftRemoved = (left?.items || []).length - leftItems.length;
  const selBytes = leftSel.reduce((s, i) => s + (i.size || 0), 0);

  const leftPanel = left ? (
    <div id="left-panel">
      <Flex justify="space-between" align="flex-start" gap={12} style={{ marginBottom: 12 }}>
        <div>
          <Typography.Title level={5} style={{ margin: 0 }}>Sobras de {left.record.name}</Typography.Title>
          <Typography.Text type="secondary" style={{ fontSize: 13 }}>
            {plural(leftItems.length, "item encontrado", "itens encontrados")} em {fmtDuration(left.durationMs)}
            {leftRemoved > 0 && <> · {plural(leftRemoved, "removido", "removidos")}</>}
            {left.keys && left.keys.length > 0 && <> · nomes procurados: <span className="mono">{left.keys.join(", ")}</span></>}
          </Typography.Text>
        </div>
      </Flex>
      {left.stillInstalled && <Alert type="warning" showIcon style={{ marginBottom: 12 }} title="O programa ainda está instalado" description="Os itens abaixo são só informativos. Termine a desinstalação (ou rode-a de novo) e refaça a busca para poder remover as sobras." />}
      {!leftItems.length ? <EmptyState text={leftRemoved > 0 ? "Todas as sobras encontradas foram removidas."
        : left.record.kind === "manual" ? "Nenhuma sobra encontrada com esse nome" + (left.record.location ? " nem nessa pasta." : ".")
        : "Nenhuma sobra encontrada. O desinstalador limpou tudo o que o Raio-X sabe procurar."} /> : (
        <>
          <Flex gap={8} wrap align="center" style={{ marginBottom: 10 }}>
            <Button size="small" icon={<CheckCircleOutlined />} disabled={!leftItems.some((i) => i.removable && i.confidence === "alta")}
              onClick={() => leftApi.current?.forEachNode((n) => { if (n.data?.removable && n.data.confidence === "alta") n.setSelected(true); })}>Marcar as de confiança alta</Button>
            <Button size="small" type="text" onClick={() => leftApi.current?.deselectAll()}>Limpar seleção</Button>
            <Typography.Text type="secondary" style={{ fontSize: 12, flex: 1, textAlign: "right" }}>Nada vem marcado. Confira cada item: pastas de dados podem guardar configurações ou arquivos seus.</Typography.Text>
          </Flex>
          <Grid<Leftover> rowData={leftItems} columnDefs={leftCols} getRowId={(p) => p.data.id} height={380} onApi={(a) => { leftApi.current = a; }}
            rowSelection={{ mode: "multiRow", checkboxes: true, headerCheckbox: true, isRowSelectable: (n) => !!n.data?.removable, hideDisabledCheckboxes: false }}
            getRowClass={(p) => (p.data?.removable ? undefined : "faint")}
            onSelectionChanged={(e) => setLeftSel(e.api.getSelectedRows())} />
          <Flex gap={16} align="center" style={{ marginTop: 12 }}>
            <Typography.Text type="secondary" style={{ fontSize: 12, flex: 1 }}>
              <InfoCircleOutlined /> Pastas e atalhos vão para a <b>Lixeira</b>. Chaves do registro são copiadas para um arquivo .reg antes de serem apagadas e podem ser restauradas em <b>Histórico e desfazer</b>. Itens do sistema (Arquivos de Programas, ProgramData, HKLM) exigem administrador e ficam só listados.
            </Typography.Text>
            <Button danger type="primary" icon={<DeleteOutlined />} disabled={!leftSel.length} onClick={removeLeftovers}>
              {leftSel.length ? "Remover " + plural(leftSel.length, "sobra", "sobras") + (selBytes ? " (" + fmtBytes(selBytes) + ")" : "") : "Selecione sobras para remover"}
            </Button>
          </Flex>
        </>
      )}
    </div>
  ) : null;

  return (
    <>
      {header}
      {storeError && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title={storeError + " Os programas tradicionais continuam listados."} />}
      <Kpis items={[
        { icon: <AppstoreOutlined />, label: "Programas", value: nf.format(win), sub: "instalados no Windows" },
        { icon: <ShopOutlined />, label: "Apps da Microsoft Store", value: nf.format(store), sub: showSystem ? "incluindo componentes do Windows" : "sem componentes do Windows" },
        { icon: <DownloadOutlined />, label: "Programas instalados em 30 dias", value: nf.format(inst30), sub: <a onClick={() => { setKind("win32"); setPeriod("30"); appsApi.current?.applyColumnState({ state: [{ colId: "installed", sort: "desc" }], defaultState: { sort: null } }); }}>ver quais</a> },
        { icon: <SyncOutlined />, label: "Programas atualizados em 30 dias", value: nf.format(upd30), sub: store30 ? `+ ${plural(store30, "app da Store instalado ou atualizado", "apps da Store instalados ou atualizados")}` : "pelo registro do Windows" },
        { icon: <DatabaseOutlined />, label: "Espaço conhecido", value: fmtBytes(sizeKnown), sub: missing ? plural(missing, "programa sem tamanho", "programas sem tamanho") : "todos com tamanho" },
      ]} />

      <Modal open={!!left} width={1100} footer={null} onCancel={() => { setLeft(null); setLeftSel([]); }} destroyOnHidden
        title={left?.record.kind === "manual"
          ? <>Sobras de outro programa <Typography.Text type="secondary" style={{ fontSize: 13, fontWeight: 400 }}>· busca pelo nome{left.record.location ? " e pela pasta" : ""}</Typography.Text></>
          : <>Desinstalação concluída <Typography.Text type="secondary" style={{ fontSize: 13, fontWeight: 400 }}>· o Raio-X já procurou o que ficou para trás</Typography.Text></>}>
        {leftPanel}
      </Modal>

      <Modal open={!!manual} title="Procurar sobras de outro programa" okText="Procurar sobras" cancelText="Cancelar" onCancel={() => setManual(null)} onOk={searchManual}
        okButtonProps={{ icon: <SearchOutlined />, disabled: !manual?.name.trim() && !manual?.folder }} destroyOnHidden>
        <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
          Para programas que já não aparecem na lista: removidos antes do Raio-X ou cuja entrada sumiu. O Raio-X procura pastas, atalhos e chaves do registro com esse nome. A busca é somente leitura e nada vem marcado para remover.
        </Typography.Paragraph>
        <div style={{ marginBottom: 6, fontWeight: 500 }}>Nome do programa</div>
        <Input autoFocus placeholder="Ex.: Notepad++, OBS Studio, Zoom" value={manual?.name || ""} maxLength={120}
          onChange={(e) => setManual((m) => ({ folder: m?.folder || "", name: e.target.value }))} onPressEnter={searchManual} />
        <div style={{ margin: "14px 0 6px", fontWeight: 500 }}>Pasta do programa <span className="muted" style={{ fontWeight: 400 }}>(opcional)</span></div>
        <Space.Compact style={{ width: "100%" }}>
          <Input readOnly placeholder="Se a pasta de instalação ficou para trás, escolha-a aqui" value={manual?.folder || ""} />
          {manual?.folder && <Button aria-label="Limpar a pasta escolhida" title="Limpar a pasta escolhida" icon={<CloseOutlined />} onClick={() => setManual((m) => ({ name: m?.name || "", folder: "" }))} />}
          <Button icon={<FolderOpenOutlined />} onClick={pickManualFolder}>Escolher…</Button>
        </Space.Compact>
        <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginTop: 12, marginBottom: 0 }}>
          Nomes curtos ou comuns (como “Setup” ou “Update”) não são aceitos, e um programa que ainda está instalado precisa ser desinstalado primeiro.
        </Typography.Paragraph>
      </Modal>

      <div ref={listTop} />
      <Section title="Programas e apps instalados" sub="Somente leitura. A lista vem do registro do Windows (a mesma de Configurações › Aplicativos) e do gerenciador de pacotes da Microsoft Store.">
        <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
          <Input data-hotkey="search" prefix={<SearchOutlined />} placeholder="Pesquisar por nome, editor ou versão" allowClear value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 300 }} />
          <Segmented value={kind} onChange={(v) => setKind(v as typeof kind)} options={[{ value: "all", label: "Todos" }, { value: "win32", label: "Programas" }, { value: "store", label: "Store" }]} />
          <Select value={period} onChange={setPeriod} style={{ width: 290 }} options={[
            { value: "", label: "Qualquer data" }, { value: "7", label: "Instalados ou atualizados em 7 dias" }, { value: "30", label: "Instalados ou atualizados em 30 dias" },
            { value: "90", label: "Instalados ou atualizados em 90 dias" }, { value: "365", label: "Instalados ou atualizados em 1 ano" },
          ]} />
          <Checkbox checked={showSystem} onChange={(e) => setShowSystem(e.target.checked)}>Mostrar componentes do Windows</Checkbox>
          <span style={{ flex: 1 }} />
          {missing > 0 && <Tooltip title="Soma os arquivos da pasta de instalação dos programas sem tamanho informado (somente leitura)"><Button icon={<BarChartOutlined />} onClick={measure}>Medir tamanhos que faltam</Button></Tooltip>}
          <Typography.Text type="secondary">{plural(rows.length, "item", "itens")}</Typography.Text>
          <ColumnPicker api={() => appsApi.current} stateKey="apps" />
        </Flex>
        <Grid<InstalledApp> rowData={rows} columnDefs={appCols} getRowId={(p) => p.data.id} rowHeight={58} height={620} onApi={(a) => { appsApi.current = a; }} stateKey="apps" />
        <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "12px 0 0" }}>
          <InfoCircleOutlined /> <b>Datas:</b> “Instalado em” é a data gravada pelo instalador; quando ele não informa, o app estima pela criação da pasta do programa ou pelo registro (selo “estimada”).
          “Atualizado em” é a última vez que o programa regravou seus dados no registro do Windows. Se uma atualização do Windows regravou vários programas no mesmo dia, essa data é ignorada. Nos apps da Store, o Windows informa a data da versão instalada atualmente.
          {ms ? " Lista lida em " + fmtDuration(ms) + "." : ""}
        </Typography.Paragraph>
      </Section>

      <Section title="O que entrou e o que foi atualizado, mês a mês" sub="Últimos 12 meses, pela data de instalação e pela última atualização registrada. Clique num nome para achá-lo na lista acima. Nos apps da Store, o Windows só informa a data da versão atual, que conta como atualização.">
        <MonthList months={months} onPick={findApp} />
      </Section>
      {busy.node}
    </>
  );
}
