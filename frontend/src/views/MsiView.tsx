import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Alert, Button, Col, Descriptions, Drawer, Dropdown, Flex, Input, Progress, Row, Segmented, Select, Space, Tag, Tooltip, Typography } from "antd";
import {
  ArrowLeftOutlined, CheckCircleFilled, CloseCircleFilled, CopyOutlined, DisconnectOutlined, DownOutlined, ExportOutlined, EyeOutlined, FileExcelOutlined, FileTextOutlined,
  InfoCircleOutlined, LinkOutlined, LockOutlined, MinusCircleOutlined, QuestionCircleOutlined, ReadOutlined, ReloadOutlined, SafetyCertificateOutlined, SearchOutlined, StopOutlined,
  WarningFilled, WarningOutlined, DatabaseOutlined,
} from "@ant-design/icons";
import type { ColDef, GridApi } from "ag-grid-community";
import { api, onEvent, type MsiAuditResult, type MsiEntry, type MsiProgress, type MsiRef, type MsiSourceStatus } from "../api";
import { PageHeader, useNav } from "../Shell";
import { EmptyState, Kpis, Section } from "../components/common";
import { ColumnPicker, Grid } from "../components/Grid";
import { SizeBars, type BarDatum } from "../components/Charts";
import { errMsg, fmtBytes, fmtDate, nf, norm, plural } from "../lib/format";
import { useUi } from "../lib/ui";

type Cls = "linked" | "protected" | "orphan" | "unknown" | "conflict" | "missing";

// Cada classificação leva sempre ícone e nome, nunca só a cor.
const CLASS: Record<Cls, { label: string; color: string; icon: ReactNode; hint: string }> = {
  linked: { label: "Vinculado", color: "success", icon: <LinkOutlined />, hint: "O Windows Installer registra este arquivo para um programa instalado. Ele é usado para reparar, atualizar ou desinstalar esse programa." },
  protected: { label: "Protegido", color: "blue", icon: <LockOutlined />, hint: "Faz parte da estrutura do próprio Windows Installer. Nunca deve ser apagado." },
  orphan: { label: "Possível órfão", color: "warning", icon: <QuestionCircleOutlined />, hint: "Todas as fontes foram lidas por completo e nenhuma registra este item. Isso não quer dizer que seja seguro apagar." },
  unknown: { label: "Indeterminado", color: "default", icon: <MinusCircleOutlined />, hint: "Não deu para concluir se este item tem ou não vínculo com um programa." },
  conflict: { label: "Inconsistente", color: "error", icon: <WarningOutlined />, hint: "As fontes consultadas discordam sobre este item." },
  missing: { label: "Referência ausente", color: "volcano", icon: <DisconnectOutlined />, hint: "O Windows Installer registra um arquivo que não existe mais na pasta." },
};
const CLASS_ORDER: Cls[] = ["linked", "protected", "orphan", "unknown", "conflict", "missing"];
const classOf = (c: string) => CLASS[c as Cls] || CLASS.unknown;

const KIND: Record<string, string> = {
  msi: "Pacote de instalação (.msi)", msp: "Pacote de atualização (.msp)", mst: "Transformação (.mst)", patchcache: "Cache de atualizações ($PatchCache$)",
  guiddir: "Pasta com código de produto", dir: "Pasta", file: "Outro arquivo", link: "Link ou junction (não foi seguido)",
};
const CONTEXT: Record<string, string> = {
  machine: "Instalado para todos os usuários (por computador)", "user-managed": "Instalado para um usuário (gerenciado)", "user-unmanaged": "Instalado para um usuário (não gerenciado)", user: "Instalado para um usuário",
};
const PATCH_STATE: Record<string, string> = { applied: "aplicada", superseded: "substituída por uma mais nova", obsoleted: "obsoleta", registered: "registrada" };
const PHASE: Record<string, string> = {
  inventory: "Lendo o inventário do Windows Installer (programas e atualizações)", scan: "Lendo a pasta do cache", classify: "Cruzando os arquivos com o inventário", done: "Concluído",
};

const MB = 1024 * 1024;
const SIZES = [
  { value: MB, label: "1 MB ou mais" },
  { value: 10 * MB, label: "10 MB ou mais" },
  { value: 100 * MB, label: "100 MB ou mais" },
  { value: 1024 * MB, label: "1 GB ou mais" },
];

