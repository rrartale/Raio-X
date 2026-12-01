import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Button, Card, Checkbox, Col, Flex, Input, Row, Select, Table, Tag, Tooltip, Typography } from "antd";
import { CheckCircleOutlined, CopyOutlined, DeleteOutlined, InfoCircleOutlined, SafetyOutlined, SearchOutlined } from "@ant-design/icons";
import { api, onEvent, type DupCleanResult, type DupFile, type DupFindProgress, type DupGroup, type DupScanResult } from "../api";
import { PageHeader } from "../Shell";
import { ActionBar, EmptyState, Kpis, PathActions, PathPicker, Section } from "../components/common";
import { fmtBytes, fmtDate, nf, norm, plural } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";
import { BinCard } from "./RepoView";

const PATH_KEY = "raiox.dups.path";
const MIN_KEY = "raiox.dups.min";
const KB = 1024, MB = 1024 * KB;
const MIN_SIZES = [
  { value: 100 * KB, label: "100 KB ou mais" },
  { value: MB, label: "1 MB ou mais" },
  { value: 10 * MB, label: "10 MB ou mais" },
  { value: 100 * MB, label: "100 MB ou mais" },
];

/** Arquivos que ainda estão no disco (os enviados saem das contas). */
const alive = (g: DupGroup) => (g.files || []).filter((f) => !f.sent);

/** Cópias que dá para mandar: todas as livres menos a que fica. */
const copiesOf = (g: DupGroup) => alive(g).filter((f) => f.selectable && !f.keep);

/** Pelo menos um arquivo de cada grupo tem que ficar sem marcar. */
export function canSelect(g: DupGroup, sel: Set<string>, id: string): boolean {
  const left = alive(g).filter((f) => f.id !== id && !sel.has(f.id));
  return left.length > 0;
}

