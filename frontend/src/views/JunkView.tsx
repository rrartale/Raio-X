import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Card, Col, Flex, Input, Progress, Row, Segmented, Select, Tag, Tooltip, Typography } from "antd";
import { CheckCircleOutlined, DeleteOutlined, InfoCircleOutlined, LockOutlined, ReloadOutlined, SafetyCertificateOutlined, SafetyOutlined, SearchOutlined, StopOutlined, WarningOutlined } from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, onEvent, type JunkCleanResult, type JunkItem, type JunkProgress, type JunkResult } from "../api";
import { PageHeader } from "../Shell";
import { ActionBar, EmptyState, Kpis, PathActions, Section } from "../components/common";
import { Grid } from "../components/Grid";
import { baseName, dirName, errMsg, fmtBytes, fmtDate, nf, norm, plural, relDays } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";
import { BinCard } from "./RepoView";

type Kind = "leveldb" | "oldlog" | "tmp" | "dmp";
type State = "ok" | "inuse" | "protected" | "denied" | "critical";

const KINDS: { key: Kind; label: string; hint: string }[] = [
  { key: "dmp", label: "Relatórios de falha (.dmp)", hint: "Cópias da memória de programas que travaram. Só servem para enviar ao suporte." },
  { key: "oldlog", label: "Logs antigos (.old)", hint: "Logs anteriores guardados pelos programas ao começar um novo." },
  { key: "tmp", label: "Temporários antigos (.tmp)", hint: "Temporários sem alteração há mais de uma semana." },
  { key: "leveldb", label: "Diários antigos (LOG.old)", hint: "Diário anterior do banco de dados interno de Chrome, Edge, WhatsApp, Teams e outros. Volta a ser criado quando o programa abre." },
];

const STATE: Record<State, { label: string; color: string; hint: string }> = {
  ok: { label: "Pode apagar", color: "success", hint: "Pode ir para a Lixeira." },
  inuse: { label: "Em uso", color: "warning", hint: "Aberto por um programa agora. Feche o programa e busque de novo." },
  protected: { label: "Protegido", color: "default", hint: "Em Arquivos de Programas ou ProgramData: exige administrador, e o Raio-X não usa administrador." },
  denied: { label: "Sem permissão", color: "default", hint: "O Windows não deixa o seu usuário apagar este arquivo." },
  critical: { label: "Pasta crítica", color: "blue", hint: "Fica numa pasta crítica do Windows. O Raio-X nunca apaga nada ali, nem com administrador." },
};
const STATE_ORDER: State[] = ["ok", "inuse", "protected", "denied", "critical"];

function FileCell({ it }: { it: JunkItem }) {
  return (
    <div className="cell-2">
      <span className="cell-name mono">{baseName(it.path)}</span>
      <div className="sub mono" title={it.path}>{dirName(it.path)}</div>
    </div>
  );
}

function StateTag({ state, reason }: { state: string; reason?: string }) {
  const s = STATE[state as State] || STATE.denied;
  return <Tooltip title={reason || s.hint}><Tag color={s.color}>{s.label}</Tag></Tooltip>;
}

