import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Breadcrumb, Button, Card, Col, Collapse, Flex, Input, Progress, Row, Segmented, Select, Spin, Tag, Typography } from "antd";
import { ArrowDownOutlined, ArrowUpOutlined, BarChartOutlined, ClockCircleOutlined, DatabaseOutlined, FileOutlined, FolderOpenOutlined, FolderOutlined, HistoryOutlined, InfoCircleOutlined, LayoutOutlined, LockOutlined, ReloadOutlined, SearchOutlined, StopOutlined } from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, onEvent, type FileEntry, type GrowthItem, type Level, type ScanGrowth, type ScanProgress, type ScanSummary, type TreeNode } from "../api";
import { PageHeader, useNav } from "../Shell";
import { EmptyState, Kpis, PathActions, PathPicker, Section } from "../components/common";
import { ColumnPicker, Grid } from "../components/Grid";
import { SizeBars, type BarDatum } from "../components/Charts";
import { Treemap } from "../components/Treemap";
import { getScanView, setScanView, type ScanViewMode } from "../lib/prefs";
import { errMsg, fmtBytes, fmtDate, fmtDuration, fmtPct, nf, norm, pct, plural, relDays } from "../lib/format";
import { useUi } from "../lib/ui";

const NO_EXT = "(sem extensão)";

const signed = (n: number) => (n > 0 ? "+" : n < 0 ? "−" : "") + fmtBytes(Math.abs(n));

function GrowthList({ items, up, onOpen }: { items: GrowthItem[]; up: boolean; onOpen: (path: string) => void }) {
  if (!items.length) return <Typography.Text type="secondary" style={{ fontSize: 13 }}>{up ? "Nenhuma pasta cresceu mais de 50 MB." : "Nenhuma pasta diminuiu mais de 50 MB."}</Typography.Text>;
  return (
    <div className="growth-list">
      {items.map((g) => (
        <div key={g.rel} className="growth-row">
          <div className="growth-name">
            {g.gone ? <span className="mono" title={g.path}>{g.rel}</span> : <a className="mono" title={"Explorar " + g.path} onClick={() => onOpen(g.path)}>{g.rel}</a>}
            <div className="sub">
              {g.new ? <Tag variant="filled" style={{ marginInlineEnd: 6 }}>não aparecia antes</Tag> : g.gone ? <Tag variant="filled" style={{ marginInlineEnd: 6 }}>não existe mais</Tag> : null}
              {fmtBytes(g.before)} → {fmtBytes(g.after)}
            </div>
          </div>
          <b className={up ? "warn-text" : "ok-text"}>{up ? <ArrowUpOutlined /> : <ArrowDownOutlined />} {signed(g.delta)}</b>
        </div>
      ))}
    </div>
  );
}

