import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Card, Checkbox, Col, Collapse, Flex, Progress, Row, Select, Tag, Tooltip, Typography } from "antd";
import { ClockCircleOutlined, DeleteOutlined, ExportOutlined, FolderOutlined, InfoCircleOutlined, LockOutlined, StopOutlined, WarningOutlined } from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, onEvent, type Artifact, type ArtifactKind, type ProjectProgress, type ProjectResult } from "../api";
import { PageHeader } from "../Shell";
import { ActionBar, EmptyState, Kpis, PathActions, PathPicker, Section } from "../components/common";
import { Grid } from "../components/Grid";
import { SizeBars, type BarDatum } from "../components/Charts";
import { errMsg, fmtBytes, fmtDate, nf, plural } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";

const KIND_GROUPS: [string, string, string][] = [
  ["build", "Dependências e builds", "Recriadas ao instalar dependências ou compilar."],
  ["cache", "Caches de ferramentas", "Recriados automaticamente pelas ferramentas."],
  ["temp", "Temporários", "Só entram na limpeza dentro de um projeto reconhecido, sem código-fonte, documentos ou arquivos versionados."],
  ["ide", "Configurações de IDE", "Recriadas ao abrir o projeto, mas configurações locais (execuções, layout) se perdem. Ficam fora da seleção automática de 90 dias."],
];

function AgeCell({ a }: { a: Artifact }) {
  if (a.recent) return <div className="cell-2"><Tooltip title={`Alterado há ${a.ageDays} dia(s)`}><Tag color="success" icon={<ClockCircleOutlined />}>Em uso recente</Tag></Tooltip><div className="sub">{plural(a.ageDays, "dia", "dias")}</div></div>;
  if (!a.ageKnown) return <Tooltip title={a.ageNote}><Tag color="warning" icon={<WarningOutlined />}>Idade indeterminada</Tag></Tooltip>;
  return <div className="cell-2"><b>{plural(a.ageDays, "dia", "dias")}</b><div className="sub">desde {fmtDate(a.lastMod)}</div></div>;
}
const ageValue = (a: Artifact | undefined) => (!a ? -1 : a.ageKnown ? a.ageDays : -1);

function ArtifactCell({ a }: { a: Artifact }) {
  return (
    <div className="cell-2">
      <Tooltip title={a.label}><Tag variant="filled" color="processing" style={{ fontFamily: "var(--mono)" }}>{a.kind}</Tag></Tooltip>
      {a.group === "temp" && <Tag color="warning">temporária</Tag>}
      {a.group === "ide" && <Tooltip title="Configurações locais do IDE se perdem"><Tag color="warning">IDE</Tag></Tooltip>}
      {a.rel !== a.kind && <div className="sub mono">{a.rel}</div>}
      <div className="sub">{plural(a.files, "arquivo", "arquivos")}</div>
    </div>
  );
}

