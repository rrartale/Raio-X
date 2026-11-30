import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Button, Card, Checkbox, Flex, Select, Tabs, Tag, Tooltip, Typography } from "antd";
import {
  ArrowRightOutlined, CheckCircleOutlined, CheckOutlined, CloseOutlined, CopyOutlined, DeleteOutlined, ExportOutlined, ReloadOutlined, SafetyOutlined,
  StarOutlined, UndoOutlined, WarningOutlined,
} from "@ant-design/icons";
import type { ColDef } from "ag-grid-community";
import { api, onEvent, type ClaudeProgress, type ClaudeStatus, type DupProgress, type ExecResult, type OrgFile, type PlanCounts, type PlanEdit, type PlanItem, type PlanView } from "../api";
import { PageHeader, useNav } from "../Shell";
import { ActionBar, EmptyState, Kpis, PathActions, PathPicker, Section } from "../components/common";
import { Grid } from "../components/Grid";
import { errMsg, fmtBytes, fmtDate, nf, plural } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";
import { useUndo } from "./HistoryView";

const edits = (items: PlanItem[]): PlanEdit[] => items.map((it) => ({ id: it.id, selected: !!it.selected, destRel: it.destRel || "", resolution: it.resolution || "" }));

function actionText(c: PlanCounts) {
  const parts: string[] = [];
  if (c.moves) parts.push("Mover " + plural(c.moves, "arquivo", "arquivos"));
  if (c.trash) parts.push((parts.length ? "enviar " : "Enviar ") + plural(c.trash, "duplicado", "duplicados") + " à Lixeira");
  return parts.join(" e ") || "Nada selecionado";
}

type Filter = "all" | "sel" | "conflict" | "none";

