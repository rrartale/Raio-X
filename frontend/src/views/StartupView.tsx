import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Card, Checkbox, Flex, Input, Segmented, Switch, Tag, Tooltip } from "antd";
import {
  AppstoreOutlined, CheckCircleOutlined, ClearOutlined, ClockCircleOutlined, DesktopOutlined, FilterOutlined, FolderOpenOutlined, KeyOutlined, PauseCircleOutlined, PlayCircleOutlined,
  ReloadOutlined, ScheduleOutlined, SearchOutlined, SettingOutlined, WarningOutlined,
} from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, type StartupItem, type StartupResult } from "../api";
import { PageHeader, useNav } from "../Shell";
import { EmptyState, Kpis, PathActions } from "../components/common";
import { ColumnPicker, Grid } from "../components/Grid";
import { errMsg, fmtDate, fmtDuration, nf, norm, plural } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";

type Filter = "apps" | "task" | "service" | "all";

const SOURCE: Record<string, [string, React.ReactNode]> = {
  run: ["Registro (Executar)", <KeyOutlined />],
  folder: ["Pasta Inicializar", <FolderOpenOutlined />],
  task: ["Tarefa agendada", <ScheduleOutlined />],
  service: ["Serviço", <SettingOutlined />],
};

export function StartupView({ active }: { active: boolean }) {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const nav = useNav();
  const [res, setRes] = useState<StartupResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [filter, setFilter] = useState<Filter>("apps");
  const [q, setQ] = useState("");
  const [showMs, setShowMs] = useState(true);
  const [onlyInvalid, setOnlyInvalid] = useState(false);
  const gridApi = useRef<GridApi<StartupItem> | null>(null);
  const icons = useRef<Record<string, string>>({});
  const iconRun = useRef(0);

  const loadIcons = useCallback(async (items: StartupItem[]) => {
    const run = ++iconRun.current;
    const ids = items.filter((x) => !(x.id in icons.current)).map((x) => x.id);
    for (let i = 0; i < ids.length; i += 24) {
      const chunk = ids.slice(i, i + 24);
      try {
        const got = (await api.GetStartupIcons(chunk)) || {};
        for (const id of chunk) icons.current[id] = got[id] || "";
      } catch { return; }
      if (run !== iconRun.current) return;
      gridApi.current?.refreshCells({ columns: ["name"], force: true });
    }
  }, []);

  const load = useCallback(async (notify = false) => {
    setLoading(true);
    try {
      const r = await api.ListStartup();
      setRes(r);
      loadIcons(r.items || []);
      if (notify) toast("Lista atualizada.", "ok");
    } catch (e) { toast(errMsg(e), "error"); }
    setLoading(false);
  }, [toast, loadIcons]);

  const started = useRef(false);
  useEffect(() => { if (active && !started.current) { started.current = true; load(); } }, [active, load]);

  const items = useMemo(() => res?.items || [], [res]);
  const rows = useMemo(() => {
    const nq = norm(q);
    return items.filter((x) =>
      (onlyInvalid ? x.fileState === "missing"
        : (filter === "all" || (filter === "apps" ? x.source === "run" || x.source === "folder" : x.source === filter)) && (showMs || !x.microsoft)) &&
      (!nq || norm(x.name + " " + x.publisher + " " + x.description + " " + x.path).includes(nq)));
  }, [items, filter, q, showMs, onlyInvalid]);

  const patch = (id: string, p: Partial<StartupItem>) => setRes((r) => (r ? { ...r, items: (r.items || []).map((x) => (x.id === id ? { ...x, ...p } : x)) } : r));

  const toggle = useCallback(async (x: StartupItem, on: boolean) => {
    busy.open(on ? "Ativando " + x.name : "Desativando " + x.name, x.needsAdmin ? "Aprove o aviso de administrador do Windows para continuar…" : "Gravando a mudança…");
    try {
      await api.SetStartupEnabled(x.id, on);
      busy.close();
      patch(x.id, { enabled: on, disabledAt: on ? 0 : Date.now() });
      toast(on ? `“${x.name}” volta a abrir com o Windows.` : `“${x.name}” não abre mais com o Windows. Para voltar, é só ativar de novo.`, "ok");
    } catch (e) { busy.close(); showError("A mudança não foi feita", e); }
  }, [busy, toast, showError]);

  const invalid = items.filter((x) => x.fileState === "missing");
  const removable = invalid.filter((x) => x.canRemove);

  const removeInvalid = useCallback(async (list: StartupItem[]) => {
    if (!list.length) return;
    const admin = list.some((x) => (x.source === "task" ? x.needsAdmin : x.scope === "machine"));
    const regs = list.filter((x) => x.source === "run").length;
    const tasks = list.filter((x) => x.source === "task").length;
    const links = list.length - regs - tasks;
    const ok = await confirm({
      title: plural(list.length, "Remover entrada inválida", "Remover entradas inválidas"), danger: true, width: 760, icon: <ClearOutlined />,
      okText: admin ? "Remover (pede administrador)" : "Remover",
      content: (
        <>
          <p>Estas entradas tentam abrir arquivos que <b>não existem mais</b> (o programa foi apagado ou movido). Removê-las não afeta nenhum programa instalado.</p>
          <div className="result-list">
            {list.map((x) => <div key={x.id}>{SOURCE[x.source]?.[1]} <b>{x.name}</b><div className="mono small muted">{x.path || x.command}</div></div>)}
          </div>
          <ul>
            {regs > 0 && <li>{regs === 1
              ? <>1 valor do registro é copiado para um arquivo <b>.reg</b> antes de ser apagado; o <b>Histórico</b> permite restaurá-lo.</>
              : <>{nf.format(regs)} valores do registro são copiados para arquivos <b>.reg</b> antes de serem apagados; o <b>Histórico</b> permite restaurá-los.</>}</li>}
            {tasks > 0 && <li>{tasks === 1
              ? <>1 tarefa agendada é copiada para um arquivo <b>.xml</b> antes de ser apagada; o <b>Histórico</b> permite recriá-la.</>
              : <>{nf.format(tasks)} tarefas agendadas são copiadas para arquivos <b>.xml</b> antes de serem apagadas; o <b>Histórico</b> permite recriá-las.</>}</li>}
            {links > 0 && <li>{plural(links, "atalho vai", "atalhos vão")} para a <b>Lixeira</b>.</li>}
            {admin && <li>Alguns itens valem para todos os usuários: o Windows vai pedir <b>permissão de administrador</b> só para esta remoção.</li>}
          </ul>
          <p className="muted small">Cada item é conferido de novo antes: se o arquivo voltou a existir, ele é mantido.</p>
        </>
      ),
    });
    if (!ok) return;
    busy.open("Removendo entradas inválidas", admin ? "Aprove o aviso de administrador do Windows para continuar…" : "Removendo…");
    let r;
    try { r = await api.RemoveInvalidStartup(list.map((x) => x.id)); } catch (e) { busy.close(); showError("As entradas não foram removidas", e); await load(); return; }
    busy.close();
    const problems = (r.items || []).filter((i) => !i.ok || i.note);
    await info({
      title: r.failed ? "Remoção concluída com pendências" : "Entradas inválidas removidas", width: 700,
      extra: r.backupDir ? <Button icon={<FolderOpenOutlined />} onClick={() => api.OpenFolder(r.backupDir).catch((e) => toast(errMsg(e), "error"))}>Abrir cópias de segurança</Button> : undefined,
      content: (
        <>
          <Kpis card={false} items={[{ label: "Removidas", value: nf.format(r.removed) }, { label: "Com problema", value: nf.format(r.failed) }]} />
          {problems.length > 0 && <div className="result-list">{problems.map((p) => <div key={p.id}><b>{p.name}</b><div className={"small " + (p.ok ? "muted" : "warn-text")}>{p.note}</div></div>)}</div>}
          <p className="muted" style={{ marginTop: 12 }}>Para desfazer: valores do registro e tarefas agendadas voltam em <b>Histórico e desfazer</b>; atalhos voltam pela Lixeira.</p>
        </>
      ),
    });
    setOnlyInvalid(false);
    await load();
  }, [confirm, busy, showError, info, toast, load]);

  const cols = useMemo<ColDef<StartupItem>[]>(() => [
    {
      headerName: "Ativa", colId: "on", width: 86, sortable: true, valueGetter: (p) => (p.data?.enabled ? 1 : 0),
      cellRenderer: (p: { data: StartupItem }) => {
        const x = p.data;
        if (!x.canToggle) {
          return <Tooltip title="Serviços são mudados pelo próprio Windows: Ferramentas do Windows › Serviços."><Switch size="small" checked disabled /></Tooltip>;
        }
        return (
          <Tooltip title={x.needsAdmin ? "Vale para todos os usuários: mudar pede administrador" : x.enabled ? "Desativar (o programa continua instalado)" : "Ativar de novo"}>
            <Switch size="small" checked={x.enabled} onChange={(v) => toggle(x, v)} />
          </Tooltip>
        );
      },
    },
    {
      headerName: "Nome", field: "name", flex: 2, minWidth: 230, comparator: (a: string, b: string) => norm(a).localeCompare(norm(b), "pt-BR"),
      cellRenderer: (p: { data: StartupItem }) => {
        const x = p.data, ic = icons.current[x.id];
        return (
          <div className="app-cell" title={x.command}>
            <span className="app-icon">{ic ? <img src={ic} alt="" draggable={false} /> : <AppstoreOutlined />}</span>
            <div className="cell-2">
              <div className="cell-name one">{x.name}</div>
              {x.fileState === "missing"
                ? <div className="sub one warn-text"><WarningOutlined /> Arquivo não existe mais</div>
                : <div className="sub one">{[x.publisher || "Editor não informado", x.description && x.description !== x.name ? x.description : ""].filter(Boolean).join(" · ")}</div>}
            </div>
          </div>
        );
      },
    },
    {
      headerName: "Situação", colId: "state", width: 160, valueGetter: (p) => (p.data ? (p.data.running ? 2 : 0) + (p.data.enabled ? 1 : 0) : 0),
      cellRenderer: (p: { data: StartupItem }) => {
        const x = p.data;
        return (
          <div className="cell-2">
            {x.running ? <Tag color="success" icon={<PlayCircleOutlined />}>Aberto agora</Tag> : <Tag variant="filled">{x.enabled ? "Fechado" : "Desativado"}</Tag>}
            {!x.enabled && x.disabledAt > 0 && <div className="sub one">desde {fmtDate(x.disabledAt)}</div>}
          </div>
        );
      },
    },
    {
      headerName: "Quando abre", colId: "when", width: 170, valueGetter: (p) => p.data?.trigger || "ao entrar na conta",
      cellRenderer: (p: { data: StartupItem }) => <div className="cell-2"><span>{p.data.trigger || "ao entrar na conta"}</span><div className="sub">{p.data.scope === "user" ? "Só a sua conta" : "Todos os usuários"}</div></div>,
    },
    {
      headerName: "De onde vem", colId: "src", flex: 1.3, minWidth: 200, valueGetter: (p) => p.data?.source,
      cellRenderer: (p: { data: StartupItem }) => (
        <Tooltip title={p.data.location}><div className="cell-2">{SOURCE[p.data.source]?.[1]} {SOURCE[p.data.source]?.[0]}<div className="sub mono" style={{ wordBreak: "normal", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{p.data.location}</div></div></Tooltip>
      ),
    },
    {
      headerName: "Abre o arquivo", field: "path", flex: 2, minWidth: 260, cellClass: "mono", tooltip: (p) => p.data?.command,
      cellRenderer: (p: { data: StartupItem }) => <span className={p.data.fileState === "missing" ? "warn-text" : undefined}>{p.data.path || p.data.command || "—"}</span>,
    },
    {
      headerName: "", colId: "act", width: 160, sortable: false, resizable: false,
      cellRenderer: (p: { data: StartupItem }) => (
        <Flex gap={2} align="center" style={{ height: "100%" }}>
          {p.data.path && p.data.fileState === "ok" && <PathActions path={p.data.path} kind="file" />}
          {p.data.source === "run" && <Tooltip title="Abrir esta chave no Editor do Registro (ele pede administrador; só abre, não altera)"><Button type="text" size="small" aria-label="Abrir esta chave no Editor do Registro" icon={<KeyOutlined />} onClick={() => api.OpenRegistryKey(p.data.location).catch((e) => toast(errMsg(e), "error"))} /></Tooltip>}
          {p.data.canRemove && <Tooltip title="Remover esta entrada inválida (com cópia de segurança)"><Button size="small" icon={<ClearOutlined />} onClick={() => removeInvalid([p.data])}>Remover</Button></Tooltip>}
        </Flex>
      ),
    },
  ], [toggle, removeInvalid, toast]);

  const header = (
    <PageHeader view="startup" actions={<>
      <Button icon={<SettingOutlined />} onClick={() => nav.go("tools")}>Ferramentas do Windows</Button>
      <Button data-hotkey="refresh" icon={<ReloadOutlined />} loading={loading} onClick={() => load(true)}>Atualizar lista</Button>
    </>} />
  );
  if (!res) return <>{header}<Card loading style={{ minHeight: 200 }}><EmptyState text="Lendo o registro, as pastas Inicializar, as tarefas agendadas e os serviços…" /></Card></>;

  const apps = items.filter((x) => x.source === "run" || x.source === "folder");
  const tasks = items.filter((x) => x.source === "task");
  const svcs = items.filter((x) => x.source === "service");
  const on = items.filter((x) => x.canToggle && x.enabled).length;
  const off = items.filter((x) => x.canToggle && !x.enabled).length;
  const runningNow = items.filter((x) => x.running && x.source !== "service").length;

  return (
    <>
      {header}
      {res.warning && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title={res.warning} />}
      <Kpis items={[
        { icon: <PlayCircleOutlined />, label: "Abrem com o Windows", value: nf.format(on), sub: "programas e tarefas ativos" },
        { icon: <PauseCircleOutlined />, label: "Desativados", value: nf.format(off), sub: "continuam instalados" },
        { icon: <DesktopOutlined />, label: "Abertos agora", value: nf.format(runningNow), sub: "entre os programas e tarefas" },
        { icon: invalid.length ? <WarningOutlined /> : <CheckCircleOutlined />, tone: invalid.length ? "warn" : "ok", label: "Inválidos", value: nf.format(invalid.length), sub: invalid.length ? "apontam para arquivos apagados" : "nenhum arquivo faltando" },
        { icon: <SettingOutlined />, label: "Serviços de outros fabricantes", value: nf.format(svcs.length), sub: "iniciam automaticamente" },
      ]} />
      {invalid.length > 0 && (
        <Alert type="warning" showIcon style={{ marginBottom: 16 }}
          title={plural(invalid.length, "entrada aponta para um arquivo que não existe mais", "entradas apontam para arquivos que não existem mais")}
          description={
            <>
              <div className="invalid-list">
                {invalid.map((x) => <span key={x.id}>{SOURCE[x.source]?.[1]} <b>{x.name}</b> <span className="muted small">· {SOURCE[x.source]?.[0]}</span></span>)}
              </div>
              {removable.length < invalid.length
                ? "Serviços não são apagados por aqui; eles podem ser desativados na própria linha da lista."
                : "Elas não fazem nada além de gerar erros escondidos ao ligar o computador. Removê-las não afeta nenhum programa instalado."}
            </>
          }
          action={
            <Flex vertical gap={8}>
              {removable.length > 0 && <Button icon={<ClearOutlined />} onClick={() => removeInvalid(removable)}>Revisar e remover ({nf.format(removable.length)})</Button>}
              <Button type="text" icon={<FilterOutlined />} onClick={() => setOnlyInvalid(true)}>Ver na lista</Button>
            </Flex>
          } />
      )}
      <Card>
        <Flex gap={12} wrap align="center" style={{ marginBottom: 12 }}>
          <Segmented<Filter> value={filter} onChange={(v) => { setFilter(v); setOnlyInvalid(false); }} style={onlyInvalid ? { opacity: 0.55 } : undefined} options={[
            { value: "apps", label: `Programas (${apps.length})` },
            { value: "task", label: `Tarefas agendadas (${tasks.length})` },
            { value: "service", label: `Serviços (${svcs.length})` },
            { value: "all", label: `Tudo (${items.length})` },
          ]} />
          <Input data-hotkey="search" allowClear prefix={<SearchOutlined />} placeholder="Procurar por nome, editor ou arquivo" value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 300 }} />
          {onlyInvalid
            ? <Tag color="warning" closable onClose={(e) => { e.preventDefault(); setOnlyInvalid(false); }} style={{ padding: "3px 8px" }}><FilterOutlined /> Só as inválidas</Tag>
            : <Checkbox checked={showMs} onChange={(e) => setShowMs(e.target.checked)}>Mostrar itens da Microsoft</Checkbox>}
          <span className="small muted" style={{ marginLeft: "auto" }}>{plural(rows.length, "item", "itens")} · lido em {fmtDuration(res.durationMs)}</span>
          <ColumnPicker api={() => gridApi.current} stateKey="startup" />
        </Flex>
        {filter === "service" && (
          <Alert type="info" showIcon style={{ marginBottom: 12 }} icon={<SettingOutlined />}
            title="Serviços de outros fabricantes que iniciam sozinhos (os do Windows não aparecem aqui)"
            description={<>Alguns são essenciais para drivers, antivírus e VPNs, por isso aqui é só consulta. Para mudar um serviço, use <a onClick={() => api.RunWindowsTool("services").catch((e) => toast(errMsg(e), "error"))}>Serviços do Windows</a>.</>} />
        )}
        <Grid<StartupItem> rowData={rows} columnDefs={cols} getRowId={(p) => p.data.id} height={560} rowHeight={52} onApi={(a) => { gridApi.current = a; }} stateKey="startup"
          getRowClass={(p) => (p.data && !p.data.enabled ? "faint" : undefined)} />
        <Flex gap={18} wrap className="small muted" style={{ marginTop: 12 }}>
          <span><CheckCircleOutlined /> Desativar é o mesmo que o Gerenciador de Tarefas faz: o programa continua instalado e pode ser ativado de novo a qualquer momento.</span>
          <span><ClockCircleOutlined /> Mudanças valem a partir do próximo início do Windows.</span>
        </Flex>
      </Card>
    </>
  );
}