const DOCS = [
  { key: "cache", label: "O que fazer quando faltam arquivos do cache do Windows Installer", url: "https://learn.microsoft.com/pt-br/troubleshoot/windows-client/application-management/missing-windows-installer-cache" },
  { key: "inventory", label: "Como o Windows Installer lista programas e atualizações (em inglês)", url: "https://learn.microsoft.com/en-us/windows/win32/msi/inventory-products-and-patches-" },
  { key: "functions", label: "Referência das funções do Windows Installer (em inglês)", url: "https://learn.microsoft.com/en-us/windows/win32/msi/installer-function-reference" },
];

/** Filtro "sem produto relacionado" na visão por produto. */
const NO_PRODUCT = "(sem produto relacionado)";

interface ProductRow { key: string; name: string; publisher: string; version: string; items: number; files: number; bytes: number; missing: number }

function ClassTag({ cls, label, reason }: { cls: string; label?: string; reason?: string }) {
  const c = classOf(cls);
  return <Tooltip title={reason || c.hint}><Tag color={c.color} icon={c.icon} style={{ marginInlineEnd: 0 }}>{label || c.label}</Tag></Tooltip>;
}

function SourceLine({ s }: { s: MsiSourceStatus }) {
  const state = !s.ok ? "fail" : s.partial ? "partial" : "ok";
  const icon = state === "ok" ? <CheckCircleFilled className="ok-text" /> : state === "partial" ? <WarningFilled className="warn-text" /> : <CloseCircleFilled className="warn-text" />;
  const text = state === "ok" ? "lida por completo" : state === "partial" ? "lida em parte" : "não pôde ser lida";
  return (
    <div style={{ display: "flex", gap: 10, padding: "8px 0" }}>
      <span style={{ fontSize: 16, lineHeight: "22px" }}>{icon}</span>
      <div style={{ flex: 1, minWidth: 0 }}>
        <b>{s.name}</b> <span className="muted">· {text} · {plural(s.count, "registro", "registros")}{s.allUsers ? " · inclui os outros usuários" : ""}</span>
        {s.error && <div className="small warn-text">{s.error}</div>}
        {(s.notes || []).map((n, i) => <div key={i} className="small muted">{n}</div>)}
      </div>
    </div>
  );
}

function RefLine({ r }: { r: MsiRef }) {
  return (
    <div style={{ padding: "8px 0" }}>
      <b>{r.name || r.code}</b>{r.version && <span className="muted"> · versão {r.version}</span>}{r.publisher && <span className="muted"> · {r.publisher}</span>}
      <div className="small muted">Código do produto: <span className="mono">{r.code}</span></div>
      {r.patch && <div className="small muted">Atualização: <span className="mono">{r.patch}</span>{r.state && <> ({PATCH_STATE[r.state] || r.state})</>}</div>}
      <div className="small muted">{CONTEXT[r.context] || r.context}{r.userSid && <> · usuário <span className="mono">{r.userSid}</span></>}</div>
    </div>
  );
}

