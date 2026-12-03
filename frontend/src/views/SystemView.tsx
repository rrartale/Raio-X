import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Checkbox, Flex, Modal, Progress, Skeleton, Space, Spin, Tag, Tooltip, Typography } from "antd";
import {
  ClearOutlined, ClockCircleOutlined, CloudServerOutlined, CompressOutlined, DatabaseOutlined, FileOutlined, FolderOutlined, HddOutlined, InfoCircleOutlined, PoweroffOutlined, ReloadOutlined,
  SafetyCertificateOutlined, SearchOutlined, ThunderboltOutlined, WarningOutlined,
} from "@ant-design/icons";
import type { ColDef } from "ag-grid-community";
import { RestorePointsSection } from "./RestorePointsSection";
import { api, type Consumer, type SysCategory, type SysEntry, type SysExplore, type SysResult, type SysScan } from "../api";
import { PageHeader } from "../Shell";
import { Kpis, PathActions, Section } from "../components/common";
import { Grid } from "../components/Grid";
import { errMsg, fmtBytes, fmtDate, fmtDuration, nf, plural, relDays } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";

const { Text } = Typography;

const KIND_ICON: Record<string, React.ReactNode> = {
  wsl: <CloudServerOutlined />, docker: <DatabaseOutlined />, hiber: <PoweroffOutlined />, pagefile: <ThunderboltOutlined />,
};