/** Arquivos repetidos: procura (só lendo) e manda as cópias escolhidas para a Lixeira. */
export function DupView() {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [path, setPath] = useState(() => localStorage.getItem(PATH_KEY) || "");
  const [minSize, setMinSize] = useState(() => Number(localStorage.getItem(MIN_KEY)) || MB);
  const [result, setResult] = useState<DupScanResult | null>(null);
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [q, setQ] = useState("");

  useEffect(() => onEvent<DupFindProgress>("dupfind:progress", (p) => busy.update(
    p.phase === "list"
      ? <>Somente leitura. Listando arquivos…<br /><b>{nf.format(p.files)}</b> arquivos vistos</>
      : <>Somente leitura. Comparando o conteúdo dos arquivos do mesmo tamanho…<br /><b>{nf.format(p.done)}</b> de {nf.format(p.total)} · {fmtBytes(p.bytes)} lidos<div className="mono small faint" style={{ marginTop: 6, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{p.file}</div></>,
    p.phase === "list" || !p.total ? undefined : Math.round((p.done / p.total) * 100),
  )), [busy]);

  const find = useCallback(async (p: string) => {
    const folder = (p || "").trim();
    if (!folder) { showError("Informe uma pasta", "Digite o caminho ou clique em Escolher pasta."); return; }
    localStorage.setItem(PATH_KEY, folder);
    localStorage.setItem(MIN_KEY, String(minSize));
    busy.open("Procurando arquivos repetidos", "Somente leitura. Primeiro lista os arquivos, depois compara o conteúdo.", () => { api.CancelDuplicateFiles(); toast("Cancelando a busca…"); });
    try {
      const r = await api.FindDuplicateFiles(folder, minSize);
      setResult(r); setSel(new Set()); setQ("");
      const n = (r.groups || []).length;
      toast(r.cancelled ? "Busca cancelada: resultado parcial." : n ? plural(n, "grupo de arquivos repetidos", "grupos de arquivos repetidos") + "." : "Nenhum arquivo repetido.", r.cancelled ? "info" : "ok");
    } catch (e) { showError("Não foi possível procurar", e); } finally { busy.close(); }
  }, [busy, minSize, showError, toast]);

  const groups = useMemo(() => (result?.groups || []).filter((g) => alive(g).length > 1), [result]);
  const shown = useMemo(() => {
    const f = norm(q);
    return f ? groups.filter((g) => (g.files || []).some((x) => norm(x.rel || x.path).includes(f))) : groups;
  }, [groups, q]);
  const byId = useMemo(() => {
    const m = new Map<string, { g: DupGroup; f: DupFile }>();
    for (const g of groups) for (const f of g.files || []) m.set(f.id, { g, f });
    return m;
  }, [groups]);
  const wasted = groups.reduce((s, g) => s + g.size * (alive(g).length - 1), 0);
  const copies = groups.reduce((s, g) => s + alive(g).length - 1, 0);
  const chosen = [...sel].map((id) => byId.get(id)).filter((x): x is { g: DupGroup; f: DupFile } => !!x && x.f.selectable && !x.f.sent);
  const chosenBytes = chosen.reduce((s, x) => s + x.g.size, 0);

  const toggle = (g: DupGroup, f: DupFile, on: boolean) => {
    if (on && !canSelect(g, sel, f.id)) { toast("Pelo menos um arquivo de cada grupo fica. Desmarque outro antes."); return; }
    setSel((s) => { const n = new Set(s); if (on) n.add(f.id); else n.delete(f.id); return n; });
  };
  const selectCopies = () => {
    const ids = shown.flatMap((g) => copiesOf(g).map((f) => f.id));
    setSel(new Set(ids));
    toast(ids.length ? plural(ids.length, "cópia selecionada", "cópias selecionadas") + " (em cada grupo, fica a marcada com “fica”)." : "Nenhuma cópia para selecionar com os filtros atuais.");
  };

  const finish = useCallback((r: DupScanResult, res: DupCleanResult) => {
    setResult({ ...r, bin: res.bin, groups: res.groups || r.groups });
    setSel(new Set());
    const preserved = res.preserved || [];
    info({
      title: "Cópias enviadas", width: 760,
      extra: <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin().catch((e) => showError("Não foi possível abrir a Lixeira", e))}>Abrir Lixeira</Button>,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Enviados à Lixeira", value: nf.format((res.sent || []).length), sub: fmtBytes(res.freed) + " a liberar ao esvaziar a Lixeira", big: true },
            { label: "Mantidos", value: nf.format(preserved.length) },
          ]} />
          {preserved.length > 0 && <><Typography.Title level={5}>Mantidos e motivos</Typography.Title><div className="result-list">{preserved.map((x) => <div key={x.path}><span className="mono">{x.path}</span><div className="small warn-text">{x.reason}</div></div>)}</div></>}
          <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>O espaço só volta quando a Lixeira for esvaziada. A operação fica no <b>Histórico e desfazer</b>; para restaurar, use a Lixeira.</>} />
        </>
      ),
    });
  }, [info, showError]);

  const trash = useCallback(async () => {
    if (!result || !chosen.length) return;
    const ok = await confirm({
      title: "Confirmar envio à Lixeira", okText: "Mandar " + plural(chosen.length, "cópia", "cópias") + " para a Lixeira", danger: true, width: 820,
      content: (
        <>
          <p>Os arquivos abaixo têm uma cópia com <b>exatamente o mesmo conteúdo</b>, que continua no lugar. Eles vão para a <b>Lixeira do Windows</b> ({fmtBytes(chosenBytes)}); dá para restaurar de lá.</p>
          <div className="result-list">{chosen.slice(0, 200).map(({ g, f }) => <div key={f.id}><span className="mono">{f.rel || f.path}</span> <span className="muted">· {fmtBytes(g.size)}</span></div>)}{chosen.length > 200 && <div>… e mais {nf.format(chosen.length - 200)}</div>}</div>
          <Alert type="info" showIcon style={{ marginTop: 8 }} title="Antes do envio, o conteúdo de cada arquivo e da cópia que fica é comparado de novo. Se algo mudou, o arquivo fica onde está." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Enviando à Lixeira", "Conferindo e enviando " + plural(chosen.length, "arquivo", "arquivos") + "…");
    let res;
    try { res = await api.TrashDuplicateFiles(result.id, chosen.map((x) => x.f.id)); } catch (e) { busy.close(); showError("Os arquivos não foram enviados", e); return; }
    busy.close();
    finish(result, res);
  }, [result, chosen, chosenBytes, confirm, busy, showError, finish]);

  const fileRow = (g: DupGroup, f: DupFile) => (
    <Flex key={f.id} gap={8} align="center" className="dup-file">
      <Checkbox checked={sel.has(f.id)} disabled={!f.selectable} aria-label={"Marcar " + (f.rel || f.path)} onChange={(e) => toggle(g, f, e.target.checked)} />
      <span className="mono" style={{ flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }} title={f.path}>{f.rel || f.path}</span>
      {f.keep && <Tooltip title="Sugestão do Raio-X para ficar: nome sem marca de cópia, o mais antigo ou o de caminho mais curto."><Tag color="green">fica</Tag></Tooltip>}
      {!f.selectable && <Tooltip title={f.reason}><Tag>Protegido</Tag></Tooltip>}
      <span className="muted small" style={{ width: 92, textAlign: "right" }}>{fmtDate(f.mod)}</span>
      <PathActions path={f.path} kind="file" />
    </Flex>
  );

  return (
    <>
      <PageHeader view="dups" />

      <Section title="Onde procurar" sub="Escolha uma pasta (Downloads, Documentos, Imagens…) ou uma unidade inteira. A busca só lê; nada muda até você confirmar.">
        <PathPicker value={path} onChange={setPath} placeholder="Ex.: C:\Users\voce\Downloads ou D:\" actionLabel="Procurar arquivos repetidos" onAction={find}
          extra={<Select value={minSize} onChange={setMinSize} options={MIN_SIZES} style={{ width: 170 }} aria-label="Tamanho mínimo dos arquivos" />} />
      </Section>

      {!result && (
        <Section>
          <EmptyState icon={<CopyOutlined style={{ fontSize: 40 }} />} text={<>
            Encontra arquivos com <b>exatamente o mesmo conteúdo</b>, mesmo com nomes diferentes: fotos, vídeos, instaladores e documentos baixados mais de uma vez.
            Primeiro compara o tamanho, depois o conteúdo. Arquivos só na nuvem (OneDrive) não são lidos, para não serem baixados.
          </>} />
        </Section>
      )}

      {result && (
        <>
          {result.cancelled && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Resultado parcial" description="A busca foi cancelada; podem existir mais arquivos repetidos." />}
          {result.truncated && <Alert type="info" showIcon style={{ marginBottom: 16 }} title="Lista limitada a 20.000 grupos" description="Aparecem os que mais ocupam. Depois de enviar estes, procure de novo para ver o resto." />}
          <Row gutter={16}>
            <Col xs={24} xl={16}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <Kpis card={false} items={[
                  { label: "Dá para liberar", value: fmtBytes(wasted), sub: "mandando todas as cópias e deixando um de cada", big: true },
                  { label: "Grupos de repetidos", value: nf.format(groups.length) },
                  { label: "Cópias", value: nf.format(copies) },
                ]} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "16px 0 0" }}>
                  <InfoCircleOutlined /> {nf.format(result.files)} arquivos vistos em {(result.durationMs / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} s em <span className="mono">{result.root}</span>, a partir de {fmtBytes(result.minSize)}
                  {" "}· {fmtBytes(result.readBytes)} lidos para comparar
                  {result.cloudOnly > 0 && <> · {plural(result.cloudOnly, "arquivo só na nuvem não foi lido", "arquivos só na nuvem não foram lidos")}</>}
                  {result.hardLinks > 0 && <> · {plural(result.hardLinks, "hard link (mesmo arquivo, outro nome) não contou", "hard links (mesmo arquivo, outro nome) não contaram")}</>}
                  {result.skipped > 0 && <> · {plural(result.skipped, "pasta de controle, de dependências ou link foi pulada", "pastas de controle, de dependências ou links foram pulados")}</>}
                  {result.denied > 0 && <> · {plural(result.denied, "item sem acesso", "itens sem acesso")}</>}.
                </Typography.Paragraph>
              </Card>
            </Col>
            <Col xs={24} xl={8}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <BinCard bin={result.bin} extra={chosenBytes} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "12px 0 0" }}>
                  <InfoCircleOutlined /> O espaço volta quando a Lixeira for esvaziada.
                </Typography.Paragraph>
              </Card>
            </Col>
          </Row>

          <Section title="Arquivos repetidos" sub="Os grupos que mais ocupam vêm primeiro. Nada vem marcado; em cada grupo, pelo menos um arquivo sempre fica.">
            <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
              <Input data-hotkey="search" allowClear prefix={<SearchOutlined />} placeholder="Procurar no caminho" value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 260 }} />
              <Button icon={<SafetyOutlined />} onClick={selectCopies}>Selecionar as cópias</Button>
              <Button type="text" onClick={() => setSel(new Set())}>Limpar seleção</Button>
            </Flex>
            {!groups.length ? <EmptyState icon={<CheckCircleOutlined />} text="Nenhum arquivo repetido aqui." /> : (
              <Table<DupGroup> size="small" rowKey="id" dataSource={shown} showHeader={false}
                pagination={shown.length > 20 ? { pageSize: 20, size: "small", showSizeChanger: false } : false}
                columns={[{
                  key: "g", render: (_: unknown, g) => (
                    <div>
                      <Flex gap={8} align="baseline" wrap style={{ marginBottom: 6 }}>
                        <b>{plural(alive(g).length, "arquivo igual", "arquivos iguais")}</b>
                        <span className="muted">· {fmtBytes(g.size)} cada</span>
                        {g.ext && <Tag>{g.ext}</Tag>}
                        <span className="muted">· {fmtBytes(g.size * (alive(g).length - 1))} em cópias</span>
                      </Flex>
                      {alive(g).map((f) => fileRow(g, f))}
                    </div>
                  ),
                }]} />
            )}
          </Section>

          <ActionBar note={<><InfoCircleOutlined /> O conteúdo é comparado de novo antes do envio. Tudo vai para a Lixeira e fica no Histórico.</>}>
            <Button danger type="primary" size="large" icon={<DeleteOutlined />} disabled={!chosen.length || !result.bin.available} onClick={trash}>
              {chosen.length ? "Mandar " + plural(chosen.length, "cópia", "cópias") + " (" + fmtBytes(chosenBytes) + ") para a Lixeira" : "Selecione cópias para mandar à Lixeira"}
            </Button>
          </ActionBar>
        </>
      )}
      {busy.node}
    </>
  );
}