export function MsiView() {
  const { toast, showError } = useUi();
  const { go } = useNav();
  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<MsiProgress | null>(null);
  const [result, setResult] = useState<MsiAuditResult | null>(null);
  const [q, setQ] = useState("");
  const [cls, setCls] = useState<string | null>(null);
  const [ext, setExt] = useState<string | null>(null);
  const [publisher, setPublisher] = useState<string | null>(null);
  const [minSize, setMinSize] = useState<number | null>(null);
  const [product, setProduct] = useState<string | null>(null);
  const [mode, setMode] = useState<"items" | "products">("items");
  const [detail, setDetail] = useState<MsiEntry | null>(null);
  const gridApi = useRef<GridApi<MsiEntry> | null>(null);
  const idRef = useRef<string | null>(null);
  const filterRef = useRef({ q: "", cls: null as string | null, ext: null as string | null, publisher: null as string | null, minSize: 0, product: null as string | null });

  useEffect(() => {
    const offP = onEvent<MsiProgress>("msi:progress", (p) => { if (p.scanId === idRef.current) setProgress(p); });
    const offD = onEvent<string>("msi:done", async (id) => {
      if (id !== idRef.current) return;
      try {
        const r = await api.GetMsiAuditResult(id);
        setResult(r);
        setCls(null); setExt(null); setPublisher(null); setMinSize(null); setProduct(null); setQ(""); setDetail(null);
        if (r.cancelled) toast("Análise cancelada: o resultado ficou incompleto.", "info");
        else toast(plural(r.totals.items, "item analisado", "itens analisados") + " (" + fmtBytes(r.totals.bytes) + ").", "ok");
      } catch (e) { showError("Não foi possível ler o resultado", e); }
      setRunning(false);
    });
    return () => { offP(); offD(); };
  }, [toast, showError]);

  useEffect(() => {
    filterRef.current = { q: norm(q), cls, ext, publisher, minSize: minSize || 0, product };
    gridApi.current?.onFilterChanged();
  }, [q, cls, ext, publisher, minSize, product]);

  const start = useCallback(async () => {
    try {
      const p = await api.StartMsiAudit();
      idRef.current = p.scanId;
      setRunning(true); setProgress(p);
    } catch (e) { showError("Não foi possível começar a análise", e); }
  }, [showError]);

  const exportAs = useCallback(async (format: "csv" | "json") => {
    if (!result) return;
    try {
      const path = await api.ExportMsiAudit(result.scanId, format);
      if (path) toast("Relatório salvo em " + path, "ok");
    } catch (e) { showError("O relatório não foi salvo", e); }
  }, [result, toast, showError]);

  const copyPath = useCallback(async (path: string) => {
    try { await api.CopyText(path); toast("Caminho copiado: " + path, "ok"); } catch (e) { toast(errMsg(e), "error"); }
  }, [toast]);
  const reveal = useCallback((path: string) => { api.RevealInExplorer(path).catch((e) => toast(errMsg(e), "error")); }, [toast]);

  const entries = useMemo(() => result?.entries || [], [result]);
  const count = useCallback((pick: (e: MsiEntry) => string) => {
    const m = new Map<string, number>();
    entries.forEach((e) => { const k = pick(e); if (k) m.set(k, (m.get(k) || 0) + 1); });
    return m;
  }, [entries]);
  const classOpts = useMemo(() => { const m = count((e) => e.class); return CLASS_ORDER.filter((c) => m.get(c)).map((c) => ({ value: c as string, label: CLASS[c].label + " (" + nf.format(m.get(c)!) + ")" })); }, [count]);
  const extOpts = useMemo(() => [...count((e) => e.ext).entries()].sort((a, b) => b[1] - a[1]).map(([k, n]) => ({ value: k, label: k + " (" + nf.format(n) + ")" })), [count]);
  const pubOpts = useMemo(() => [...count((e) => e.publisher).entries()].sort((a, b) => a[0].localeCompare(b[0], "pt-BR")).map(([k, n]) => ({ value: k, label: k + " (" + nf.format(n) + ")" })), [count]);

  // Visão por produto: cada item entra uma vez só, no produto principal dele.
  const productRows = useMemo<ProductRow[]>(() => {
    const m = new Map<string, ProductRow>();
    entries.forEach((e) => {
      const key = e.product || NO_PRODUCT;
      const row = m.get(key) || { key, name: key, publisher: e.product ? e.publisher : "", version: e.product ? e.version : "", items: 0, files: 0, bytes: 0, missing: 0 };
      if (e.class === "missing") row.missing++;
      else { row.items++; row.files += e.files; row.bytes += e.size; }
      m.set(key, row);
    });
    return [...m.values()];
  }, [entries]);

  const pickClass = useCallback((d: BarDatum) => { if (d.key) { setCls(d.key); setMode("items"); } }, []);
  const pickExt = useCallback((d: BarDatum) => { if (d.key) { setExt(d.key); setMode("items"); } }, []);
  const pickProduct = useCallback((d: BarDatum) => { if (d.key) { setProduct(d.key); setMode("items"); } }, []);
  const pickFile = useCallback((d: BarDatum) => { const e = entries.find((x) => x.id === d.key); if (e) setDetail(e); }, [entries]);

  const classBars = useMemo<BarDatum[]>(() => (result?.byClass || []).map((s) => ({ key: s.key, label: s.label, value: s.bytes, sub: plural(s.count, "item", "itens") })), [result]);
  const extBars = useMemo<BarDatum[]>(() => (result?.byExt || []).slice(0, 10).map((s) => ({ key: s.key, label: s.label, value: s.bytes, sub: plural(s.count, "item", "itens") })), [result]);
  const fileBars = useMemo<BarDatum[]>(() => (result?.topFiles || []).slice(0, 10).map((e) => ({ key: e.id, label: e.name, value: e.size, title: e.name, sub: (e.product || "sem produto relacionado") + " · " + classOf(e.class).label })), [result]);
  const prodBars = useMemo<BarDatum[]>(() => (result?.products || []).slice(0, 10).map((p) => ({ key: p.name, label: p.name, value: p.bytes, title: p.name, sub: (p.publisher ? p.publisher + " · " : "") + plural(p.files, "arquivo", "arquivos") })), [result]);

  const cols = useMemo<ColDef<MsiEntry>[]>(() => [
    { headerName: "Classificação", field: "class", width: 180, comparator: (a: Cls, b: Cls) => CLASS_ORDER.indexOf(a) - CLASS_ORDER.indexOf(b), cellRenderer: (p: { data: MsiEntry }) => <ClassTag cls={p.data.class} label={p.data.label} reason={p.data.reason} /> },
    { headerName: "Nome", field: "name", flex: 2, minWidth: 220, cellClass: "mono", tooltip: (p) => p.data?.name },
    { headerName: "Extensão", field: "ext", width: 110 },
    { headerName: "Tamanho", field: "size", width: 120, sort: "desc", sortingOrder: ["desc", "asc"], type: "rightAligned", valueFormatter: (p) => (p.data?.class === "missing" ? "—" : fmtBytes(p.value)), cellStyle: { fontWeight: 600 } },
    { headerName: "Produto", field: "product", flex: 2, minWidth: 200, valueFormatter: (p) => (p.value ? p.value + ((p.data?.products || []).length > 1 ? " (+" + ((p.data?.products || []).length - 1) + ")" : "") : "—"), tooltip: (p) => (p.data?.products || []).map((r) => r.name || r.code).join(", ") },
    { headerName: "Fabricante", field: "publisher", flex: 1, minWidth: 150, valueFormatter: (p) => p.value || "—" },
    { headerName: "Versão", field: "version", width: 130, valueFormatter: (p) => p.value || "—" },
    { headerName: "Data de modificação", field: "modTime", width: 170, sortingOrder: ["desc", "asc"], valueFormatter: (p) => fmtDate(p.value, true) },
    { headerName: "Evidência", colId: "evidence", flex: 2, minWidth: 260, sortable: false, valueGetter: (p) => { const ev = p.data?.evidence || []; return ev.length ? ev[0] + (ev.length > 1 ? " (+" + (ev.length - 1) + ")" : "") : p.data?.reason || ""; }, tooltip: (p) => (p.data?.evidence || []).join(" | ") || p.data?.reason },
    { headerName: "Caminho completo", field: "path", flex: 2, minWidth: 320, cellClass: "mono", tooltip: (p) => p.data?.path },
    {
      headerName: "", colId: "act", width: 124, sortable: false, resizable: false, pinned: "right",
      cellRenderer: (p: { data: MsiEntry }) => (
        <Space size={2}>
          <Tooltip title="Ver detalhes e evidências"><Button type="text" size="small" aria-label="Ver detalhes" icon={<EyeOutlined />} onClick={() => setDetail(p.data)} /></Tooltip>
          <Tooltip title="Copiar caminho"><Button type="text" size="small" aria-label="Copiar caminho" icon={<CopyOutlined />} onClick={() => copyPath(p.data.path)} /></Tooltip>
          <Tooltip title={p.data.class === "missing" ? "O arquivo não existe no disco" : "Abrir a localização no Explorador"}><Button type="text" size="small" aria-label="Abrir a localização do arquivo" icon={<ExportOutlined />} disabled={p.data.class === "missing"} onClick={() => reveal(p.data.path)} /></Tooltip>
        </Space>
      ),
    },
  ], [copyPath, reveal]);

  const prodCols = useMemo<ColDef<ProductRow>[]>(() => [
    { headerName: "Produto", field: "name", flex: 3, minWidth: 260, cellStyle: { fontWeight: 600 } },
    { headerName: "Fabricante", field: "publisher", flex: 2, minWidth: 180, valueFormatter: (p) => p.value || "—" },
    { headerName: "Versão", field: "version", width: 140, valueFormatter: (p) => p.value || "—" },
    { headerName: "Itens", field: "items", width: 100, type: "rightAligned", valueFormatter: (p) => nf.format(p.value) },
    { headerName: "Arquivos", field: "files", width: 110, type: "rightAligned", valueFormatter: (p) => nf.format(p.value) },
    { headerName: "Referências ausentes", field: "missing", width: 180, type: "rightAligned", valueFormatter: (p) => (p.value ? nf.format(p.value) : "—") },
    { headerName: "Tamanho no cache", field: "bytes", width: 160, sort: "desc", sortingOrder: ["desc", "asc"], type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value), cellStyle: { fontWeight: 600 } },
    { headerName: "", colId: "act", width: 130, sortable: false, resizable: false, cellRenderer: (p: { data: ProductRow }) => <Button type="link" size="small" style={{ padding: 0 }} onClick={() => { setProduct(p.data.key); setMode("items"); }}>Ver os itens</Button> },
  ], []);

  const t = result?.totals;
  const cov = result?.coverage;
  const covLabel = cov ? (cov.level === "complete" ? "Completa" : cov.level === "partial" ? "Parcial" : "Sem dados") : "—";
  const filtered = !!(q || cls || ext || publisher || minSize || product);
  const clear = () => { setQ(""); setCls(null); setExt(null); setPublisher(null); setMinSize(null); setProduct(null); };

  const actions = (
    <>
      {!running && <Button type={result ? "default" : "primary"} icon={result ? <ReloadOutlined /> : <SearchOutlined />} data-hotkey="refresh" onClick={start}>{result ? "Atualizar diagnóstico" : "Iniciar análise"}</Button>}
      {running && <Button danger icon={<StopOutlined />} onClick={() => { api.CancelMsiAudit(); toast("Cancelando a análise…"); }}>Cancelar análise</Button>}
      <Tooltip title="Planilha com todos os itens, a classificação, as evidências e o motivo de cada um."><Button icon={<FileExcelOutlined />} disabled={!result || running} onClick={() => exportAs("csv")}>Exportar CSV</Button></Tooltip>
      <Tooltip title="Relatório completo: itens, fontes consultadas, cobertura, indicadores e limites."><Button icon={<FileTextOutlined />} disabled={!result || running} onClick={() => exportAs("json")}>Exportar JSON</Button></Tooltip>
      <Dropdown trigger={["click"]} menu={{ items: DOCS.map((d) => ({ key: d.key, label: d.label })), onClick: (e) => { const d = DOCS.find((x) => x.key === e.key); if (d) api.OpenURL(d.url).catch((err) => toast(errMsg(err), "error")); } }}>
        <Button icon={<ReadOutlined />}>Orientações da Microsoft <DownOutlined /></Button>
      </Dropdown>
    </>
  );

  return (
    <>
      <Button type="link" icon={<ArrowLeftOutlined />} style={{ padding: 0, marginBottom: 4 }} onClick={() => go("tools")}>Ferramentas do Windows</Button>
      <PageHeader view="msi" actions={actions} />

      <Alert type="info" showIcon icon={<SafetyCertificateOutlined />} style={{ marginBottom: 16 }}
        title="Esta tela só lê. Nada aqui pode ser apagado, movido ou alterado."
        description={<>A pasta do Windows Installer guarda as cópias que o Windows usa para reparar, atualizar e desinstalar programas. Apagar um arquivo dela à mão pode impedir essas operações. O Raio-X bloqueia qualquer exclusão nessa pasta, mesmo com administrador e mesmo com a sua confirmação. Um item sem vínculo identificado <b>não</b> é, por isso, seguro para excluir.</>} />

      {running && (() => {
        const g = progress || ({ phase: "inventory", current: "", records: 0, files: 0, bytes: 0 } as MsiProgress);
        return (
          <Section title="Analisando o cache do Windows Installer" sub="Somente leitura. Links e junctions não são seguidos. Você pode usar as outras telas enquanto isso."
            extra={<Button danger icon={<StopOutlined />} onClick={() => { api.CancelMsiAudit(); toast("Cancelando a análise…"); }}>Cancelar análise</Button>}>
            <Progress percent={100} status="active" showInfo={false} />
            <div style={{ margin: "10px 0 4px", fontWeight: 600 }}>{PHASE[g.phase] || "Analisando"}</div>
            <div className="current-path" style={{ margin: "0 0 16px" }}>{g.current || "…"}</div>
            <Kpis card={false} items={[
              { label: "Registros do inventário", value: nf.format(g.records) },
              { label: "Arquivos lidos", value: nf.format(g.files) },
              { label: "Tamanho lido", value: fmtBytes(g.bytes) },
            ]} />
          </Section>
        );
      })()}

      {!running && !result && (
        <Section>
          <EmptyState text={<>
            A análise lê a pasta <span className="mono">Windows\Installer</span> e compara cada arquivo com o inventário oficial do Windows Installer (programas e atualizações instalados).
            No fim você vê quanto espaço a pasta ocupa, a que programa cada arquivo pertence e o que não pôde ser identificado. Costuma levar poucos segundos e não pede administrador.
          </>} />
          <Flex justify="center" style={{ marginTop: 8 }}><Button type="primary" size="large" icon={<SearchOutlined />} onClick={start}>Iniciar análise</Button></Flex>
        </Section>
      )}

      {!running && result && t && cov && (
        <>
          {result.error && <Alert type="error" showIcon style={{ marginBottom: 16 }} title="A pasta não pôde ser lida por inteiro" description={result.error} />}
          {result.cancelled && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Análise cancelada" description="O resultado abaixo está incompleto. Clique em Atualizar diagnóstico para analisar de novo." />}
          {!cov.conclusive ? (
            <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Análise não conclusiva"
              description={<>
                Nem todas as fontes do Windows Installer puderam ser lidas por completo. Por isso nenhum item é apontado como possível órfão: o que ficou sem vínculo aparece como <b>Indeterminado</b>.
                {(cov.notes || []).map((n, i) => <div key={i} style={{ marginTop: 4 }}>• {n}</div>)}
              </>} />
          ) : (
            <Alert type="success" showIcon style={{ marginBottom: 16 }} title="Inventário lido por completo"
              description={<>As {nf.format(cov.total)} fontes consultadas responderam por inteiro, então a comparação entre arquivos e programas é confiável. Mesmo assim, “possível órfão” é só um indício.</>} />
          )}

          <Kpis items={[
            { icon: <DatabaseOutlined />, label: "Espaço total", value: fmtBytes(t.bytes), sub: plural(t.items, "item", "itens") + " na pasta" + (t.protectedBytes ? " · " + fmtBytes(t.protectedBytes) + " da estrutura protegida" : ""), big: true },
            { icon: <FileTextOutlined />, label: "Quantidade de arquivos", value: nf.format(t.files) },
            { icon: <LinkOutlined />, label: <Tooltip title={CLASS.linked.hint}>Espaço vinculado</Tooltip>, value: fmtBytes(t.linkedBytes), sub: "em uso por programas instalados" },
            { icon: <DisconnectOutlined />, tone: t.orphanBytes > 0 ? "warn" : undefined, label: <Tooltip title={CLASS.orphan.hint}>Espaço sem vínculo</Tooltip>, value: fmtBytes(t.orphanBytes), sub: "possíveis órfãos; não é espaço liberável" },
            { icon: <QuestionCircleOutlined />, label: <Tooltip title={CLASS.unknown.hint}>Espaço indeterminado</Tooltip>, value: fmtBytes(t.unknownBytes + t.conflictBytes), sub: t.conflictBytes ? "inclui " + fmtBytes(t.conflictBytes) + " inconsistentes" : "sem conclusão" },
            { icon: <MinusCircleOutlined />, label: <Tooltip title={CLASS.missing.hint}>Referências ausentes</Tooltip>, value: nf.format(t.missing), sub: "registradas, mas sem o arquivo" },
            { icon: <SafetyCertificateOutlined />, tone: cov.conclusive ? "ok" : "warn", label: "Cobertura do diagnóstico", value: covLabel, sub: nf.format(cov.ok) + " de " + nf.format(cov.total) + " fontes completas" },
            { icon: <LockOutlined />, label: "Espaço autorizado para limpeza", value: fmtBytes(t.cleanableBytes), sub: "sempre zero nesta função" },
          ]} />

          <Row gutter={16}>
            <Col xs={24} xl={12}>
              <Section title="Espaço por classificação" sub="Clique numa barra para filtrar a lista." style={{ height: "calc(100% - 16px)" }}>
                {classBars.length ? <SizeBars data={classBars} onClick={pickClass} /> : <EmptyState text="Sem dados." />}
              </Section>
            </Col>
            <Col xs={24} xl={12}>
              <Section title="Espaço por extensão" sub="Clique numa barra para filtrar a lista." style={{ height: "calc(100% - 16px)" }}>
                {extBars.length ? <SizeBars data={extBars} onClick={pickExt} /> : <EmptyState text="Sem dados." />}
              </Section>
            </Col>
            <Col xs={24} xl={12}>
              <Section title="Os dez maiores arquivos" sub="Clique numa barra para ver os detalhes." style={{ height: "calc(100% - 16px)" }}>
                {fileBars.length ? <SizeBars data={fileBars} onClick={pickFile} /> : <EmptyState text="Sem dados." />}
              </Section>
            </Col>
            <Col xs={24} xl={12}>
              <Section title="Programas com mais espaço no cache" sub="Um arquivo usado por vários programas é dividido entre eles, para a soma não passar do total." style={{ height: "calc(100% - 16px)" }}>
                {prodBars.length ? <SizeBars data={prodBars} onClick={pickProduct} /> : <EmptyState text="Nenhum arquivo foi ligado a um programa." />}
              </Section>
            </Col>
          </Row>

          <Section title="Fontes consultadas e limites" sub={<>Pasta analisada: <span className="mono">{result.dir}</span> · {result.elevated ? "com administrador" : "sem administrador"} · {nf.format(result.records)} registros lidos em {(result.durationMs / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} s</>}>
            {(result.sources || []).map((s) => <SourceLine key={s.id} s={s} />)}
            {(result.limits || []).length > 0 && (
              <Typography.Paragraph type="secondary" style={{ fontSize: 13, margin: "12px 0 0" }}>
                <InfoCircleOutlined /> Limites desta análise:
                {(result.limits || []).map((l, i) => <div key={i} style={{ marginTop: 2 }}>• {l}</div>)}
              </Typography.Paragraph>
            )}
          </Section>

          <Section title="Itens da pasta" sub="Passe o mouse sobre a classificação para ver o motivo. Nada pode ser selecionado para apagar.">
            <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
              <Segmented<"items" | "products"> value={mode} onChange={setMode} options={[
                { value: "items", label: "Todos os itens (" + nf.format(entries.length) + ")" },
                { value: "products", label: "Agrupar por produto (" + nf.format(productRows.length) + ")" },
              ]} />
              {mode === "items" && (
                <>
                  <Input data-hotkey="search" allowClear prefix={<SearchOutlined />} placeholder="Procurar nome, produto, fabricante ou caminho" value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 320 }} />
                  <Select allowClear placeholder="Todas as classificações" value={cls} onChange={(v) => setCls(v ?? null)} options={classOpts} style={{ width: 220 }} />
                  <Select allowClear placeholder="Todas as extensões" value={ext} onChange={(v) => setExt(v ?? null)} options={extOpts} style={{ width: 180 }} />
                  <Select allowClear showSearch placeholder="Todos os fabricantes" value={publisher} onChange={(v) => setPublisher(v ?? null)} options={pubOpts} style={{ width: 240 }} popupMatchSelectWidth={false} />
                  <Select allowClear placeholder="Qualquer tamanho" value={minSize} onChange={(v) => setMinSize(v ?? null)} options={SIZES} style={{ width: 160 }} />
                  {product && <Tag closable onClose={() => setProduct(null)} color="blue" style={{ maxWidth: 360, overflow: "hidden", textOverflow: "ellipsis" }}>Produto: {product}</Tag>}
                  {filtered && <Button type="text" onClick={clear}>Limpar filtros</Button>}
                  <div style={{ marginLeft: "auto" }}><ColumnPicker api={() => gridApi.current} stateKey="msi" /></div>
                </>
              )}
            </Flex>
            {mode === "items" ? (
              <Grid<MsiEntry> rowData={entries} columnDefs={cols} getRowId={(p) => p.data.id} height={620} stateKey="msi" onApi={(a) => { gridApi.current = a; a.onFilterChanged(); }}
                onRowDoubleClicked={(e) => e.data && setDetail(e.data)}
                isExternalFilterPresent={() => { const f = filterRef.current; return !!(f.q || f.cls || f.ext || f.publisher || f.minSize || f.product); }}
                doesExternalFilterPass={(n) => {
                  const f = filterRef.current, d = n.data;
                  if (!d) return false;
                  if (f.cls && d.class !== f.cls) return false;
                  if (f.ext && d.ext !== f.ext) return false;
                  if (f.publisher && d.publisher !== f.publisher) return false;
                  if (f.minSize && d.size < f.minSize) return false;
                  if (f.product && (f.product === NO_PRODUCT ? !!d.product : d.product !== f.product && !(d.products || []).some((r) => (r.name || r.code) === f.product))) return false;
                  return !f.q || norm(d.name + " " + d.product + " " + d.publisher + " " + d.path).includes(f.q);
                }} />
            ) : (
              <Grid<ProductRow> rowData={productRows} columnDefs={prodCols} getRowId={(p) => p.data.key} height={620}
                onRowDoubleClicked={(e) => { if (e.data) { setProduct(e.data.key); setMode("items"); } }} />
            )}
          </Section>
        </>
      )}

      <Drawer open={!!detail} onClose={() => setDetail(null)} size="large" title={detail ? <span className="mono" style={{ wordBreak: "break-all" }}>{detail.name}</span> : ""}>
        {detail && (
          <>
            <Flex gap={8} align="center" wrap style={{ marginBottom: 12 }}>
              <ClassTag cls={detail.class} label={detail.label} />
              <span className="muted">{KIND[detail.kind] || detail.kind}</span>
            </Flex>
            <Alert type={detail.class === "linked" || detail.class === "protected" ? "info" : "warning"} showIcon style={{ marginBottom: 16 }} title="Por que recebeu esta classificação" description={detail.reason || classOf(detail.class).hint} />
            <Descriptions column={1} size="small" bordered styles={{ label: { width: 190 } }} items={[
              { key: "path", label: "Caminho completo", children: <span className="mono" style={{ wordBreak: "break-all" }}>{detail.path}</span> },
              { key: "ext", label: "Extensão", children: detail.ext || "—" },
              { key: "size", label: "Tamanho", children: detail.class === "missing" ? "— (o arquivo não existe)" : fmtBytes(detail.size) + (detail.isDir ? " em " + plural(detail.files, "arquivo", "arquivos") : "") },
              { key: "mod", label: "Data de modificação", children: fmtDate(detail.modTime, true) },
              { key: "product", label: "Produto", children: detail.product || "—" },
              { key: "publisher", label: "Fabricante", children: detail.publisher || "—" },
              { key: "version", label: "Versão", children: detail.version || "—" },
            ]} />
            {detail.unread && <Alert type="warning" showIcon style={{ marginTop: 12 }} title="Parte deste item não pôde ser lida (sem permissão); o tamanho pode ser maior." />}

            <Typography.Title level={5} style={{ marginTop: 20 }}>Evidências encontradas</Typography.Title>
            {(detail.evidence || []).length ? (detail.evidence || []).map((ev, i) => <div key={i} style={{ padding: "4px 0" }}>• {ev}</div>) : <div className="muted">Nenhuma evidência de vínculo foi encontrada nas fontes consultadas.</div>}

            {(detail.products || []).length > 0 && (
              <>
                <Typography.Title level={5} style={{ marginTop: 20 }}>{(detail.products || []).length > 1 ? "Programas que usam este item" : "Programa relacionado"}</Typography.Title>
                <div className="result-list">{(detail.products || []).map((r, i) => <RefLine key={i} r={r} />)}</div>
              </>
            )}

            <Flex gap={8} wrap style={{ marginTop: 20 }}>
              <Button icon={<CopyOutlined />} onClick={() => copyPath(detail.path)}>Copiar caminho</Button>
              <Button icon={<ExportOutlined />} disabled={detail.class === "missing"} onClick={() => reveal(detail.path)}>Abrir localização do arquivo</Button>
            </Flex>
            <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginTop: 16 }}>
              <LockOutlined /> Este item não pode ser apagado, movido nem alterado pelo Raio-X. Para liberar espaço com segurança, desinstale programas que você não usa ou use a Limpeza de Disco do Windows.
            </Typography.Paragraph>
          </>
        )}
      </Drawer>
    </>
  );
}