export function JunkView() {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<JunkProgress | null>(null);
  const [result, setResult] = useState<JunkResult | null>(null);
  const [kind, setKind] = useState<Kind | "all">("all");
  const [state, setState] = useState<State | null>(null);
  const [program, setProgram] = useState<string | null>(null);
  const [q, setQ] = useState("");
  const [sel, setSel] = useState<JunkItem[]>([]);
  const gridApi = useRef<GridApi<JunkItem> | null>(null);
  const idRef = useRef<string | null>(null);
  const filterRef = useRef({ kind: "all" as Kind | "all", state: null as State | null, program: null as string | null, q: "" });

  useEffect(() => {
    const offP = onEvent<JunkProgress>("junk:progress", (p) => { if (p.scanId === idRef.current) setProgress(p); });
    const offD = onEvent<string>("junk:done", async (id) => {
      if (id !== idRef.current) return;
      try {
        const r = await api.GetJunkResult(id);
        setResult(r); setSel([]); setKind("all"); setState(null); setProgram(null);
        toast(r.partial ? "Busca interrompida: resultados parciais." : plural((r.items || []).length, "arquivo encontrado", "arquivos encontrados") + ".", r.partial ? "info" : "ok");
      } catch (e) { showError("Não foi possível ler o resultado", e); }
      setRunning(false);
    });
    return () => { offP(); offD(); };
  }, [toast, showError]);

  useEffect(() => { filterRef.current = { kind, state, program, q: norm(q) }; gridApi.current?.onFilterChanged(); }, [kind, state, program, q]);

  const start = useCallback(async () => {
    try {
      const p = await api.StartJunkScan();
      idRef.current = p.scanId;
      setRunning(true); setProgress(p); setResult(null); setSel([]);
    } catch (e) { showError("Não foi possível começar a busca", e); }
  }, [showError]);

  const items = useMemo(() => (result?.items || []).filter((i) => !i.sent), [result]);
  const byKind = useMemo(() => {
    const t = {} as Record<Kind, { bytes: number; count: number }>;
    KINDS.forEach((k) => { t[k.key] = { bytes: 0, count: 0 }; });
    items.forEach((i) => { const k = t[i.kind as Kind]; if (k && i.selectable) { k.bytes += i.size; k.count++; } });
    return t;
  }, [items]);
  const byState = useMemo(() => {
    const t = {} as Record<State, { bytes: number; count: number }>;
    STATE_ORDER.forEach((s) => { t[s] = { bytes: 0, count: 0 }; });
    items.forEach((i) => { const s = t[i.state as State]; if (s) { s.bytes += i.size; s.count++; } });
    return t;
  }, [items]);
  const programs = useMemo(() => {
    const m = new Map<string, { bytes: number; count: number }>();
    items.forEach((i) => { const p = m.get(i.program) || { bytes: 0, count: 0 }; p.bytes += i.size; p.count++; m.set(i.program, p); });
    return [...m.entries()].sort((a, b) => b[1].bytes - a[1].bytes).map(([p, v]) => ({ value: p, label: p + " · " + fmtBytes(v.bytes) + " (" + nf.format(v.count) + ")" }));
  }, [items]);
  const canClean = !!result && !result.partial;

  const selectSafe = () => {
    let n = 0, bytes = 0;
    gridApi.current?.forEachNodeAfterFilter((node) => {
      const it = node.data;
      const pick = !!it && it.selectable;
      node.setSelected(pick);
      if (pick) { n++; bytes += it!.size; }
    });
    toast(n ? plural(n, "arquivo selecionado", "arquivos selecionados") + " (" + fmtBytes(bytes) + ")." : "Nada que possa ir para a Lixeira com os filtros atuais.");
  };

  // Atualiza a lista com o que saiu do lugar e mostra o resumo da limpeza.
  const finish = useCallback((r: JunkResult, res: JunkCleanResult) => {
    const sent = new Set((res.sent || []).map((s) => s.path.toLowerCase()));
    setResult({ ...r, bin: res.bin, items: (r.items || []).map((i) => (sent.has(i.path.toLowerCase()) ? { ...i, sent: true, selectable: false } : i)) });
    gridApi.current?.deselectAll();
    setSel([]);
    const preserved = res.preserved || [], pending = res.pending || [];
    info({
      title: "Limpeza concluída", width: 780,
      extra: <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin().catch((e) => toast(errMsg(e), "error"))}>Abrir Lixeira</Button>,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Enviado à Lixeira", value: fmtBytes(res.sentBytes), sub: plural((res.sent || []).length, "arquivo", "arquivos"), big: true },
            { label: "Preservados", value: nf.format(preserved.length) },
            { label: "Pendentes (Lixeira cheia)", value: nf.format(pending.length) },
          ]} />
          {preserved.length > 0 && <><Typography.Title level={5}>Preservados e motivos</Typography.Title><div className="result-list">{preserved.map((x) => <div key={x.path}><span className="mono">{x.path}</span><div className="small warn-text">{x.reason}</div></div>)}</div></>}
          {pending.length > 0 && <><Typography.Title level={5}>Pendentes</Typography.Title><div className="result-list">{pending.map((x) => <div key={x.path}><b>{fmtBytes(x.size)}</b> · <span className="mono">{x.path}</span><div className="small muted">{x.reason}</div></div>)}</div></>}
          <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>O espaço fica livre depois que você esvaziar a Lixeira. A operação fica no <b>Histórico e desfazer</b>; para restaurar, use a Lixeira.</>} />
        </>
      ),
    });
  }, [info, toast]);

  const clean = useCallback(async () => {
    if (!result) return;
    const list = sel.filter((i) => i.selectable && !i.sent);
    if (!list.length) return;
    const bytes = list.reduce((s, i) => s + i.size, 0);
    const bin = result.bin;
    const over = bin.max > 0 && bin.used + bytes > bin.max * 0.97;
    const label = "Mandar " + plural(list.length, "arquivo", "arquivos") + " para a Lixeira (" + fmtBytes(bytes) + ")";
    const ok = await confirm({
      title: "Confirmar envio à Lixeira", okText: label, danger: true, width: 800,
      content: (
        <>
          <p>Os arquivos abaixo vão para a <b>Lixeira do Windows</b>. Nada é apagado de vez, e dá para restaurar pela Lixeira.</p>
          <Alert type="info" showIcon style={{ marginBottom: 8 }} title="Os programas recriam esses arquivos quando precisam. É normal alguns voltarem depois que você abrir o programa de novo." />
          {over && <Alert type="warning" showIcon style={{ marginBottom: 8 }} title="A Lixeira está quase cheia" description="O Raio-X envia só o que couber e deixa o resto como pendente, para o Windows não apagar de vez os itens mais antigos da Lixeira." />}
          <div className="result-list">{list.slice(0, 200).map((i) => <div key={i.id}><b>{fmtBytes(i.size)}</b> · <span className="mono">{i.path}</span></div>)}{list.length > 200 && <div>… e mais {nf.format(list.length - 200)}</div>}</div>
          <Alert type="info" showIcon title="Cada arquivo é conferido de novo logo antes do envio. Se mudou ou passou a ser usado, ele fica onde está e o motivo aparece no resumo." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Enviando à Lixeira", "Conferindo e enviando " + plural(list.length, "arquivo", "arquivos") + "…");
    let res;
    try { res = await api.CleanJunkFiles(result.scanId, list.map((i) => i.id)); } catch (e) { busy.close(); showError("A limpeza não foi feita", e); return; }
    busy.close();
    finish(result, res);
  }, [result, sel, confirm, busy, showError, finish]);

  const protectedItems = useMemo(() => items.filter((i) => i.state === "protected"), [items]);
  const cleanProtected = useCallback(async () => {
    if (!result || !protectedItems.length) return;
    const list = protectedItems;
    const bytes = list.reduce((s, i) => s + i.size, 0);
    const ok = await confirm({
      title: "Limpar os arquivos protegidos", okText: "Pedir permissão e mandar para a Lixeira", danger: true, width: 800,
      content: (
        <>
          <p>Estes arquivos ficam em <b>Arquivos de Programas</b> ou <b>ProgramData</b>. O Windows só deixa mexer neles com permissão de administrador.</p>
          <Alert type="warning" showIcon style={{ marginBottom: 8 }} title="O Windows vai mostrar o aviso &quot;Deseja permitir que este aplicativo faça alterações?&quot;."
            description="A permissão vale só para esta limpeza. O Raio-X continua aberto sem administrador. Se você clicar em Não, nada é alterado." />
          <div className="result-list">{list.map((i) => <div key={i.id}><b>{fmtBytes(i.size)}</b> · <span className="mono">{i.path}</span></div>)}</div>
          <Alert type="info" showIcon title={<>Os {plural(list.length, "arquivo", "arquivos")} ({fmtBytes(bytes)}) vão para a <b>Lixeira</b>. Cada um é conferido de novo (mesmo tamanho e data). O antivírus pode impedir os arquivos dele; nesse caso eles ficam onde estão e o motivo aparece no resumo.</>} />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Aguardando a permissão do Windows", "Aceite o aviso do Windows para continuar…");
    let res;
    try { res = await api.CleanProtectedJunk(result.scanId, list.map((i) => i.id)); } catch (e) { busy.close(); showError("A limpeza dos protegidos não foi feita", e); return; }
    busy.close();
    finish(result, res);
  }, [result, protectedItems, confirm, busy, showError, finish]);

  const cols = useMemo<ColDef<JunkItem>[]>(() => [
    { headerName: "Arquivo", field: "path", flex: 3, minWidth: 300, autoHeight: true, cellRenderer: (p: { data: JunkItem }) => <FileCell it={p.data} /> },
    { headerName: "Programa", field: "program", flex: 1, minWidth: 170, autoHeight: true, cellRenderer: (p: { data: JunkItem }) => <div className="cell-2"><span>{p.data.program}</span><div className="sub">{p.data.where}</div></div> },
    { headerName: "Tipo", field: "kindLabel", width: 200, cellClass: "muted" },
    { headerName: "Tamanho", field: "size", width: 110, sort: "desc", sortingOrder: ["desc", "asc"], type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value), cellStyle: { fontWeight: 600 } },
    { headerName: "Alterado", field: "lastMod", width: 130, sortingOrder: ["desc", "asc"], cellRenderer: (p: { data: JunkItem }) => (p.data.lastMod ? <div className="cell-2"><b>{relDays(p.data.lastMod)}</b><div className="sub">{fmtDate(p.data.lastMod)}</div></div> : <span className="faint">—</span>) },
    { headerName: "Situação", field: "state", width: 130, comparator: (a: State, b: State) => STATE_ORDER.indexOf(a) - STATE_ORDER.indexOf(b), cellRenderer: (p: { data: JunkItem }) => <StateTag state={p.data.state} reason={p.data.reason} /> },
    { headerName: "", colId: "act", width: 90, sortable: false, cellRenderer: (p: { data: JunkItem }) => <PathActions path={p.data.path} kind="file" /> },
  ], []);

  const selBytes = sel.reduce((s, i) => s + i.size, 0);

  return (
    <>
      <PageHeader view="junk" actions={!running && <Button type={result ? "default" : "primary"} icon={result ? <ReloadOutlined /> : <SearchOutlined />} data-hotkey="refresh" onClick={start}>{result ? "Buscar de novo" : "Buscar arquivos inúteis"}</Button>} />

      {running && (() => {
        const g = progress || ({ current: "", dirs: 0, found: 0, bytes: 0 } as unknown as JunkProgress);
        return (
          <Section title="Procurando arquivos inúteis" sub="Somente leitura. Links e junctions não são seguidos. Costuma levar menos de um minuto."
            extra={<Button danger icon={<StopOutlined />} onClick={() => { api.CancelJunkScan(); toast("Cancelando a busca…"); }}>Cancelar</Button>}>
            <Progress percent={100} status="active" showInfo={false} />
            <div className="current-path" style={{ margin: "10px 0 16px" }}>{g.current || "…"}</div>
            <Kpis card={false} items={[
              { label: "Pastas lidas", value: nf.format(g.dirs) },
              { label: "Arquivos encontrados", value: nf.format(g.found) },
              { label: "Tamanho encontrado", value: fmtBytes(g.bytes) },
            ]} />
          </Section>
        );
      })()}

      {!running && !result && (
        <Section>
          <EmptyState text={<>
            Procura nas pastas de dados dos programas (AppData) os arquivos que eles deixam para trás e recriam sozinhos: relatórios de falha (<span className="mono">.dmp</span>),
            logs antigos (<span className="mono">.log.old</span>), temporários esquecidos (<span className="mono">.tmp</span> com mais de uma semana) e diários antigos (<span className="mono">LOG.old</span>).
            Arquivos de Programas e ProgramData aparecem só para conferência.
          </>} />
          <Flex justify="center" style={{ marginTop: 8 }}><Button type="primary" size="large" icon={<SearchOutlined />} onClick={start}>Buscar arquivos inúteis</Button></Flex>
        </Section>
      )}

      {!running && result && (
        <>
          {result.partial && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Resultado parcial" description="A busca foi interrompida; a limpeza fica bloqueada até uma busca completa." />}

          <Row gutter={16}>
            <Col xs={24} xl={16}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <Kpis card={false} items={[
                  { label: "Pode ir para a Lixeira", value: fmtBytes(byState.ok.bytes), sub: plural(byState.ok.count, "arquivo", "arquivos"), big: true },
                  ...KINDS.map((k) => ({ label: <Tooltip title={k.hint}>{k.label}</Tooltip>, value: fmtBytes(byKind[k.key].bytes), sub: plural(byKind[k.key].count, "arquivo", "arquivos") })),
                ]} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "16px 0 0" }}>
                  <InfoCircleOutlined /> {nf.format(result.dirs)} pastas lidas em {(result.durationMs / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} s
                  {result.denied > 0 && <> · {plural(result.denied, "pasta sem acesso foi pulada", "pastas sem acesso foram puladas")}</>}
                  {byState.inuse.count + byState.protected.count + byState.denied.count > 0 && <> · fora da limpeza: {plural(byState.inuse.count, "em uso", "em uso")}, {plural(byState.protected.count, "protegido", "protegidos")}{byState.denied.count > 0 && <>, {plural(byState.denied.count, "sem permissão", "sem permissão")}</>}</>}.
                </Typography.Paragraph>
              </Card>
            </Col>
            <Col xs={24} xl={8}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <BinCard bin={result.bin} extra={selBytes} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "12px 0 0" }}>
                  <WarningOutlined /> Os programas recriam esses arquivos quando precisam. O ganho é pequeno, mas a limpeza é segura.
                </Typography.Paragraph>
              </Card>
            </Col>
          </Row>

          <Section title="Arquivos encontrados" sub="Nada vem marcado. Itens em uso, protegidos ou sem permissão aparecem só para conferência.">
            {protectedItems.length > 0 && (
              <Alert type="info" showIcon icon={<LockOutlined />} style={{ marginBottom: 12 }}
                title={plural(protectedItems.length, "arquivo protegido", "arquivos protegidos") + " (" + fmtBytes(protectedItems.reduce((s, i) => s + i.size, 0)) + ") em Arquivos de Programas ou ProgramData"}
                description="Para mexer neles o Windows pede permissão de administrador. O Raio-X pede só para esta limpeza, e você aceita ou recusa no aviso do Windows."
                action={<Button icon={<SafetyCertificateOutlined />} disabled={!canClean} onClick={cleanProtected}>Limpar os protegidos</Button>} />
            )}
            <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
              <Input data-hotkey="search" allowClear prefix={<SearchOutlined />} placeholder="Procurar no caminho" value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 240 }} />
              <Segmented<Kind | "all"> value={kind} onChange={setKind} options={[
                { value: "all", label: "Todos (" + nf.format(items.length) + ")" },
                ...KINDS.map((k) => ({ value: k.key, label: k.label.replace(/ \(.*\)$/, "") + " (" + nf.format(items.filter((i) => i.kind === k.key).length) + ")" })),
              ]} />
              <Select allowClear placeholder="Todas as situações" value={state} onChange={(v) => setState(v ?? null)} style={{ width: 170 }}
                options={STATE_ORDER.filter((s) => byState[s].count).map((s) => ({ value: s, label: STATE[s].label + " (" + nf.format(byState[s].count) + ")" }))} />
              <Select allowClear showSearch placeholder="Todos os programas" value={program} onChange={(v) => setProgram(v ?? null)} options={programs} style={{ width: 280 }} popupMatchSelectWidth={false} />
              <Button icon={<SafetyOutlined />} disabled={!canClean} onClick={selectSafe}>Selecionar o que pode ir</Button>
              <Button type="text" onClick={() => gridApi.current?.deselectAll()}>Limpar seleção</Button>
            </Flex>
            {!items.length ? <EmptyState icon={<CheckCircleOutlined />} text="Nenhum arquivo inútil encontrado." /> : (
              <Grid<JunkItem> rowData={items} columnDefs={cols} getRowId={(p) => p.data.id} height={620} stateKey="junk" onApi={(a) => { gridApi.current = a; }}
                rowSelection={{ mode: "multiRow", checkboxes: true, headerCheckbox: true, selectAll: "filtered", isRowSelectable: (n) => canClean && !!n.data?.selectable }}
                isExternalFilterPresent={() => { const f = filterRef.current; return f.kind !== "all" || !!f.state || !!f.program || !!f.q; }}
                doesExternalFilterPass={(n) => {
                  const f = filterRef.current, d = n.data;
                  return !!d && (f.kind === "all" || d.kind === f.kind) && (!f.state || d.state === f.state) && (!f.program || d.program === f.program) && (!f.q || norm(d.path).includes(f.q));
                }}
                onSelectionChanged={(e) => setSel(e.api.getSelectedRows())} />
            )}
          </Section>

          <ActionBar note={<><InfoCircleOutlined /> Cada arquivo é conferido de novo antes do envio. Tudo vai para a Lixeira e fica no Histórico.</>}>
            <Button danger type="primary" size="large" icon={<DeleteOutlined />} disabled={!sel.length || !canClean || !result.bin.available} onClick={clean}>
              {sel.length ? "Mandar " + plural(sel.length, "arquivo", "arquivos") + " para a Lixeira (" + fmtBytes(selBytes) + ")" : "Selecione arquivos para mandar à Lixeira"}
            </Button>
          </ActionBar>
        </>
      )}
      {busy.node}
    </>
  );
}