export function OrganizeView({ active }: { active: boolean }) {
  const { go } = useNav();
  const { toast, showError, confirm } = useUi();
  const busy = useBusy();
  const undo = useUndo();
  const [claude, setClaude] = useState<ClaudeStatus | null>(null);
  const [folder, setFolder] = useState("");
  const [plan, setPlan] = useState<PlanView | null>(null);
  const [tab, setTab] = useState("preview");
  const [filter, setFilter] = useState<Filter>("all");
  const [result, setResult] = useState<ExecResult | null>(null);

  useEffect(() => { if (active) api.GetClaudeStatus().then(setClaude).catch(() => setClaude(null)); }, [active]);

  const build = useCallback(async (path: string) => {
    const p = (path || "").trim();
    if (!p) { toast("Escolha a pasta que deseja organizar.", "error"); return; }
    setFolder(p);
    busy.open("Lendo a pasta", "Listando arquivos e montando a proposta local…");
    try {
      const pl = await api.BuildPlan(p);
      setPlan(pl); setFolder(pl.folder); setResult(null); setTab("preview");
    } catch (e) { busy.close(); setPlan(null); showError("Não foi possível usar esta pasta", e); return; }
    busy.close();
  }, [busy, toast, showError]);

  const sync = useCallback(async (items: PlanItem[]) => {
    if (!plan) return;
    setPlan({ ...plan, items });
    try { setPlan(await api.UpdatePlan(plan.id, edits(items))); } catch (e) { toast(errMsg(e), "error"); }
  }, [plan, toast]);

  const setSelected = useCallback((id: string, checked: boolean) => {
    if (!plan) return;
    const items = (plan.items || []).map((o) => ({ ...o }));
    const it = items.find((o) => o.id === id)!;
    it.selected = checked;
    if (checked) {
      // mover e enviar à Lixeira são exclusivos para o mesmo arquivo
      items.forEach((o) => { if (o !== it && o.source.toLowerCase() === it.source.toLowerCase()) o.selected = false; });
      if (it.action === "move" && it.resolution === "skip") it.resolution = "";
    }
    sync(items);
  }, [plan, sync]);

  const patch = useCallback((id: string, f: (it: PlanItem) => void) => {
    if (!plan) return;
    const items = (plan.items || []).map((o) => (o.id === id ? { ...o } : o));
    f(items.find((o) => o.id === id)!);
    sync(items);
  }, [plan, sync]);

  const verifyDups = useCallback(async () => {
    if (!plan) return;
    busy.open("Verificando duplicados", `Calculando o hash dos ${plan.dupCandidates} candidatos…`, () => api.CancelDuplicates());
    const off = onEvent<DupProgress>("dup:progress", (pr) => {
      const pc = pr.bytesAll ? (pr.bytes / pr.bytesAll) * 100 : 0;
      busy.update(<>Comparando {pr.done} de {pr.total} arquivos<div className="mono muted" style={{ marginTop: 4 }}>{pr.file}</div></>, pc);
    });
    try {
      const pl = await api.VerifyDuplicates(plan.id, edits(plan.items || []));
      setPlan(pl); setTab("dups");
      const n = (pl.items || []).filter((i) => i.action === "trash").length;
      toast(n ? plural(n, "duplicado confirmado", "duplicados confirmados") + " pelo conteúdo." : "Nenhum duplicado com conteúdo idêntico.", "ok");
    } catch (e) { toast(errMsg(e), "error"); }
    off(); busy.close();
  }, [plan, busy, toast]);

  const askClaude = useCallback(async () => {
    if (!plan || !claude) return;
    const moves = (plan.items || []).filter((i) => i.action === "move");
    if (!moves.length) { toast("Não há arquivos para sugerir.", "error"); return; }
    const ok = await confirm({
      title: "Autorizar envio ao Claude", icon: <StarOutlined />, okText: "Pedir sugestões", width: 680,
      requireCheck: "Autorizo o envio dos nomes e tipos destes arquivos para a Anthropic.",
      content: (
        <>
          <p>Para pedir sugestões, o aplicativo envia à <b>API oficial da Anthropic</b>, usando a sua chave ({claude.keyHint}, modelo {claude.model}):</p>
          <ul>
            <li><b>Enviado:</b> somente o nome e o tipo de {plural(moves.length, "arquivo", "arquivos")}.</li>
            <li><b>Não enviado:</b> conteúdo dos arquivos, caminhos completos, tamanhos, datas ou qualquer outro dado.</li>
          </ul>
          <div className="small muted">Exemplo do que será enviado:</div>
          <div className="result-list">{moves.slice(0, 8).map((m) => <div key={m.id}><span className="mono">{m.name}</span> <span className="faint">— {m.type}</span></div>)}{moves.length > 8 && <div className="faint">… e mais {moves.length - 8}</div>}</div>
          <div className="small muted">As sugestões só alteram a prévia; nada é movido sem a sua confirmação. A proposta local continua disponível offline.</div>
        </>
      ),
    });
    if (!ok) return;
    busy.open("Pedindo sugestões ao Claude", "Preparando…", () => api.CancelClaude());
    const off = onEvent<ClaudeProgress>("claude:progress", (pr) => busy.update(pr.message, ((pr.batch - (pr.done ? 0 : 1)) / Math.max(1, pr.batches)) * 100));
    try {
      const pl = await api.SuggestWithClaude(plan.id, edits(plan.items || []), true);
      setPlan(pl); setTab("preview");
      toast("O Claude sugeriu pastas para " + plural(pl.claudeApplied, "arquivo", "arquivos") + ". Revise a prévia antes de confirmar.", "ok");
    } catch (e) { showError("As sugestões do Claude não foram aplicadas", errMsg(e) + " — a proposta local continua valendo."); }
    off(); busy.close();
  }, [plan, claude, confirm, busy, toast, showError]);

  const exec = useCallback(async () => {
    if (!plan) return;
    const c = plan.counts;
    const label = actionText(c);
    const folders: Record<string, number> = {};
    (plan.items || []).filter((i) => i.action === "move" && i.selected && i.finalRel).forEach((i) => { const f = i.finalRel.split("\\").slice(0, -1).join("\\") || "(pasta raiz)"; folders[f] = (folders[f] || 0) + 1; });
    const ok = await confirm({
      title: "Confirmar organização", okText: label, width: 720,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Mover", value: plural(c.moves, "arquivo", "arquivos"), sub: fmtBytes(c.moveBytes) },
            { label: "Enviar à Lixeira", value: plural(c.trash, "duplicado", "duplicados"), sub: fmtBytes(c.trashBytes) },
          ]} />
          {Object.keys(folders).length > 0 && <><Typography.Title level={5} style={{ marginTop: 16 }}>Destinos</Typography.Title>
            <div className="result-list">{Object.entries(folders).sort((a, b) => b[1] - a[1]).map(([f, n]) => <div key={f}><span className="mono">{f}</span> — {plural(n, "arquivo", "arquivos")}</div>)}</div></>}
          <Alert type="info" showIcon icon={<SafetyOutlined />} title={<>Nenhum arquivo existente é substituído. Antes de cada passo o aplicativo confere se o arquivo continua igual ao da prévia; o que tiver mudado é preservado. Tudo fica registrado para <b>Desfazer</b>.</>} />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Organizando", label + "…");
    try {
      const res = await api.ExecutePlan(plan.id, edits(plan.items || []), c.moves, c.trash);
      setResult(res); setPlan(null);
      toast("Concluído: " + plural(res.moved, "arquivo movido", "arquivos movidos") + (res.trashed ? ", " + plural(res.trashed, "duplicado", "duplicados") + " na Lixeira" : "") + ".", "ok");
      document.querySelector(".content")?.scrollTo({ top: 0, behavior: "smooth" });
    } catch (e) { busy.close(); showError("A organização não foi executada", e); return; }
    busy.close();
  }, [plan, confirm, busy, toast, showError]);

  const items = useMemo(() => plan?.items || [], [plan]);
  const moves = useMemo(() => items.filter((i) => i.action === "move"), [items]);
  const trash = useMemo(() => items.filter((i) => i.action === "trash"), [items]);
  const trashSel = useMemo(() => new Set(trash.filter((i) => i.selected).map((i) => i.source.toLowerCase())), [trash]);
  const previewRows = useMemo(() => moves.filter((i) => (filter === "sel" ? i.selected : filter === "conflict" ? !!i.conflict : filter === "none" ? !i.destRel : true)), [moves, filter]);

  const previewCols = useMemo<ColDef<PlanItem>[]>(() => [
    {
      headerName: "", colId: "sel", width: 52, sortable: false, resizable: false,
      cellRenderer: (p: { data: PlanItem }) => <Checkbox checked={p.data.selected} disabled={trashSel.has(p.data.source.toLowerCase())} onChange={(e) => setSelected(p.data.id, e.target.checked)} />,
    },
    {
      headerName: "Arquivo", field: "name", flex: 1.6, minWidth: 220, autoHeight: true,
      cellRenderer: (p: { data: PlanItem }) => <div className="cell-2" title={p.data.source}><span className="cell-name">{p.data.name}</span><div className="sub">{p.data.type} · {fmtBytes(p.data.size)} · {fmtDate(p.data.modTime)}</div></div>,
    },
    { headerName: "", colId: "arrow", width: 44, sortable: false, cellRenderer: () => <ArrowRightOutlined className="faint" /> },
    {
      headerName: "Destino (editável)", headerTooltip: "Clique duas vezes na célula para editar o destino; passe o mouse para ver o caminho final", field: "destRel", flex: 2, minWidth: 260, editable: true, autoHeight: true,
      cellEditor: "agTextCellEditor",
      cellRenderer: (p: { data: PlanItem }) => {
        const it = p.data;
        const badge = it.origin === "claude" ? <Tag color="purple" icon={<StarOutlined />}>Claude</Tag> : it.origin === "usuário" ? <Tag>Editado</Tag> : it.category ? <Tag variant="filled">Local</Tag> : null;
        return (
          <div className="cell-2" title={it.selected && it.destPath ? `Destino final: ${it.destPath}` : undefined}>
            <Flex gap={6} align="center" justify="space-between"><span className="mono dest-rel">{it.destRel || <span className="faint">(fica onde está)</span>}</span>{badge}</Flex>
          </div>
        );
      },
    },
    {
      headerName: "Situação", colId: "status", width: 240, sortable: false, autoHeight: true,
      cellRenderer: (p: { data: PlanItem }) => {
        const it = p.data;
        if (trashSel.has(it.source.toLowerCase())) return <Tag icon={<CopyOutlined />}>Marcado como duplicado</Tag>;
        if (!it.selected) return <span className="faint">Não será movido</span>;
        if (it.conflict) {
          return (
            <div className="cell-2">
              <div className="warn-text"><WarningOutlined /> {it.conflict}</div>
              {(it.conflictKind === "exists" || it.conflictKind === "same-target" || it.resolution) && (
                <Select size="small" style={{ width: "100%", marginTop: 4 }} placeholder="Escolha uma resolução…" value={it.resolution || undefined}
                  onChange={(v) => patch(it.id, (x) => { x.resolution = v; if (v === "skip") x.selected = false; })}
                  options={[{ value: "rename", label: "Manter ambos (renomear o que chega)" }, { value: "skip", label: "Não mover este arquivo" }]} />
              )}
            </div>
          );
        }
        return <span><Tag color="success" icon={<CheckCircleOutlined />}>Pronto</Tag>{it.resolution === "rename" && <span className="small muted">renomeado para evitar conflito</span>}</span>;
      },
    },
  ], [trashSel, setSelected, patch]);

  const fileCols = useMemo<ColDef<OrgFile>[]>(() => [
    { headerName: "Nome", field: "name", flex: 2, minWidth: 220, cellClass: "cell-name" },
    { headerName: "Tipo", field: "type", width: 180, cellClass: "muted" },
    { headerName: "Tamanho", field: "size", width: 120, type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value) },
    { headerName: "Data", field: "modTime", width: 160, valueFormatter: (p) => fmtDate(p.value, true) },
    { headerName: "", colId: "act", width: 90, sortable: false, cellRenderer: (p: { data: OrgFile }) => <PathActions path={p.data.path} kind="file" /> },
  ], []);

  const dupCols = useMemo<ColDef<PlanItem>[]>(() => [
    { headerName: "Enviar à Lixeira", colId: "sel", width: 130, sortable: false, cellRenderer: (p: { data: PlanItem }) => <Checkbox checked={p.data.selected} onChange={(e) => setSelected(p.data.id, e.target.checked)} /> },
    {
      headerName: "Duplicado", field: "name", flex: 1.6, minWidth: 240, autoHeight: true,
      cellRenderer: (p: { data: PlanItem }) => <div className="cell-2"><span className="cell-name">{p.data.name}</span><div className="sub mono">{p.data.source}</div>{p.data.conflict && <div className="small warn-text">{p.data.conflict}</div>}</div>,
    },
    { headerName: "Cópia preservada", field: "keepPath", flex: 1.6, minWidth: 240, autoHeight: true, cellRenderer: (p: { data: PlanItem }) => <div className="cell-2"><Tag color="success" icon={<SafetyOutlined />}>Preservada</Tag><div className="sub mono">{p.data.keepPath}</div></div> },
    { headerName: "Tamanho", field: "size", width: 120, type: "rightAligned", valueFormatter: (p) => fmtBytes(p.value) },
    { headerName: "Hash (SHA-256)", field: "hash", width: 190, cellClass: "mono faint", tooltip: (p) => p.data?.hash, valueFormatter: (p) => (p.value ? String(p.value).slice(0, 16) + "…" : "") },
  ], [setSelected]);

  const claudeOn = !!claude?.configured;
  const c = plan?.counts;
  const disabled = !plan || !plan.workOk || !c || c.unresolved > 0 || c.moves + c.trash === 0;

  return (
    <>
      <PageHeader view="organize" />
      <Section title="Pasta a organizar" sub="Somente os arquivos diretamente dentro dela são considerados. Ela precisa ser uma pasta de trabalho específica (não a raiz do disco, a pasta do Windows ou o perfil inteiro).">
        <PathPicker value={folder} onChange={setFolder} placeholder="D:\Downloads" actionLabel="Gerar proposta" onAction={build}
          extra={plan ? <Button size="large" icon={<ExportOutlined />} onClick={() => api.OpenFolder(plan.folder).catch((e) => toast(errMsg(e), "error"))}>Abrir no Explorador</Button> : undefined} />
      </Section>

      {result && (
        <Card style={{ marginBottom: 16 }} title={<span><CheckCircleOutlined style={{ color: "#0ca30c" }} /> Organização concluída <span className="small muted" style={{ fontWeight: 400 }}>· registro {result.opId}</span></span>}
          extra={<Flex gap={8}>
            {result.moved > 0 && <Button icon={<UndoOutlined />} onClick={async () => { if (await undo(result.opId)) setResult(null); }}>Desfazer movimentações</Button>}
            <Button type="text" aria-label="Fechar o resumo" title="Fechar o resumo" icon={<CloseOutlined />} onClick={() => setResult(null)} />
          </Flex>}>
          <Kpis card={false} items={[
            { label: "Arquivos movidos", value: nf.format(result.moved), sub: fmtBytes(result.movedBytes) },
            { label: "Duplicados na Lixeira", value: nf.format(result.trashed), sub: fmtBytes(result.trashedBytes) },
            { label: "Preservados", value: nf.format(result.preserved) },
          ]} />
          {(result.items || []).some((i) => i.status === "preserved") && (
            <><Typography.Title level={5} style={{ marginTop: 16 }}>Itens preservados</Typography.Title>
              <div className="result-list">{result.items!.filter((i) => i.status === "preserved").map((i) => <div key={i.from}><span className="mono">{i.from}</span><div className="small warn-text">{i.reason}</div></div>)}</div></>
          )}
          {result.trashed > 0 && (
            <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>Para recuperar um duplicado: abra a Lixeira, clique com o botão direito no arquivo e escolha <b>Restaurar</b>. Ele volta ao caminho original.</>}
              action={<Button size="small" icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin()}>Abrir Lixeira</Button>} />
          )}
        </Card>
      )}

      {!plan && !result && <Section><EmptyState text="Escolha uma pasta (por exemplo, Downloads) para ver uma proposta de organização em subpastas como Boletos, Notas fiscais, Prints, Planilhas, Instaladores e Fotos." /></Section>}

      {plan && (
        <>
          {!plan.workOk && <Alert type="error" showIcon style={{ marginBottom: 16 }} title="Somente visualização" description={plan.workReason} />}
          <Card style={{ marginBottom: 16 }}>
            <Flex gap={8} wrap align="center" style={{ marginBottom: 8 }}>
              <Button icon={<ReloadOutlined />} onClick={() => build(plan.folder)}>Refazer proposta local</Button>
              {claudeOn
                ? <Button icon={<StarOutlined />} onClick={askClaude}>Pedir sugestões ao Claude</Button>
                : <Tooltip title="Configure sua conta da Anthropic para pedir sugestões"><Button type="dashed" icon={<StarOutlined />} onClick={() => go("settings")}>Sugestões do Claude (configurar)</Button></Tooltip>}
              <Button icon={<CopyOutlined />} disabled={!plan.dupCandidates} onClick={verifyDups}>Verificar duplicados{plan.dupCandidates ? ` (${plan.dupCandidates} candidatos)` : ""}</Button>
              <span style={{ flex: 1 }} />
              {tab === "preview" && <Select value={filter} onChange={setFilter} style={{ width: 190 }} options={[
                { value: "all", label: "Mostrar todos" }, { value: "sel", label: "Somente marcados" }, { value: "conflict", label: "Com conflito" }, { value: "none", label: "Sem sugestão" },
              ]} />}
            </Flex>
            <Tabs activeKey={tab} onChange={setTab} items={[
              {
                key: "preview", label: `Prévia da organização (${moves.length})`,
                children: !previewRows.length ? <EmptyState text="Nenhum item neste filtro." /> : (
                  <>
                    <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
                      Edite o destino (relativo a <span className="mono">{plan.folder}</span>), desmarque o que não quiser mover e resolva os conflitos. Arquivos sem sugestão ficam onde estão, a menos que você informe um destino.
                    </Typography.Paragraph>
                    <Grid<PlanItem> rowData={previewRows} columnDefs={previewCols} getRowId={(p) => p.data.id} height={560} singleClickEdit={false}
                      getRowClass={(p) => (p.data?.conflict && p.data.selected ? "row-conflict" : p.data?.selected ? undefined : "faint")}
                      onCellValueChanged={(e) => { if (e.colDef.field === "destRel") patch(e.data.id, (x) => { x.destRel = String(e.newValue || "").trim(); x.selected = !!x.destRel; }); }} />
                  </>
                ),
              },
              {
                key: "files", label: `Arquivos na pasta (${(plan.files || []).length})`,
                children: (plan.files || []).length ? <Grid<OrgFile> rowData={plan.files || []} columnDefs={fileCols} getRowId={(p) => p.data.path} height={520} /> : <EmptyState text="Não há arquivos diretamente nesta pasta." />,
              },
              {
                key: "dups", label: "Duplicados" + (plan.dupChecked ? ` (${trash.length})` : ""),
                children: !plan.dupCandidates ? <EmptyState text="Nenhum par de arquivos com nome e tamanho parecidos nesta pasta." />
                  : !plan.dupChecked ? <Alert type="info" showIcon title={<>{plural(plan.dupCandidates, "arquivo tem", "arquivos têm")} nome e tamanho parecidos com outro (por exemplo, “foto.jpg” e “foto (1).jpg”). Clique em <b>Verificar duplicados</b> para comparar o conteúdo pelo hash SHA-256. O cálculo só começa quando você pedir.</>} />
                    : !trash.length ? <Alert type="success" showIcon title="Os candidatos foram comparados e nenhum tem conteúdo idêntico." />
                      : (
                        <>
                          <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>Conteúdo idêntico confirmado por hash. A cópia indicada é sempre preservada. O envio à Lixeira vem <b>desmarcado</b>; marque somente o que quiser descartar.</Typography.Paragraph>
                          <Grid<PlanItem> rowData={trash} columnDefs={dupCols} getRowId={(p) => p.data.id} height={460} />
                        </>
                      ),
              },
            ]} />
          </Card>
          <ActionBar note={c && c.unresolved ? <span className="warn-text"><WarningOutlined /> Resolva {plural(c.unresolved, "conflito", "conflitos")} antes de confirmar.</span>
            : <><SafetyOutlined /> Nada é substituído. Cada arquivo é revalidado antes de mover; você pode desfazer depois, mesmo após fechar o aplicativo.</>}>
            <Button type="primary" size="large" icon={<CheckOutlined />} disabled={disabled} onClick={exec}>{c ? actionText(c) : ""}</Button>
          </ActionBar>
        </>
      )}
      {busy.node}
    </>
  );
}