export function SystemView({ active }: { active: boolean }) {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [scan, setScan] = useState<SysScan | null>(null);
  const [loading, setLoading] = useState(false);
  const [sel, setSel] = useState<Set<string>>(new Set());
  // "Ver o que ocupa": abre aqui mesmo, numa janela, sem sair da Limpeza.
  const [explore, setExplore] = useState<{ cat: SysCategory; data?: SysExplore; error?: string } | null>(null);

  const openExplore = useCallback(async (cat: SysCategory) => {
    setExplore({ cat });
    let next: { data?: SysExplore; error?: string };
    try {
      const data = await api.ExploreSysCategory(cat.id);
      next = data ? { data } : { error: "Nada para mostrar." };
    } catch (e) { next = { error: errMsg(e) }; }
    setExplore((x) => (x && x.cat.id === cat.id ? { ...x, ...next } : x));
  }, []);

  const load = useCallback(async (notify = false) => {
    setLoading(true);
    try {
      const s = await api.ScanSystemCleanup();
      setScan(s);
      if (s) setSel(new Set((s.categories || []).filter((c) => c.recommended && !(c.sizeKnown && c.size === 0)).map((c) => c.id)));
      if (notify) toast("Medição atualizada.", "ok");
    } catch (e) { toast(errMsg(e), "error"); }
    setLoading(false);
  }, [toast]);

  const started = useRef(false);
  useEffect(() => { if (active && !started.current) { started.current = true; load(); } }, [active, load]);

  const cats = useMemo(() => scan?.categories || [], [scan]);
  const consumers = useMemo(() => scan?.consumers || [], [scan]);
  const chosen = cats.filter((c) => sel.has(c.id));
  const estimate = chosen.reduce((s, c) => s + (c.sizeKnown ? c.size : 0), 0);
  const unknownChosen = chosen.filter((c) => !c.sizeKnown).length;
  const bigTotal = consumers.filter((c) => c.kind !== "pagefile").reduce((s, c) => s + c.size, 0);

  const toggle = (id: string, on: boolean) => setSel((s) => { const n = new Set(s); if (on) n.add(id); else n.delete(id); return n; });

  const showResult = useCallback(async (title: string, r: SysResult, extraNote?: React.ReactNode) => {
    await info({
      title,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Espaço livre antes", value: fmtBytes(r.freeBefore) },
            { label: "Espaço livre agora", value: fmtBytes(r.freeAfter) },
            { label: "Liberado", value: r.freed > 0 ? fmtBytes(r.freed) : "—", sub: r.freed <= 0 ? "Outros programas também gravam no disco ao mesmo tempo" : undefined },
            { label: "Duração", value: fmtDuration(r.durationMs) },
          ]} />
          <div className="result-list">
            {(r.steps || []).map((s) => (
              <div key={s.id}>
                <Tag color={s.ok ? "success" : "error"}>{s.ok ? "Concluído" : "Falhou"}</Tag> <b>{s.name}</b>
                {s.before > 0 && <span className="small muted"> — {fmtBytes(s.before)} → {fmtBytes(s.after)}{s.before > s.after ? <b> (−{fmtBytes(s.before - s.after)})</b> : null}</span>}
                {s.note && <div className={s.ok ? "small muted" : "small warn-text"}>{s.note}</div>}
              </div>
            ))}
          </div>
          {extraNote}
        </>
      ),
      extra: r.logDir ? <Button onClick={() => api.OpenFolder(r.logDir).catch((e) => toast(errMsg(e), "error"))}>Abrir registro da operação</Button> : undefined,
    });
  }, [info, toast]);

  // ---------- Limpeza de Disco ----------
  const runCleanup = useCallback(async () => {
    if (!chosen.length) return;
    const dism = chosen.some((c) => c.id === "dism");
    const warnings = chosen.filter((c) => c.warning);
    const ok = await confirm({
      title: "Limpar com as ferramentas do Windows?",
      icon: <SafetyCertificateOutlined style={{ color: "#2a78d6" }} />,
      okText: "Limpar (pede administrador)",
      width: 640,
      content: (
        <>
          <p>O Raio-X vai entregar {plural(chosen.length, "categoria", "categorias")} à <b>Limpeza de Disco do Windows</b>{dism ? <> e ao <b>DISM</b></> : null}. Quem apaga é o próprio Windows; o Raio-X continua sem administrador.</p>
          <ul>
            {chosen.map((c) => <li key={c.id}>{c.name} — {c.sizeKnown ? fmtBytes(c.size) : "o Windows calcula"}</li>)}
          </ul>
          {warnings.length > 0 && <Alert type="warning" showIcon title="Atenção" description={<ul style={{ margin: 0, paddingLeft: 18 }}>{warnings.map((c) => <li key={c.id}><b>{c.name}:</b> {c.warning}</li>)}</ul>} />}
          <p className="small muted" style={{ marginTop: 12 }}>Esses arquivos são apagados de vez pelo Windows (não vão para a Lixeira) — são todos arquivos que o sistema recria ou que só serviam para diagnóstico. O Windows vai mostrar um aviso de administrador e uma janela de progresso da Limpeza de Disco.{dism ? " O DISM pode levar de 5 a 30 minutos." : ""}</p>
        </>
      ),
    });
    if (!ok) return;
    busy.open("Limpeza do sistema", <>Aprove o aviso de administrador do Windows. Depois disso, a Limpeza de Disco trabalha sozinha{dism ? " e em seguida o DISM (pode levar bastante tempo)" : ""}. Não desligue o PC.</>);
    let r: SysResult;
    try { r = await api.RunSystemCleanup(chosen.map((c) => c.id)); } catch (e) { busy.close(); showError("A limpeza não foi feita", e); return; }
    busy.close();
    await showResult("Limpeza do sistema concluída", r);
    load();
  }, [chosen, confirm, busy, showError, showResult, load]);

  // ---------- consumidores ----------
  const compact = useCallback(async (c: Consumer) => {
    const ok = await confirm({
      title: "Compactar " + c.name + "?",
      icon: <CompressOutlined style={{ color: "#2a78d6" }} />,
      okText: "Compactar (pede administrador)",
      width: 640,
      content: (
        <>
          <p>O disco virtual tem <b>{fmtBytes(c.size)}</b> no Windows. Ele cresce quando o Linux grava arquivos, mas não encolhe sozinho quando eles são apagados. A compactação devolve ao Windows o espaço que está livre lá dentro.</p>
          <ol>
            <li>{c.kind === "wsl" ? "O Linux é avisado de quais blocos estão livres (fstrim)." : "O Docker Desktop precisa estar fechado (ícone da baleia › Quit Docker Desktop)."}</li>
            <li>O WSL é desligado (<span className="mono">wsl --shutdown</span>): <b>terminais do Linux e o Docker param</b>. Salve o que estiver fazendo.</li>
            <li>O <b>diskpart</b> do Windows compacta o disco (aviso de administrador). Pode levar vários minutos em discos grandes.</li>
          </ol>
          <Alert type="info" showIcon title="Nenhum arquivo do Linux é apagado. Se lá dentro estiver cheio, o disco quase não diminui — apague antes o que não usa (no Docker, use “Limpar Docker”)." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Compactando " + c.name, "Desligando o WSL e aguardando o aviso de administrador do Windows… Em discos grandes, a compactação pode levar de 5 a 30 minutos.");
    let r: SysResult;
    try { r = await api.CompactDisks([c.id]); } catch (e) { busy.close(); showError("A compactação não foi feita", e); return; }
    busy.close();
    await showResult("Compactação concluída", r, <p className="small muted" style={{ marginTop: 12 }}>O WSL volta a funcionar normalmente ao abrir o terminal do Linux ou o Docker Desktop.</p>);
    load();
  }, [confirm, busy, showError, showResult, load]);

  const prune = useCallback(async (c: Consumer) => {
    let all = false;
    const ok = await confirm({
      title: "Limpar o Docker?",
      icon: <DatabaseOutlined style={{ color: "#2a78d6" }} />,
      okText: "Limpar Docker",
      danger: true,
      width: 640,
      content: (
        <>
          <p>Roda o comando oficial <span className="mono">docker system prune</span>, que apaga:</p>
          <ul>
            <li>contêineres <b>parados</b>;</li>
            <li>redes sem uso e imagens soltas (sem nome);</li>
            <li>o cache de build.</li>
          </ul>
          <label style={{ display: "flex", gap: 8, cursor: "pointer", margin: "8px 0" }}>
            <input type="checkbox" onChange={(e) => { all = e.target.checked; }} />
            <span>Também apagar <b>imagens que nenhum contêiner usa</b> (<span className="mono">-a</span>). Elas são baixadas de novo quando precisar.</span>
          </label>
          <Alert type="info" showIcon title="Volumes (bancos de dados e arquivos dos contêineres) nunca são apagados. Depois, use “Compactar disco” para o Windows recuperar o espaço." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Limpando o Docker", "O Docker está apagando o que não é usado…");
    let freed = "";
    try { freed = await api.DockerPrune(all); } catch (e) { busy.close(); showError("O Docker não foi limpo", e); return; }
    busy.close();
    toast("Docker limpo: " + freed + " liberados dentro do disco virtual. Use “Compactar disco” para devolver ao Windows.", "ok");
    load();
  }, [confirm, busy, showError, toast, load]);

  const hiber = useCallback(async (mode: "off" | "reduced" | "full") => {
    const text = {
      off: { t: "Desligar a hibernação?", b: "O arquivo hiberfil.sys é apagado pelo Windows e o espaço volta na hora. A opção Hibernar e a Inicialização Rápida deixam de funcionar.", ok: "Desligar" },
      reduced: { t: "Reduzir o arquivo de hibernação?", b: "O arquivo fica menor e a Inicialização Rápida continua funcionando; só a opção Hibernar do menu Iniciar some.", ok: "Reduzir" },
      full: { t: "Ligar a hibernação completa?", b: "O Windows volta a reservar no disco uma parte do tamanho da memória RAM; Hibernar e a Inicialização Rápida voltam a funcionar.", ok: "Ligar" },
    }[mode];
    const ok = await confirm({ title: text.t, okText: text.ok + " (pede administrador)", content: <><p>{text.b}</p><p className="small muted">Usa o <span className="mono">powercfg</span> do Windows. Dá para voltar atrás a qualquer momento por aqui.</p></> });
    if (!ok) return;
    busy.open("Hibernação", "Aprove o aviso de administrador do Windows…");
    try { await api.SetHibernation(mode); } catch (e) { busy.close(); showError("A hibernação não foi alterada", e); return; }
    busy.close();
    toast("Hibernação " + { off: "desligada", reduced: "reduzida", full: "ligada" }[mode] + ".", "ok");
    load();
  }, [confirm, busy, showError, toast, load]);

  const header = <PageHeader view="system" actions={<Button data-hotkey="refresh" icon={<ReloadOutlined />} loading={loading} onClick={() => load(true)}>Medir de novo</Button>} />;
  if (!scan) return <>{header}<Section><Skeleton active paragraph={{ rows: 8 }} /></Section>{busy.node}</>;

  const usedPct = scan.capacity ? ((scan.capacity - scan.free) / scan.capacity) * 100 : 0;
  return (
    <>
      {header}
      <Kpis items={[
        { icon: <HddOutlined />, tone: usedPct > 90 ? "danger" : undefined, label: "Espaço livre em " + scan.drive, value: fmtBytes(scan.free), sub: <Progress percent={Math.round(usedPct)} size="small" showInfo={false} status={usedPct > 90 ? "exception" : "normal"} style={{ width: 160, margin: 0 }} />, big: true },
        { icon: <ClearOutlined />, label: "Limpeza de Disco (selecionado)", value: fmtBytes(estimate), sub: unknownChosen ? "+ " + plural(unknownChosen, "categoria", "categorias") + " que o Windows mede na hora" : "estimativa medida pelo Raio-X" },
        { icon: <DatabaseOutlined />, label: "Grandes consumidores", value: fmtBytes(bigTotal), sub: "WSL, Docker e hibernação" },
        { icon: <ClockCircleOutlined />, label: "Medido em", value: fmtDuration(scan.durationMs), sub: "somente leitura" },
      ]} />

      <Section
        title="Limpeza de Disco do Windows"
        sub="O Raio-X mede e explica; quem apaga é a ferramenta oficial do Windows (cleanmgr e DISM), com permissão de administrador pedida só na hora."
        extra={<Space><Button size="small" onClick={() => setSel(new Set(cats.filter((c) => c.recommended).map((c) => c.id)))}>Recomendados</Button><Button size="small" onClick={() => setSel(new Set())}>Nenhum</Button></Space>}>
        <div className="sys-list">
          {cats.map((c) => <CategoryRow key={c.id} c={c} checked={sel.has(c.id)} onToggle={(on) => toggle(c.id, on)} onExplore={c.folder && c.total > 0 ? () => openExplore(c) : undefined} />)}
        </div>
        <Alert style={{ marginTop: 14 }} type="info" showIcon icon={<InfoCircleOutlined />} title="Ficam de fora de propósito"
          description={<ul style={{ margin: 0, paddingLeft: 18 }}>{(scan.excluded || []).map((x) => <li key={x}>{x}</li>)}</ul>} />
        <Flex justify="flex-end" align="center" gap={12} style={{ marginTop: 14 }} wrap>
          <Text type="secondary">{chosen.length ? <>{plural(chosen.length, "categoria escolhida", "categorias escolhidas")} · cerca de <b>{fmtBytes(estimate)}</b>{unknownChosen ? " + o que o Windows calcular" : ""}</> : "Escolha o que limpar"}</Text>
          <Button type="primary" icon={<ClearOutlined />} disabled={!chosen.length} onClick={runCleanup}>Limpar selecionados (pede administrador)</Button>
        </Flex>
      </Section>

      <Section title="Grandes consumidores" sub="Não são lixo: são discos virtuais e arquivos do sistema que crescem com o tempo. Cada ação mostra o que vai acontecer antes e usa a ferramenta oficial do Windows ou do Docker.">
        <div className="consumer-grid">
          {consumers.map((c) => (
            <div key={c.id} className="consumer">
              <Flex gap={12} align="flex-start">
                <span className="consumer-ico">{KIND_ICON[c.kind] || <DatabaseOutlined />}</span>
                <div style={{ flex: 1, minWidth: 0 }}>
                  <Flex justify="space-between" gap={8} align="baseline" wrap>
                    <b>{c.name}</b>
                    <span className="kpi-value" style={{ fontSize: 20 }}>{c.size ? fmtBytes(c.size) : "—"}</span>
                  </Flex>
                  {c.path && <Flex align="center" gap={4}><span className="mono small muted" style={{ minWidth: 0 }}>{c.path}</span><PathActions path={c.path} kind="file" /></Flex>}
                  <div className="small" style={{ marginTop: 4 }}>{c.detail}</div>
                  {c.note && <div className="small muted" style={{ marginTop: 4 }}>{c.note}</div>}
                  {c.docker && (
                    c.docker.running ? (
                      <div className="small" style={{ marginTop: 8 }}>
                        <b>Dentro do Docker:</b> {fmtBytes(c.docker.reclaimable)} podem ser liberados
                        <div className="docker-df">{(c.docker.rows || []).map((r) => <span key={r.type}>{r.type}: {fmtBytes(r.size)} <span className="muted">({r.total}, {r.active} em uso)</span></span>)}</div>
                      </div>
                    ) : <div className="small warn-text" style={{ marginTop: 6 }}><WarningOutlined /> {c.docker.note}</div>
                  )}
                  <Space wrap style={{ marginTop: 10 }}>
                    {(c.actions || []).includes("compact") && <Button size="small" icon={<CompressOutlined />} onClick={() => compact(c)}>Compactar disco</Button>}
                    {(c.actions || []).includes("prune") && (
                      <Tooltip title={c.docker?.running ? undefined : "Abra o Docker Desktop e clique em Medir de novo"}>
                        <Button size="small" icon={<ClearOutlined />} disabled={!c.docker?.running} onClick={() => prune(c)}>Limpar Docker…</Button>
                      </Tooltip>
                    )}
                    {(c.actions || []).includes("hiber-reduced") && <Button size="small" onClick={() => hiber("reduced")}>Reduzir</Button>}
                    {(c.actions || []).includes("hiber-off") && <Button size="small" onClick={() => hiber("off")}>Desligar hibernação</Button>}
                    {(c.actions || []).includes("hiber-full") && <Button size="small" onClick={() => hiber("full")}>{c.state === "off" ? "Ligar hibernação" : "Voltar ao completo"}</Button>}
                    {c.kind === "pagefile" && <Tag variant="filled">Apenas informativo</Tag>}
                  </Space>
                </div>
              </Flex>
            </div>
          ))}
        </div>
        {consumers.length === 0 && <Text type="secondary">Nenhum grande consumidor encontrado.</Text>}
      </Section>
      <RestorePointsSection />
      <Modal open={!!explore} width={1100} footer={null} onCancel={() => setExplore(null)} destroyOnHidden
        title={<>O que ocupa: {explore?.cat.name} <Text type="secondary" style={{ fontSize: 13, fontWeight: 400 }}>· somente leitura</Text></>}>
        {explore && <ExplorePanel {...explore} />}
      </Modal>
      {busy.node}
    </>
  );
}

function ExplorePanel({ cat, data, error }: { cat: SysCategory; data?: SysExplore; error?: string }) {
  const cols = useMemo<ColDef<SysEntry>[]>(() => {
    const older = !!data?.olderOnly;
    return [
      {
        headerName: "Item", field: "name", flex: 3, minWidth: 260, wrapText: true, autoHeight: true,
        cellRenderer: (p: { data: SysEntry }) => (
          <div className="cell-2">
            <span>{p.data.isDir ? <FolderOutlined /> : <FileOutlined />} <b>{p.data.name}</b>{p.data.denied && <Tooltip title="Parte desta pasta só pode ser lida com administrador: o tamanho real pode ser maior."><WarningOutlined className="warn-text" style={{ marginLeft: 6 }} /></Tooltip>}</span>
            <div className="sub mono dest-rel">{p.data.root}</div>
          </div>
        ),
      },
      { headerName: "Tamanho", field: "size", width: 120, type: "rightAligned", sort: "desc", valueFormatter: (p) => fmtBytes(p.value) },
      ...(older ? [{
        headerName: "Sem uso há " + data!.ageDays + "+ dias", field: "old", width: 165, type: "rightAligned",
        headerTooltip: "É isto que a Limpeza de Disco apaga. O resto foi usado há pouco e fica.",
        cellRenderer: (p: { data: SysEntry }) => (p.data.old > 0 ? <b>{fmtBytes(p.data.old)}</b> : <span className="faint">—</span>),
      } as ColDef<SysEntry>, ...((data!.kept || 0) > 0 ? [{
        headerName: "Sem uso, mas fica", field: "kept", width: 150, type: "rightAligned",
        headerTooltip: `Arquivos ${data!.keptWhy} sem uso há ${data!.ageDays}+ dias. A Limpeza de Disco não apaga esses arquivos.`,
        cellRenderer: (p: { data: SysEntry }) => (p.data.kept > 0 ? <span className="warn-text">{fmtBytes(p.data.kept)}</span> : <span className="faint">—</span>),
      } as ColDef<SysEntry>] : [])] : []),
      { headerName: "Arquivos", field: "files", width: 105, type: "rightAligned", valueFormatter: (p) => nf.format(p.value || 0) },
      {
        headerName: "Último uso", field: "lastUse", width: 150,
        cellRenderer: (p: { data: SysEntry }) => (p.data.lastUse ? <div className="cell-2">{relDays(p.data.lastUse)}<div className="sub">{fmtDate(p.data.lastUse, true)}</div></div> : <span className="faint">—</span>),
      },
      { headerName: "", colId: "act", width: 80, sortable: false, cellRenderer: (p: { data: SysEntry }) => <PathActions path={p.data.path} kind={p.data.isDir ? "dir" : "file"} /> },
    ];
  }, [data]);

  if (error) return <Alert type="warning" showIcon title="Não deu para ver o conteúdo" description={error} />;
  if (!data) return <Flex vertical align="center" gap={12} style={{ padding: "48px 0" }}><Spin size="large" /><Text type="secondary">Lendo as pastas de {cat.name.toLowerCase()}…</Text></Flex>;

  const roots = data.roots || [];
  return (
    <>
      <Kpis card={false} items={[
        { label: "Ocupa", value: fmtBytes(data.size), sub: plural(data.files, "arquivo", "arquivos") },
        ...(data.olderOnly ? [
          { label: "Sem uso há mais de " + data.ageDays + " dias", value: fmtBytes(data.old), sub: "é o que a Limpeza de Disco apaga" },
          ...(data.kept > 0 ? [{ label: "Sem uso, mas fica", value: fmtBytes(data.kept), sub: `arquivos ${data.keptWhy}: ela não apaga` }] : []),
          { label: "Usado há pouco", value: fmtBytes(data.size - data.old - data.kept), sub: "fica (pode estar em uso agora)" },
        ] : []),
        { label: "Lido em", value: fmtDuration(data.durationMs), sub: plural(roots.length, "pasta", "pastas") },
      ]} />
      <div className="explore-roots">
        {roots.map((r) => (
          <Flex key={r.path} align="center" gap={8} wrap>
            <FolderOutlined className="muted" />
            <span className="mono small">{r.path}</span>
            {r.missing ? <Text type="secondary" className="small">não existe neste PC</Text>
              : <Text type="secondary" className="small">{fmtBytes(r.size)} · {plural(r.files, "arquivo", "arquivos")}</Text>}
            {r.denied && <Text className="small warn-text"><WarningOutlined /> parte só pode ser lida com administrador</Text>}
            {!r.missing && <PathActions path={r.path} kind="dir" />}
          </Flex>
        ))}
      </div>
      {(data.entries || []).length === 0
        ? <Alert type="info" showIcon title="Nada encontrado nas pastas desta categoria que o Raio-X consegue ler." />
        : <Grid<SysEntry> rowData={data.entries} columnDefs={cols} getRowId={(p) => p.data.path} height={400} />}
      <Text type="secondary" className="small" style={{ display: "block", marginTop: 10 }}>
        <InfoCircleOutlined /> {data.hidden > 0 ? <>Mais {plural(data.hidden, "item pequeno", "itens pequenos")} ({fmtBytes(data.hiddenSize)}) ficaram fora da lista. </> : null}
        Nada é apagado aqui. Para limpar, feche esta janela, deixe a categoria marcada e use <b>Limpar selecionados</b>: quem apaga é a Limpeza de Disco do Windows.
      </Text>
    </>
  );
}

function CategoryRow({ c, checked, onToggle, onExplore }: { c: SysCategory; checked: boolean; onToggle: (on: boolean) => void; onExplore?: () => void }) {
  const empty = c.sizeKnown && c.size === 0;
  return (
    <label className={"sys-row" + (checked ? " on" : "")}>
      <Checkbox checked={checked} onChange={(e) => onToggle(e.target.checked)} />
      <div className="sys-main">
        <div>
          <b>{c.name}</b>
          {c.recommended && <Tag color="success" variant="filled" style={{ marginLeft: 8 }}>Recomendado</Tag>}
          {c.slow && <Tag variant="filled" style={{ marginLeft: 8 }}>Demorado</Tag>}
          {c.warning && <Tooltip title={c.warning}><Tag color="warning" icon={<WarningOutlined />} variant="filled" style={{ marginLeft: 8 }}>Atenção</Tag></Tooltip>}
        </div>
        <div className="small muted">{c.description}</div>
        {c.note && <div className="small" style={{ marginTop: 2 }}>{c.note}</div>}
        {c.warning && checked && <div className="small warn-text" style={{ marginTop: 2 }}><WarningOutlined /> {c.warning}</div>}
      </div>
      <div className="sys-size">
        {c.sizeKnown ? <b className={empty ? "faint" : undefined}>{empty ? "vazio" : fmtBytes(c.size)}</b> : <Tooltip title="Só o Windows consegue medir; ele calcula na hora da limpeza."><span className="faint">Windows calcula</span></Tooltip>}
        {c.sizeKnown && c.total > c.size && <div className="small muted">de {fmtBytes(c.total)}</div>}
        {c.files > 0 && <div className="small faint">{nf.format(c.files)} arq.</div>}
        {onExplore && <div className="sys-explore"><Button type="link" size="small" icon={<SearchOutlined />} onClick={(e) => { e.preventDefault(); onExplore(); }}>Ver o que ocupa</Button></div>}
      </div>
    </label>
  );
}