export function ProjectsView() {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [kinds, setKinds] = useState<ArtifactKind[] | null>(null);
  const [enabled, setEnabled] = useState<Set<string>>(new Set());
  const [root, setRoot] = useState("");
  const [scanId, setScanId] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<ProjectProgress | null>(null);
  const [result, setResult] = useState<ProjectResult | null>(null);
  const [kindFilter, setKindFilter] = useState<string | null>(null);
  const [sel, setSel] = useState<Artifact[]>([]);
  const gridApi = useRef<GridApi<Artifact> | null>(null);
  const idRef = useRef<string | null>(null);
  const kindRef = useRef<string | null>(null);

  useEffect(() => {
    (async () => {
      try {
        const ks = (await api.GetArtifactKinds()) || [];
        setKinds(ks);
        let saved: { enabled?: string[]; seen?: string[] } | null = null;
        try { saved = JSON.parse(localStorage.getItem("raiox.kinds") || "null"); } catch { saved = null; }
        if (saved && Array.isArray(saved.enabled)) {
          // tipos que não existiam quando a escolha foi salva entram com o padrão
          const seen = new Set(saved.seen || []);
          setEnabled(new Set(ks.filter((k) => (seen.has(k.name) ? saved!.enabled!.includes(k.name) : k.default)).map((k) => k.name)));
        } else setEnabled(new Set(ks.filter((k) => k.default).map((k) => k.name)));
      } catch { setKinds([]); }
    })();
  }, []);
  const saveKinds = (next: Set<string>) => {
    setEnabled(next);
    try { localStorage.setItem("raiox.kinds", JSON.stringify({ enabled: [...next], seen: (kinds || []).map((k) => k.name) })); } catch { /* ignora */ }
  };

  useEffect(() => {
    const offP = onEvent<ProjectProgress>("proj:progress", (p) => { if (p.scanId === idRef.current) setProgress(p); });
    const offD = onEvent<ProjectResult>("proj:done", (r) => {
      if (r.scanId !== idRef.current) return;
      setRunning(false); setResult(r); setSel([]); setKindFilter(null);
      toast(r.partial ? "Busca interrompida: resultados parciais." : plural((r.artifacts || []).length, "pasta recriável encontrada", "pastas recriáveis encontradas") + ".", r.partial ? "info" : "ok");
    });
    return () => { offP(); offD(); };
  }, [toast]);

  useEffect(() => { kindRef.current = kindFilter; gridApi.current?.onFilterChanged(); }, [kindFilter]);

  const start = useCallback(async (path: string) => {
    setRoot(path);
    if (!path.trim()) { toast("Escolha a pasta onde ficam seus projetos.", "error"); return; }
    if (!enabled.size) { toast("Marque pelo menos um tipo de pasta para procurar.", "error"); return; }
    try {
      const id = await api.StartProjectScan(path, [...enabled]);
      idRef.current = id;
      setScanId(id); setRunning(true); setProgress(null); setResult(null); setSel([]);
    } catch (e) { showError("Não foi possível analisar a pasta de projetos", e); }
  }, [enabled, toast, showError]);

  const restrict = useCallback(async (path: string) => {
    if (!scanId) return;
    try {
      const r = await api.RestrictProjects(scanId, path);
      setResult(r); setSel([]); setKindFilter(null);
      toast(path ? "Limpeza limitada a " + r.root + "." : "Mostrando toda a análise de " + r.root + ".", "ok");
    } catch (e) { toast(errMsg(e), "error"); }
  }, [scanId, toast]);

  const all = useMemo(() => (result?.artifacts || []).filter((a) => !a.sent), [result]);
  const eligible = useMemo(() => all.filter((a) => a.eligible), [all]);
  const diag = useMemo(() => all.filter((a) => !a.eligible), [all]);
  const kindOptions = useMemo(() => [...new Set(all.map((a) => a.kind))].sort().map((k) => ({ value: k, label: k })), [all]);
  const workOk = !!result?.workOk;

  const select90 = () => {
    let n = 0;
    gridApi.current?.forEachNodeAfterFilter((node) => {
      const a = node.data;
      const pick = !!a && a.ageKnown && !a.recent && a.ageDays > 90 && a.group !== "ide";
      node.setSelected(pick);
      if (pick) n++;
    });
    toast(n ? plural(n, "pasta selecionada", "pastas selecionadas") + " (projetos parados há mais de 90 dias; recentes, de idade indeterminada e configurações de IDE ficaram de fora)." : "Nenhum projeto parado há mais de 90 dias com idade confirmada.");
  };

  const clean = useCallback(async () => {
    if (!result) return;
    const items = sel.filter((a) => a.eligible && !a.sent);
    if (!items.length) return;
    const bytes = items.reduce((s, a) => s + a.size, 0);
    const recent = items.filter((a) => a.recent).length;
    const label = "Mandar " + plural(items.length, "pasta", "pastas") + " para a Lixeira (" + fmtBytes(bytes) + " estimados)";
    const ok = await confirm({
      title: "Confirmar envio à Lixeira", okText: label, danger: true, width: 780,
      content: (
        <>
          <p>As pastas abaixo serão enviadas à <b>Lixeira do Windows</b> (não são apagadas definitivamente). O código-fonte e os arquivos versionados dos projetos não são tocados.</p>
          {recent > 0 && <Alert type="warning" showIcon title={plural(recent, "pasta pertence", "pastas pertencem") + " a projetos em uso recente."} />}
          <div className="result-list">{items.slice(0, 200).map((a) => <div key={a.id}><b>{fmtBytes(a.size)}</b> · <span className="mono">{a.path}</span></div>)}{items.length > 200 && <div>… e mais {items.length - 200}</div>}</div>
          <Alert type="info" showIcon title="O espaço fica disponível depois que você esvaziar a Lixeira. Se o volume não oferecer Lixeira, ou se a pasta mudou desde a análise, ela é preservada e o motivo aparece no resumo." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Enviando à Lixeira", "Revalidando e enviando " + plural(items.length, "pasta", "pastas") + "…");
    let res;
    try { res = await api.CleanArtifacts(result.scanId, items.map((a) => a.id)); } catch (e) { busy.close(); showError("A limpeza não foi executada", e); return; }
    busy.close();
    const sent = new Set((res.sent || []).map((s) => s.path.toLowerCase()));
    setResult({ ...result, artifacts: (result.artifacts || []).map((a) => (sent.has(a.path.toLowerCase()) ? { ...a, sent: true } : a)) });
    setSel([]);
    info({
      title: "Limpeza concluída", width: 760,
      extra: <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin().catch((e) => toast(errMsg(e), "error"))}>Abrir Lixeira</Button>,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Encaminhado à Lixeira", value: fmtBytes(res.sentBytes), sub: plural((res.sent || []).length, "pasta", "pastas"), big: true },
            { label: "Itens preservados", value: nf.format((res.preserved || []).length) },
          ]} />
          {(res.preserved || []).length > 0 && <><Typography.Title level={5}>Preservados e motivos</Typography.Title><div className="result-list">{res.preserved!.map((x) => <div key={x.path}><span className="mono">{x.path}</span><div className="small warn-text">{x.reason}</div></div>)}</div></>}
          <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>O espaço fica disponível depois que você esvaziar a Lixeira. Para restaurar uma pasta, abra a Lixeira, clique com o botão direito nela e escolha <b>Restaurar</b>.</>} />
        </>
      ),
    });
  }, [result, sel, confirm, busy, showError, info, toast]);

  const eligibleCols = useMemo<ColDef<Artifact>[]>(() => [
    { headerName: "Projeto", field: "project", flex: 1.6, minWidth: 180, autoHeight: true, cellRenderer: (p: { data: Artifact }) => <div className="cell-2"><span className="cell-name">{p.data.project}</span><div className="sub mono">{p.data.projectPath}</div></div> },
    { headerName: "Pasta encontrada", field: "kind", width: 190, autoHeight: true, cellRenderer: (p: { data: Artifact }) => <ArtifactCell a={p.data} /> },
    { headerName: "Tamanho", field: "size", width: 110, sort: "desc", sortingOrder: ["desc", "asc"], type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value), cellStyle: { fontWeight: 600 } },
    { headerName: "Sem alterações há", colId: "age", width: 150, sortingOrder: ["desc", "asc"], valueGetter: (p) => ageValue(p.data), cellRenderer: (p: { data: Artifact }) => <AgeCell a={p.data} /> },
    { headerName: "Validação", field: "reason", flex: 1.6, minWidth: 180, wrapText: true, autoHeight: true, sortable: false, cellClass: "muted cell-2" },
    {
      headerName: "", colId: "act", width: 90, sortable: false, cellRenderer: (p: { data: Artifact }) => (
        <Flex gap={2} align="center">
          <PathActions path={p.data.path} kind="copy" />
          <Tooltip title="Abrir o projeto no Explorador"><Button type="text" size="small" aria-label="Abrir o projeto no Explorador" icon={<ExportOutlined />} onClick={() => api.OpenFolder(p.data.projectPath).catch((e) => toast(errMsg(e), "error"))} /></Tooltip>
        </Flex>
      ),
    },
  ], [toast]);
  const diagCols = useMemo<ColDef<Artifact>[]>(() => [
    { headerName: "Projeto", field: "project", flex: 1.4, minWidth: 200, autoHeight: true, cellRenderer: (p: { data: Artifact }) => <div className="cell-2"><span className="cell-name">{p.data.project}</span><div className="sub mono">{p.data.projectPath}</div></div> },
    { headerName: "Pasta", field: "kind", width: 200, autoHeight: true, cellRenderer: (p: { data: Artifact }) => <ArtifactCell a={p.data} /> },
    { headerName: "Tamanho", field: "size", width: 120, sort: "desc", type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value) },
    { headerName: "Sem alterações há", colId: "age", width: 170, valueGetter: (p) => ageValue(p.data), cellRenderer: (p: { data: Artifact }) => <AgeCell a={p.data} /> },
    { headerName: "Motivo", field: "reason", flex: 2, minWidth: 240, wrapText: true, autoHeight: true, sortable: false, cellClass: "cell-2" },
    { headerName: "", colId: "act", width: 90, sortable: false, cellRenderer: (p: { data: Artifact }) => <PathActions path={p.data.path} /> },
  ], []);

  const selBytes = sel.reduce((s, a) => s + a.size, 0);
  const recoverable = eligible.reduce((s, a) => s + a.size, 0);
  const top: BarDatum[] = (result?.top || []).map((t) => ({ label: t.name, value: t.recoverable, value2: t.diagnostic, title: t.path, sub: plural(t.count, "pasta", "pastas") }));

  return (
    <>
      <PageHeader view="projects" />
      <Section title="Pasta de projetos" sub="Procura somente os nomes marcados abaixo (nome exato). Cada pasta encontrada passa por uma validação de contexto antes de ser oferecida.">
        {!kinds ? <Card loading variant="borderless" /> : (
          <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
            {KIND_GROUPS.map(([g, title, hint]) => {
              const ks = kinds.filter((k) => k.group === g);
              if (!ks.length) return null;
              const on = ks.filter((k) => enabled.has(k.name)).length;
              return (
                <Col key={g} xs={24} md={12} xxl={6}>
                  <div className="kind-group">
                    <Checkbox checked={on === ks.length} indeterminate={on > 0 && on < ks.length}
                      onChange={(e) => { const n = new Set(enabled); ks.forEach((k) => (e.target.checked ? n.add(k.name) : n.delete(k.name))); saveKinds(n); }}>
                      <b>{title}</b> <span className="faint small">{on}/{ks.length}</span>
                    </Checkbox>
                    <div className="small muted" style={{ margin: "4px 0 8px" }}>{hint}</div>
                    <Flex wrap gap={6}>
                      {ks.map((k) => (
                        <Tooltip key={k.name} title={k.label}>
                          <Tag.CheckableTag checked={enabled.has(k.name)} style={{ fontFamily: "var(--mono)", fontSize: 12, border: "1px solid var(--line)" }}
                            onChange={(c) => { const n = new Set(enabled); if (c) n.add(k.name); else n.delete(k.name); saveKinds(n); }}>{k.name}</Tag.CheckableTag>
                        </Tooltip>
                      ))}
                    </Flex>
                  </div>
                </Col>
              );
            })}
          </Row>
        )}
        <PathPicker value={root} onChange={setRoot} placeholder="D:\Projetos" actionLabel="Procurar pastas recriáveis" onAction={start} disabled={running} />
      </Section>

      {running && (() => {
        const g = progress || { phase: "Procurando pastas", current: root, dirs: 0, found: 0, bytes: 0 } as ProjectProgress;
        return (
          <Section title={g.phase} sub="Somente leitura. Links e junctions são ignorados."
            extra={<Button danger icon={<StopOutlined />} onClick={() => { api.CancelProjectScan(); toast("Cancelando a busca…"); }}>Cancelar</Button>}>
            <Progress percent={100} status="active" showInfo={false} />
            <div className="current-path" style={{ margin: "10px 0 16px" }}>{g.current}</div>
            <Kpis card={false} items={[
              { label: "Pastas lidas", value: nf.format(g.dirs) },
              { label: "Pastas recriáveis", value: nf.format(g.found) },
              { label: "Volume medido", value: fmtBytes(g.bytes) },
            ]} />
          </Section>
        );
      })()}

      {!running && !result && <Section><EmptyState text={<>Escolha a pasta onde ficam seus projetos (por exemplo <span className="mono">D:\Projetos</span>) para encontrar dependências e saídas de build que podem ser recriadas.</>} /></Section>}

      {!running && result && (
        <>
          {result.partial && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Resultado parcial" description="A busca foi interrompida; as idades não puderam ser confirmadas e a limpeza fica bloqueada até uma análise completa." />}
          {!result.workOk ? (
            <Alert type="error" showIcon icon={<LockOutlined />} style={{ marginBottom: 16 }} title="Limpeza bloqueada para esta pasta"
              description={
                <>
                  {result.workReason} O diagnóstico abaixo continua disponível.
                  {(result.suggestions || []).length > 0 && (
                    <div style={{ marginTop: 10 }}>
                      <div className="small" style={{ marginBottom: 6 }}>Para liberar a limpeza sem refazer a busca, escolha uma destas pastas permitidas onde os projetos foram encontrados:</div>
                      <Flex wrap gap={8}>
                        {result.suggestions!.map((s) => (
                          <Tooltip key={s.path} title="Limitar a limpeza a esta pasta">
                            <Button className="suggest-btn" icon={<FolderOutlined />} onClick={() => restrict(s.path)}>
                              <span className="mono">{s.path}</span>
                              <span className="faint small">{s.eligible ? fmtBytes(s.recoverable) + " recuperáveis · " + plural(s.eligible, "pasta elegível", "pastas elegíveis") : "só diagnóstico · " + fmtBytes(s.diagnostic)}</span>
                            </Button>
                          </Tooltip>
                        ))}
                      </Flex>
                    </div>
                  )}
                </>
              } />
          ) : result.narrowed ? (
            <Alert type="info" showIcon icon={<FolderOutlined />} style={{ marginBottom: 16 }}
              title={<>Limpeza limitada a <b className="mono">{result.root}</b> (parte da análise de <span className="mono">{result.scanRoot}</span>). Só aparecem as pastas encontradas aqui dentro.</>}
              action={<Button size="small" onClick={() => restrict("")}>Ver toda a análise</Button>} />
          ) : null}

          <Row gutter={16}>
            <Col xs={24} xl={10}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <Kpis card={false} items={[
                  { label: "Espaço recuperável estimado", value: fmtBytes(recoverable), big: true },
                  { label: "Pastas elegíveis", value: nf.format(eligible.length) },
                  { label: "Somente diagnóstico", value: nf.format(diag.length), sub: fmtBytes(result.diagnostic) },
                ]} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "16px 0 0" }}>
                  <InfoCircleOutlined /> Pastas aninhadas (por exemplo, node_modules dentro de node_modules) são contadas uma única vez, dentro da pasta mais externa. O espaço só fica disponível depois de esvaziar a Lixeira.
                </Typography.Paragraph>
              </Card>
            </Col>
            <Col xs={24} xl={14}>
              <Card style={{ marginBottom: 16 }} title="Os 10 projetos com mais espaço em artefatos">
                {!top.length ? <EmptyState text="Nenhuma pasta recriável encontrada." /> : <SizeBars data={top} first="Recuperável" second="Somente diagnóstico" />}
              </Card>
            </Col>
          </Row>

          <Section title="Pastas que podem ir para a Lixeira" sub="Contexto validado (arquivo de projeto ao lado, sem arquivos versionados no Git, sem código-fonte). Nada vem marcado por padrão.">
            <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
              <Select allowClear placeholder="Todos os tipos de pasta" value={kindFilter} onChange={(v) => setKindFilter(v ?? null)} options={kindOptions} style={{ width: 220 }} />
              <Button icon={<ClockCircleOutlined />} disabled={!workOk} onClick={select90}>Selecionar projetos parados há mais de 90 dias</Button>
              <Button type="text" onClick={() => gridApi.current?.deselectAll()}>Limpar seleção</Button>
              <span style={{ flex: 1 }} />
              <Typography.Text type="secondary">{plural(eligible.length, "pasta elegível", "pastas elegíveis")}</Typography.Text>
            </Flex>
            {!eligible.length ? <EmptyState text="Nenhuma pasta elegível com os filtros atuais." /> : (
              <Grid<Artifact> rowData={eligible} columnDefs={eligibleCols} getRowId={(p) => p.data.id} height={560} onApi={(a) => { gridApi.current = a; }}
                rowSelection={{ mode: "multiRow", checkboxes: true, headerCheckbox: true, selectAll: "filtered", isRowSelectable: () => workOk }}
                isExternalFilterPresent={() => !!kindRef.current} doesExternalFilterPass={(n) => n.data?.kind === kindRef.current}
                onSelectionChanged={(e) => setSel(e.api.getSelectedRows())} />
            )}
          </Section>

          {diag.length > 0 && (
            <Section title="Somente diagnóstico" sub="Encontradas, mas preservadas: uso duvidoso, arquivos versionados, código-fonte ou contexto não confirmado. Não podem ser selecionadas.">
              <Grid<Artifact> rowData={diag} columnDefs={diagCols} getRowId={(p) => p.data.id} height={360} />
            </Section>
          )}
          {(result.denied || []).length > 0 && (
            <Collapse style={{ marginBottom: 16 }} items={[{
              key: "d", label: <span><LockOutlined /> {plural(result.denied!.length, "pasta ficou", "pastas ficaram")} sem leitura por falta de permissão</span>,
              children: <div className="result-list">{result.denied!.slice(0, 500).map((d) => <div key={d} className="mono">{d}</div>)}</div>,
            }]} />
          )}
          <ActionBar note={<><InfoCircleOutlined /> O espaço fica disponível depois que você esvaziar a Lixeira. Cada pasta é revalidada imediatamente antes do envio.</>}>
            <Button danger type="primary" size="large" icon={<DeleteOutlined />} disabled={!sel.length || !workOk} onClick={clean}>
              {sel.length ? "Mandar " + plural(sel.length, "pasta", "pastas") + " para a Lixeira (" + fmtBytes(selBytes) + " estimados)" : "Selecione pastas para mandar à Lixeira"}
            </Button>
          </ActionBar>
        </>
      )}
      {busy.node}
    </>
  );
}
