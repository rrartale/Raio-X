import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Card, Col, Flex, Progress, Row, Segmented, Select, Tag, Tooltip, Typography } from "antd";
import { CheckCircleOutlined, DeleteOutlined, InfoCircleOutlined, LockOutlined, SafetyOutlined, StopOutlined, WarningOutlined } from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, onEvent, type RecycleBinInfo, type RepoAuditResult, type RepoItem, type RepoProgress, type RepoRec, type RepoSection } from "../api";
import { PageHeader } from "../Shell";
import { ActionBar, EmptyState, Kpis, PathActions, PathPicker, Section } from "../components/common";
import { Grid } from "../components/Grid";
import { errMsg, fmtBytes, fmtDate, fmtPct, nf, pct, plural, relDays } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";

const REC: Record<RepoRec, { label: string; color: string; hint: string }> = {
  delete: { label: "Pode apagar", color: "success", hint: "Sobra confirmada: trabalho já integrado ao Git, clone sem conteúdo exclusivo ou temporário antigo." },
  rebuild: { label: "Recriável", color: "processing", hint: "Dependências, caches e saídas de build ignorados pelo Git; voltam ao instalar, compilar ou testar." },
  decide: { label: "Você decide", color: "warning", hint: "Não afeta o código, mas pode ser evidência, dado local ou algo em uso. Confira antes." },
  keep: { label: "Manter", color: "default", hint: "Tem trabalho sem commit, commits exclusivos, segredos ou arquivos novos. Não pode ser selecionado." },
};
const REC_ORDER: RepoRec[] = ["delete", "rebuild", "decide", "keep"];

const SECTION: Record<RepoSection, string> = {
  worktree: "Worktree do projeto",
  external: "Worktree fora da pasta",
  ignored: "Ignorado pelo Git",
  inside: "Dentro de worktree",
  local: "Não versionado",
  temp: "Pasta Temp",
};

function ItemCell({ it }: { it: RepoItem }) {
  return (
    <div className="cell-2">
      <span className="cell-name mono">{it.rel || it.path}</span>
      <div>
        <Tag variant="filled" color="processing">{it.kindLabel || it.kind}</Tag>
        {it.branch && <Tooltip title="Branch do worktree (continua no repositório)"><Tag>{it.branch}</Tag></Tooltip>}
        {(it.badges || []).map((b) => <Tag key={b} color={b.includes("24 h") || b.includes("nuvem") ? "warning" : undefined}>{b}</Tag>)}
      </div>
      <div className="sub">{it.isDir ? plural(it.files, "arquivo", "arquivos") : it.kind === "files" ? plural(it.files, "arquivo solto", "arquivos soltos") : "arquivo"}</div>
    </div>
  );
}

function RecTag({ rec }: { rec: RepoRec }) {
  const r = REC[rec];
  return <Tooltip title={r.hint}><Tag color={r.color}>{r.label}</Tag></Tooltip>;
}

export function BinCard({ bin, extra }: { bin: RecycleBinInfo; extra: number }) {
  if (!bin.available) return <Alert type="warning" showIcon title={"Sem Lixeira em " + (bin.volume || "esta unidade")} description={bin.note || "Nada pode ser enviado à Lixeira neste volume."} />;
  const free = bin.max > 0 ? Math.max(0, bin.max - bin.used) : 0;
  const full = bin.max > 0 && bin.used + extra > bin.max * 0.97;
  return (
    <div>
      <div className="kpi-label">Lixeira de {bin.volume}</div>
      <div className="kpi-value">{fmtBytes(bin.used)}{bin.max > 0 && <span className="faint" style={{ fontSize: 14, fontWeight: 400 }}> de {fmtBytes(bin.max)}</span>}</div>
      {bin.max > 0 && <Progress percent={Math.min(100, pct(bin.used + extra, bin.max))} success={{ percent: Math.min(100, pct(bin.used, bin.max)) }} showInfo={false} status={full ? "exception" : "normal"} size="small" />}
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {plural(bin.items, "item", "itens")}
        {bin.max > 0 ? " · " + fmtBytes(free) + " livres (" + fmtPct(pct(free, bin.max), 0) + ")" : " · limite desconhecido"}
        {extra > 0 && " · seleção: " + fmtBytes(extra)}
      </Typography.Text>
    </div>
  );
}