export function ScanView({ active }: { active: boolean }) {
  const { scanReq, startScan, scanPath, setScanPath } = useNav();
  const { toast } = useUi();
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<ScanProgress | null>(null);
  const [summary, setSummary] = useState<ScanSummary | null>(null);
  const [growth, setGrowth] = useState<ScanGrowth | null>(null);
  const [level, setLevel] = useState<Level | null>(null);
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [q, setQ] = useState("");
  const [ext, setExt] = useState<string | null>(null);
  const [mode, setMode] = useState<ScanViewMode>(getScanView);
  const [tree, setTree] = useState<TreeNode | null>(null);
  // saved: o que está na tela é a última análise guardada, não uma feita agora
  const [saved, setSaved] = useState(false);
  const [opening, setOpening] = useState(false);
  const triedSaved = useRef(false);
  const idRef = useRef<string | null>(null);
  const filesApi = useRef<GridApi<FileEntry> | null>(null);

  const openLevel = useCallback(async (path: string) => {
    const id = idRef.current;
    if (!id) return;
    try {
      const [lv, fs] = await Promise.all([api.GetLevel(id, path), api.GetTopFiles(id, path)]);
      setLevel(lv);
      setFiles(fs || []);
      setExt((e) => (e !== null && !(fs || []).some((f) => (f.ext || NO_EXT) === e) ? null : e));
      document.querySelector(".content")?.scrollTo({ top: 0, behavior: "smooth" });
    } catch (e) { toast(errMsg(e), "error"); }
  }, [toast]);

  // nova análise pedida (Unidades, campo de caminho ou "Analisar novamente")
  useEffect(() => {
    if (!scanReq) return;
    idRef.current = scanReq.id;
    setRunning(true); setProgress(null); setSummary(null); setGrowth(null); setLevel(null); setTree(null); setFiles([]); setQ(""); setExt(null);
    setSaved(false); setOpening(false);
  }, [scanReq]);

  // Na primeira vez que a tela aparece sem análise pedida, abre a última
  // análise guardada: o resultado vem na hora, sem ler o disco de novo.
  useEffect(() => {
    if (!active || triedSaved.current || scanReq) return;
    triedSaved.current = true;
    setOpening(true);
    api.OpenLastScan().then(async (s) => {
      if (!s || idRef.current) return; // nada guardado, ou uma análise nova começou enquanto abria
      idRef.current = s.scanId;
      setSummary(s);
      setSaved(true);
      await openLevel(s.root);
    }).catch(() => { /* sem análise guardada: fica a tela inicial */ }).finally(() => setOpening(false));
  }, [active, scanReq, openLevel]);

  useEffect(() => {
    const offP = onEvent<ScanProgress>("scan:progress", (p) => { if (p.scanId === idRef.current) setProgress(p); });
    const offD = onEvent<ScanSummary>("scan:done", async (s) => {
      if (s.scanId !== idRef.current) return;
      setRunning(false);
      setSummary(s);
      api.GetScanGrowth(s.scanId).then((g) => setGrowth(g || null)).catch(() => setGrowth(null));
      await openLevel(s.root);
      toast(s.partial ? "Análise interrompida: os resultados são parciais." : "Análise concluída: " + plural(s.files, "arquivo", "arquivos") + " em " + fmtDuration(s.durationMs) + ".", s.partial ? "info" : "ok");
    });
    return () => { offP(); offD(); };
  }, [openLevel, toast]);

  // o mapa é pedido só quando está à mostra, a cada pasta aberta
  const levelPath = level?.path;
  useEffect(() => {
    const id = idRef.current;
    if (mode !== "map" || !levelPath || !id) return;
    let stale = false;
    setTree(null);
    api.GetTreemap(id, levelPath).then((t) => { if (!stale) setTree(t); }).catch((e) => { if (!stale) toast(errMsg(e), "error"); });
    return () => { stale = true; };
  }, [mode, levelPath, toast]);

  const extOptions = useMemo(() => {
    const m = new Map<string, number>();
    files.forEach((f) => { const k = f.ext || NO_EXT; m.set(k, (m.get(k) || 0) + 1); });
    return [...m.entries()].sort((a, b) => b[1] - a[1]).map(([e, n]) => ({ value: e, label: `${e} (${nf.format(n)})` }));
  }, [files]);

  const rows = useMemo(() => {
    const nq = norm(q);
    return files.filter((f) => (!nq || norm(f.name).includes(nq)) && (ext === null || (f.ext || NO_EXT) === ext));
  }, [files, q, ext]);

  const cols = useMemo<ColDef<FileEntry>[]>(() => [
    { headerName: "Nome", field: "name", flex: 2, minWidth: 220, cellRenderer: (p: { data: FileEntry }) => <span className="cell-name">{p.data.protected && <LockOutlined title={"Pasta crítica do Windows (" + p.data.protected + "): o Raio-X nunca apaga nada ali"} style={{ marginInlineEnd: 6, opacity: 0.7 }} />}{p.data.name}</span>, tooltip: (p) => p.data?.name },
    { headerName: "Tipo", field: "type", width: 170, cellClass: "muted" },
    { headerName: "Tamanho", field: "size", width: 130, sort: "desc", type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value), cellStyle: { fontWeight: 600 } },
    { headerName: "Última alteração", field: "modTime", width: 160, valueFormatter: (p) => fmtDate(p.value, true) },
    { headerName: "Pasta", field: "dir", flex: 2, minWidth: 220, tooltip: (p) => p.data?.dir, cellClass: "mono muted" },
    { headerName: "", colId: "act", width: 96, sortable: false, resizable: false, cellRenderer: (p: { data: FileEntry }) => <PathActions path={p.data.path} kind="file" /> },
  ], []);

  const header = (
    <PageHeader view="scan" actions={summary && !running ? <Button data-hotkey="refresh" icon={<ReloadOutlined />} onClick={() => startScan(summary.root)}>Analisar novamente</Button> : undefined} />
  );

  if (!scanReq && !summary) {
    return (
      <>
        {header}
        <Section>
          {opening
            ? <Flex vertical align="center" gap={12} style={{ padding: 32 }}><Spin size="large" /><Typography.Text type="secondary">Abrindo a última análise guardada…</Typography.Text></Flex>
            : <>
                <EmptyState text={<>Nenhuma análise ainda. Escolha uma unidade em <b>Unidades</b> ou analise uma pasta:</>} />
                <PathPicker value={scanPath} onChange={setScanPath} placeholder="D:\Projetos" actionLabel="Analisar" onAction={(p) => startScan(p)} />
              </>}
        </Section>
      </>
    );
  }

  if (running && scanReq) {
    const p = progress || { current: scanReq.root, files: 0, bytes: 0, dirs: 0, denied: 0, elapsedMs: 0 } as ScanProgress;
    return (
      <>
        {header}
        <Section title={"Analisando " + scanReq.root} sub="Modo de leitura: nenhum arquivo é alterado. Links simbólicos, junctions e pontos de montagem são ignorados."
          extra={<Button danger icon={<StopOutlined />} onClick={() => { api.CancelScan(); toast("Cancelando a análise…"); }}>Cancelar análise</Button>}>
          <Progress percent={100} status="active" showInfo={false} strokeColor={{ from: "#2a78d6", to: "#6da7ec" }} />
          <div className="kpi-label" style={{ marginTop: 12 }}>Pasta atual</div>
          <div className="current-path" title="Pasta sendo lida agora">{p.current}</div>
          <div style={{ marginTop: 16 }}>
            <Kpis card={false} items={[
              { label: "Arquivos examinados", value: nf.format(p.files) },
              { label: "Volume encontrado", value: fmtBytes(p.bytes) },
              { label: "Pastas lidas", value: nf.format(p.dirs) },
              { label: "Sem permissão", value: nf.format(p.denied) },
              { label: "Tempo", value: fmtDuration(p.elapsedMs) },
            ]} />
          </div>
        </Section>
      </>
    );
  }

  if (!summary || !level) return <>{header}<Card loading /></>;

  const children = level.children || [];
  const top = children.slice(0, 10);
  const protectedKids = children.filter((c) => c.protected);
  const rest = children.slice(10);
  const folderBars: BarDatum[] = top.map((c) => ({
    label: c.name, value: c.size, key: c.hasSub || c.files ? c.path : "",
    title: c.path + (c.denied ? " (sem permissão de leitura)" : ""),
    sub: fmtPct(c.percent) + " · " + plural(c.files, "arquivo", "arquivos") + (c.protected ? " · pasta crítica do Windows (protegida)" : ""),
  }));
  const cats = (summary.categories || []).filter((c) => c.bytes > 0);
  const catBars: BarDatum[] = cats.map((c) => ({ label: c.label, value: c.bytes, sub: fmtPct(pct(c.bytes, summary.bytes), 0) + " do total · " + plural(c.files, "arquivo", "arquivos") }));
  const deniedList = (summary.denied || []).concat(summary.errors || []);

  return (
    <>
      {header}
      {saved && (
        <Alert type="info" showIcon icon={<HistoryOutlined />} style={{ marginBottom: 16 }}
          title={<>Análise guardada de {fmtDate(summary.finishedAt, true)} ({relDays(summary.finishedAt)})</>}
          description="O Raio-X abriu o resultado da última análise, sem ler o disco de novo. Os números são os daquele momento: o que mudou depois não aparece."
          action={<Button type="primary" icon={<ReloadOutlined />} onClick={() => startScan(summary.root)}>Atualizar agora</Button>} />
      )}
      {summary.partial && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Resultado parcial" description="A análise foi interrompida antes do fim; tamanhos e listas abaixo consideram só o que foi lido até o cancelamento." />}
      <Kpis items={[
        { icon: <FolderOpenOutlined />, label: "Pasta analisada", value: <span className="kpi-value path">{summary.root}</span> },
        { icon: <DatabaseOutlined />, label: "Volume total", value: fmtBytes(summary.bytes) },
        { icon: <FileOutlined />, label: "Arquivos", value: nf.format(summary.files) },
        { icon: <FolderOutlined />, label: "Pastas", value: nf.format(summary.dirs) },
        { icon: <ClockCircleOutlined />, label: "Duração", value: fmtDuration(summary.durationMs) },
      ]} />
      {growth && (
        <Section title={<><HistoryOutlined /> O que mudou desde a análise de {fmtDate(growth.prevAt, true)}</>}
          sub={<>Total: {fmtBytes(growth.prevBytes)} → {fmtBytes(growth.bytes)} (<b>{signed(growth.bytes - growth.prevBytes)}</b>) · {plural(Math.abs(growth.files - growth.prevFiles), growth.files >= growth.prevFiles ? "arquivo a mais" : "arquivo a menos", growth.files >= growth.prevFiles ? "arquivos a mais" : "arquivos a menos")}. Mostra as pastas que variaram mais de 50 MB; clique numa delas para explorar.</>}>
          <Row gutter={[32, 16]}>
            <Col xs={24} xl={12}>
              <Typography.Title level={5} style={{ marginTop: 0 }}>Cresceram</Typography.Title>
              <GrowthList items={growth.grew || []} up onOpen={openLevel} />
            </Col>
            <Col xs={24} xl={12}>
              <Typography.Title level={5} style={{ marginTop: 0 }}>Diminuíram</Typography.Title>
              <GrowthList items={growth.shrank || []} up={false} onOpen={openLevel} />
            </Col>
          </Row>
        </Section>
      )}
      {summary.deniedTotal > 0 && (
        <Collapse style={{ marginBottom: 16 }} items={[{
          key: "d",
          label: <span><LockOutlined /> {plural(summary.deniedTotal, "pasta ficou", "pastas ficaram")} sem leitura por falta de permissão (ou erro de leitura)</span>,
          children: (
            <>
              <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>O aplicativo usa apenas as permissões da sua sessão do Windows; estas pastas não entram nos totais.</Typography.Paragraph>
              <div className="result-list">{deniedList.map((d) => <div key={d} className="mono">{d}</div>)}{summary.deniedTotal > deniedList.length && <div className="faint">… e outras</div>}</div>
            </>
          ),
        }]} />
      )}
      {summary.linksSkipped > 0 && (
        <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}><InfoCircleOutlined /> {plural(summary.linksSkipped, "link simbólico, junction ou ponto de montagem foi ignorado", "links simbólicos, junctions ou pontos de montagem foram ignorados")} para não contar nada em dobro.</Typography.Paragraph>
      )}

      <Card style={{ marginBottom: 16 }} title={
        <Breadcrumb style={{ padding: "12px 0", fontWeight: 500 }} items={(level.breadcrumbs || []).map((c, i, a) => ({
          title: i === a.length - 1 ? <b>{c.name}</b> : <a onClick={() => openLevel(c.path)}>{c.name}</a>,
        }))} />
      } extra={<PathActions path={level.path} />}>
        <Flex align="center" gap={12} wrap className="scan-mode">
          <Typography.Text strong>Ver as pastas em:</Typography.Text>
          <Segmented<ScanViewMode> size="large" value={mode} onChange={(m) => { setMode(m); setScanView(m); }}
            options={[{ value: "bars", label: "Barras", icon: <BarChartOutlined /> }, { value: "map", label: "Mapa", icon: <LayoutOutlined /> }]} />
          <Typography.Text type="secondary" style={{ fontSize: 13 }}>
            {mode === "map" ? "Barras mostra as 10 maiores pastas e o espaço por tipo de arquivo." : "Mapa mostra todas as pastas de uma vez, em blocos do tamanho do espaço que ocupam."}
          </Typography.Text>
        </Flex>
        {level.protected && (
          <Alert type="info" showIcon icon={<LockOutlined />} style={{ marginBottom: 16 }} title={"Pasta crítica do Windows: " + level.protected}
            description={<>{level.protectedWhy} O Raio-X mostra o tamanho, mas nunca apaga nada aqui, e esse espaço não entra em nenhuma sugestão de limpeza.</>} />
        )}
        {!level.protected && protectedKids.length > 0 && (
          <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
            <LockOutlined /> {protectedKids.length === 1 ? "Pasta crítica do Windows aqui: " : "Pastas críticas do Windows aqui: "}
            {protectedKids.map((c, i) => <span key={c.path}>{i > 0 && ", "}<b>{c.name}</b> ({fmtBytes(c.size)})</span>)}.
            {" "}Elas entram no tamanho, mas o Raio-X nunca apaga nada nelas, e esse espaço não conta como recuperável.
          </Typography.Paragraph>
        )}
        {mode === "map" ? (
          <>
            <Typography.Title level={5} style={{ marginTop: 0 }}>Mapa do espaço ocupado nesta pasta</Typography.Title>
            {!tree ? <Flex justify="center" align="center" style={{ height: 520 }}><Spin /></Flex>
              : !(tree.children || []).length ? <EmptyState text="Esta pasta não tem subpastas." icon={<FolderOutlined style={{ fontSize: 40, opacity: 0.4 }} />} />
              : <Treemap root={tree} onOpen={openLevel} />}
            <div className="chart-click-hint" style={{ marginTop: 8 }}>
              Cada bloco é uma pasta e, quanto maior o bloco, mais espaço ela ocupa. Pastas grandes aparecem abertas, com as de dentro. Clique numa pasta para entrar nela; use o caminho acima para voltar.
            </div>
          </>
        ) : (
        <Row gutter={[32, 24]}>
          <Col xs={24} xl={12}>
            <Typography.Title level={5} style={{ marginTop: 0 }}>As 10 pastas que mais ocupam espaço aqui</Typography.Title>
            {!top.length ? <EmptyState text="Esta pasta não tem subpastas." icon={<FolderOutlined style={{ fontSize: 40, opacity: 0.4 }} />} /> : (
              <>
                <SizeBars data={folderBars} onClick={(d) => d.key && openLevel(d.key)} />
                <div className="chart-click-hint">
                  Clique numa barra para explorar a pasta.{" "}
                  {rest.length > 0 && <>+ {plural(rest.length, "outra pasta", "outras pastas")} somando {fmtBytes(rest.reduce((a, c) => a + c.size, 0))}. </>}
                  {level.ownFiles > 0 && <>{plural(level.ownFiles, "arquivo solto", "arquivos soltos")} nesta pasta: {fmtBytes(level.ownSize)}.</>}
                </div>
              </>
            )}
          </Col>
          <Col xs={24} xl={12}>
            <Typography.Title level={5} style={{ marginTop: 0 }}>Espaço por categoria <Typography.Text type="secondary" style={{ fontSize: 12, fontWeight: 400 }}>(análise completa)</Typography.Text></Typography.Title>
            {catBars.length ? <SizeBars data={catBars} /> : <EmptyState text="Nenhum arquivo encontrado." />}
          </Col>
        </Row>
        )}
      </Card>

      <Section title="Maiores arquivos" sub={<>Os {nf.format(files.length)} maiores arquivos dentro de <span className="mono">{level.path}</span> (a análise guarda os 5.000 maiores).</>}>
        <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
          <Input data-hotkey="search" prefix={<SearchOutlined />} placeholder="Pesquisar pelo nome" allowClear value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 300 }} />
          <Select allowClear placeholder="Todas as extensões" value={ext} onChange={(v) => setExt(v ?? null)} options={extOptions} style={{ width: 220 }} showSearch />
          <span style={{ flex: 1 }} />
          <Typography.Text type="secondary">{plural(rows.length, "arquivo", "arquivos")}</Typography.Text>
          <ColumnPicker api={() => filesApi.current} stateKey="scanFiles" />
        </Flex>
        <Grid<FileEntry> rowData={rows} columnDefs={cols} getRowId={(p) => p.data.path} height={560} onApi={(a) => { filesApi.current = a; }} stateKey="scanFiles" />
      </Section>
    </>
  );
}