export function RepoView() {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [root, setRoot] = useState("");
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<RepoProgress | null>(null);
  const [result, setResult] = useState<RepoAuditResult | null>(null);
  const [recFilter, setRecFilter] = useState<RepoRec | "all">("all");
  const [secFilter, setSecFilter] = useState<RepoSection | null>(null);
  const [sel, setSel] = useState<RepoItem[]>([]);
  const gridApi = useRef<GridApi<RepoItem> | null>(null);
  const idRef = useRef<string | null>(null);
  const filterRef = useRef<{ rec: RepoRec | "all"; sec: RepoSection | null }>({ rec: "all", sec: null });

  useEffect(() => {
    const offP = onEvent<RepoProgress>("repo:progress", (p) => { if (p.scanId === idRef.current) setProgress(p); });
    const offD = onEvent<RepoAuditResult>("repo:done", (r) => {
      if (r.scanId !== idRef.current) return;
      setRunning(false); setResult(r); setSel([]); setRecFilter("all"); setSecFilter(null);
      toast(r.partial ? "Análise interrompida: resultados parciais." : plural((r.items || []).length, "item analisado", "itens analisados") + ".", r.partial ? "info" : "ok");
    });
    return () => { offP(); offD(); };
  }, [toast]);

  useEffect(() => { filterRef.current = { rec: recFilter, sec: secFilter }; gridApi.current?.onFilterChanged(); }, [recFilter, secFilter]);

  const start = useCallback(async (path: string) => {
    setRoot(path);
    if (!path.trim()) { toast("Escolha a pasta principal do repositório (a que tem a pasta .git).", "error"); return; }
    try {
      const id = await api.StartRepoAudit(path);
      idRef.current = id;
      setRunning(true); setProgress(null); setResult(null); setSel([]);
    } catch (e) { showError("Não foi possível analisar o repositório", e); }
  }, [toast, showError]);

  const items = useMemo(() => (result?.items || []).filter((i) => !i.sent), [result]);
  const totals = useMemo(() => {
    const t: Record<RepoRec, { bytes: number; count: number }> = { delete: { bytes: 0, count: 0 }, rebuild: { bytes: 0, count: 0 }, decide: { bytes: 0, count: 0 }, keep: { bytes: 0, count: 0 } };
    items.forEach((i) => { t[i.rec].bytes += i.size; t[i.rec].count++; });
    return t;
  }, [items]);
  const secOptions = useMemo(() => [...new Set(items.map((i) => i.section))].map((s) => ({ value: s, label: SECTION[s] || s })), [items]);
  const workOk = !!result?.workOk && !result?.partial;

  const selectSafe = () => {
    let n = 0, bytes = 0;
    gridApi.current?.forEachNodeAfterFilter((node) => {
      const it = node.data;
      const pick = !!it && it.selectable && (it.rec === "delete" || it.rec === "rebuild");
      node.setSelected(pick);
      if (pick) { n++; bytes += it!.size; }
    });
    toast(n ? plural(n, "item selecionado", "itens selecionados") + " (" + fmtBytes(bytes) + "): só \"Pode apagar\" e \"Recriável\". Os de \"Você decide\" ficam para você marcar." : "Nada marcado como \"Pode apagar\" ou \"Recriável\" com os filtros atuais.");
  };

  const clean = useCallback(async () => {
    if (!result) return;
    const list = sel.filter((i) => i.selectable && !i.sent);
    if (!list.length) return;
    const bytes = list.reduce((s, i) => s + i.size, 0);
    const decide = list.filter((i) => i.rec === "decide").length;
    const wts = list.filter((i) => i.kind === "worktree").length;
    const bin = result.bin;
    const over = bin.max > 0 && bin.used + bytes > bin.max * 0.97;
    const label = "Mandar " + plural(list.length, "item", "itens") + " para a Lixeira (" + fmtBytes(bytes) + ")";
    const ok = await confirm({
      title: "Confirmar envio à Lixeira", okText: label, danger: true, width: 800,
      content: (
        <>
          <p>Os itens abaixo vão para a <b>Lixeira do Windows</b> (nada é apagado definitivamente). Arquivos versionados, branches e o histórico do Git não são tocados.</p>
          {wts > 0 && <Alert type="info" showIcon style={{ marginBottom: 8 }} title={plural(wts, "worktree será enviado", "worktrees serão enviados") + " à Lixeira. Depois, o Raio-X limpa o registro deles no Git (git worktree prune); as branches continuam no repositório."} />}
          {decide > 0 && <Alert type="warning" showIcon style={{ marginBottom: 8 }} title={plural(decide, "item marcado como \"Você decide\"", "itens marcados como \"Você decide\"") + " na seleção. Confira se não são evidências ou dados que você ainda usa."} />}
          {over && <Alert type="warning" showIcon style={{ marginBottom: 8 }} title="A Lixeira está quase cheia"
            description={<>A seleção ({fmtBytes(bytes)}) passa do limite da Lixeira ({fmtBytes(bin.used)} de {fmtBytes(bin.max)} em uso). Quando o limite estoura, o Windows apaga em definitivo os itens mais antigos da Lixeira. Para evitar isso, o Raio-X envia só o que couber e deixa o restante como <b>pendente</b>; esvazie a Lixeira e envie o restante depois.</>} />}
          <div className="result-list">{list.slice(0, 200).map((i) => <div key={i.id}><b>{fmtBytes(i.size)}</b> · <span className="mono">{i.path}</span></div>)}{list.length > 200 && <div>… e mais {list.length - 200}</div>}</div>
          <Alert type="info" showIcon title="Cada item é conferido de novo logo antes do envio. Se mudou desde a análise (worktree com alteração nova, pasta trocada por link), ele é preservado e o motivo aparece no resumo." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Enviando à Lixeira", "Revalidando e enviando " + plural(list.length, "item", "itens") + "…");
    let res;
    try { res = await api.CleanRepoItems(result.scanId, list.map((i) => i.id)); } catch (e) { busy.close(); showError("A limpeza não foi executada", e); return; }
    busy.close();
    const sent = new Set((res.sent || []).map((s) => s.path.toLowerCase()));
    setResult({ ...result, bin: res.bin, prunable: res.pruned ? 0 : result.prunable, items: (result.items || []).map((i) => (sent.has(i.path.toLowerCase()) ? { ...i, sent: true } : i)) });
    setSel([]);
    const preserved = res.preserved || [], pending = res.pending || [];
    info({
      title: "Limpeza concluída", width: 780,
      extra: <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin().catch((e) => toast(errMsg(e), "error"))}>Abrir Lixeira</Button>,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Encaminhado à Lixeira", value: fmtBytes(res.sentBytes), sub: plural((res.sent || []).length, "item", "itens"), big: true },
            { label: "Preservados", value: nf.format(preserved.length) },
            { label: "Pendentes (Lixeira cheia)", value: nf.format(pending.length), sub: pending.length ? fmtBytes(pending.reduce((s, x) => s + x.size, 0)) : undefined },
          ]} />
          {res.pruneNote && <Alert type={res.pruned ? "success" : "warning"} showIcon style={{ marginTop: 12 }} title={res.pruneNote} />}
          {preserved.length > 0 && <><Typography.Title level={5}>Preservados e motivos</Typography.Title><div className="result-list">{preserved.map((x) => <div key={x.path}><span className="mono">{x.path}</span><div className="small warn-text">{x.reason}</div></div>)}</div></>}
          {pending.length > 0 && <><Typography.Title level={5}>Pendentes</Typography.Title><div className="result-list">{pending.map((x) => <div key={x.path}><b>{fmtBytes(x.size)}</b> · <span className="mono">{x.path}</span><div className="small muted">{x.reason}</div></div>)}</div></>}
          <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>O espaço fica disponível depois que você esvaziar a Lixeira. Para restaurar, abra a Lixeira, clique com o botão direito no item e escolha <b>Restaurar</b>.</>} />
        </>
      ),
    });
  }, [result, sel, confirm, busy, showError, info, toast]);

  const cols = useMemo<ColDef<RepoItem>[]>(() => [
    { headerName: "Item", field: "rel", flex: 2, minWidth: 260, autoHeight: true, cellRenderer: (p: { data: RepoItem }) => <ItemCell it={p.data} /> },
    { headerName: "Onde", field: "section", width: 160, valueFormatter: (p) => SECTION[p.value as RepoSection] || p.value, cellClass: "muted" },
    { headerName: "Tamanho", field: "size", width: 110, sort: "desc", sortingOrder: ["desc", "asc"], type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value), cellStyle: { fontWeight: 600 } },
    { headerName: "Alterado", field: "lastMod", width: 130, sortingOrder: ["desc", "asc"], cellRenderer: (p: { data: RepoItem }) => (p.data.lastMod ? <div className="cell-2"><b>{relDays(p.data.lastMod)}</b><div className="sub">{fmtDate(p.data.lastMod)}</div></div> : <span className="faint">—</span>) },
    { headerName: "Recomendação", field: "rec", width: 140, comparator: (a: RepoRec, b: RepoRec) => REC_ORDER.indexOf(a) - REC_ORDER.indexOf(b), cellRenderer: (p: { data: RepoItem }) => <RecTag rec={p.data.rec} /> },
    { headerName: "Motivo", field: "reason", flex: 2, minWidth: 240, wrapText: true, autoHeight: true, sortable: false, cellClass: "cell-2" },
    { headerName: "", colId: "act", width: 90, sortable: false, cellRenderer: (p: { data: RepoItem }) => <PathActions path={p.data.path} kind={p.data.isDir ? "dir" : p.data.kind === "files" ? "copy" : "file"} /> },
  ], []);

  const selBytes = sel.reduce((s, i) => s + i.size, 0);
  const recoverable = totals.delete.bytes + totals.rebuild.bytes;

  return (
    <>
      <PageHeader view="repo" />
      <Section title="Repositório" sub="Escolha a pasta principal de um projeto com Git. O Raio-X lê o Git (só comandos de leitura) e mede worktrees, pastas ignoradas, clones temporários e sobras na pasta Temp com o nome do projeto.">
        <PathPicker value={root} onChange={setRoot} placeholder="D:\Projetos\meu-app" actionLabel="Analisar repositório" onAction={start} disabled={running} />
      </Section>

      {running && (() => {
        const g = progress || ({ phase: "Lendo o Git", current: root, items: 0, measured: 0, bytes: 0 } as RepoProgress);
        return (
          <Section title={g.phase} sub="Somente leitura. Links e junctions não são seguidos."
            extra={<Button danger icon={<StopOutlined />} onClick={() => { api.CancelRepoAudit(); toast("Cancelando a análise…"); }}>Cancelar</Button>}>
            <Progress percent={g.items ? Math.round(pct(g.measured, g.items)) : 100} status="active" showInfo={!!g.items} />
            <div className="current-path" style={{ margin: "10px 0 16px" }}>{g.current}</div>
            <Kpis card={false} items={[
              { label: "Itens encontrados", value: nf.format(g.items) },
              { label: "Itens medidos", value: nf.format(g.measured) },
              { label: "Volume medido", value: fmtBytes(g.bytes) },
            ]} />
          </Section>
        );
      })()}

      {!running && !result && <Section><EmptyState text={<>Escolha a pasta de um repositório (por exemplo <span className="mono">D:\Projetos\meu-app</span>) para encontrar worktrees já integrados, clones descartáveis, builds e temporários que sobraram.</>} /></Section>}

      {!running && result && (
        <>
          {result.partial && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Resultado parcial" description="A análise foi interrompida; a limpeza fica bloqueada até uma análise completa." />}
          {!result.workOk && <Alert type="error" showIcon icon={<LockOutlined />} style={{ marginBottom: 16 }} title="Limpeza bloqueada para esta pasta" description={<>{result.workReason} O diagnóstico abaixo continua disponível.</>} />}
          {result.gitNote && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Git não encontrado" description={result.gitNote} />}
          {(result.warnings || []).map((w) => <Alert key={w} type="info" showIcon style={{ marginBottom: 12 }} title={w} />)}

          <Row gutter={16}>
            <Col xs={24} xl={16}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <Kpis card={false} items={[
                  { label: "Pode ir para a Lixeira", value: fmtBytes(recoverable), sub: "Pode apagar + Recriável", big: true },
                  ...REC_ORDER.map((r) => ({ label: <><RecTag rec={r} /></>, value: fmtBytes(totals[r].bytes), sub: plural(totals[r].count, "item", "itens") })),
                ]} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "16px 0 0" }}>
                  <InfoCircleOutlined /> {result.branch && <>Branch atual: <b className="mono">{result.branch}</b>. </>}
                  {(result.refs || []).length > 0 && <>A integração é conferida contra <span className="mono">{result.refs!.join(", ")}</span> e as branches remotas. </>}
                  Análise em {(result.durationMs / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} s.
                </Typography.Paragraph>
              </Card>
            </Col>
            <Col xs={24} xl={8}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <BinCard bin={result.bin} extra={selBytes} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "12px 0 0" }}>
                  <WarningOutlined /> Se a Lixeira passar do limite, o Windows apaga em definitivo os itens mais antigos dela. O Raio-X para antes disso e deixa o resto como pendente.
                </Typography.Paragraph>
              </Card>
            </Col>
          </Row>

          <Section title="O que sobrou no repositório" sub="Nada vem marcado por padrão. Itens com &quot;Manter&quot; aparecem só para conferência e não podem ser selecionados.">
            <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
              <Segmented<RepoRec | "all"> value={recFilter} onChange={setRecFilter} options={[
                { value: "all", label: "Todos (" + nf.format(items.length) + ")" },
                ...REC_ORDER.map((r) => ({ value: r, label: REC[r].label + " (" + nf.format(totals[r].count) + ")" })),
              ]} />
              <Select allowClear placeholder="Todos os lugares" value={secFilter} onChange={(v) => setSecFilter(v ?? null)} options={secOptions} style={{ width: 210 }} />
              <Button icon={<SafetyOutlined />} disabled={!workOk} onClick={selectSafe}>Selecionar o que é seguro</Button>
              <Button type="text" onClick={() => gridApi.current?.deselectAll()}>Limpar seleção</Button>
            </Flex>
            {!items.length ? <EmptyState icon={<CheckCircleOutlined />} text="Nenhuma sobra encontrada neste repositório." /> : (
              <Grid<RepoItem> rowData={items} columnDefs={cols} getRowId={(p) => p.data.id} height={620} onApi={(a) => { gridApi.current = a; }}
                rowSelection={{ mode: "multiRow", checkboxes: true, headerCheckbox: true, selectAll: "filtered", isRowSelectable: (n) => workOk && !!n.data?.selectable }}
                isExternalFilterPresent={() => filterRef.current.rec !== "all" || !!filterRef.current.sec}
                doesExternalFilterPass={(n) => (filterRef.current.rec === "all" || n.data?.rec === filterRef.current.rec) && (!filterRef.current.sec || n.data?.section === filterRef.current.sec)}
                onSelectionChanged={(e) => setSel(e.api.getSelectedRows())} />
            )}
          </Section>

          <ActionBar note={<><InfoCircleOutlined /> Cada item é revalidado antes do envio. Worktrees enviados têm o registro limpo no Git; as branches continuam.</>}>
            <Button danger type="primary" size="large" icon={<DeleteOutlined />} disabled={!sel.length || !workOk || !result.bin.available} onClick={clean}>
              {sel.length ? "Mandar " + plural(sel.length, "item", "itens") + " para a Lixeira (" + fmtBytes(selBytes) + ")" : "Selecione itens para mandar à Lixeira"}
            </Button>
          </ActionBar>
        </>
      )}
      {busy.node}
    </>
  );
}
