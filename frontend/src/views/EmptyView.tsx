import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Button, Card, Col, Flex, Input, Row, Table, Tag, Tooltip, Typography } from "antd";
import { CheckCircleOutlined, ClockCircleOutlined, DeleteOutlined, FolderOutlined, InfoCircleOutlined, SafetyOutlined, SearchOutlined } from "@ant-design/icons";
import { api, onEvent, type EmptyCleanResult, type EmptyDir, type EmptyScanResult } from "../api";
import { PageHeader } from "../Shell";
import { ActionBar, EmptyState, Kpis, PathActions, PathPicker, Section } from "../components/common";
import { fmtDate, nf, norm, plural, relDays } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";
import { BinCard } from "./RepoView";

const PATH_KEY = "raiox.empty.path";

/** Pastas vazias: procura (só lendo) e manda as escolhidas para a Lixeira. */
export function EmptyView() {
  const { toast, showError, confirm, info } = useUi();
  const busy = useBusy();
  const [path, setPath] = useState(() => localStorage.getItem(PATH_KEY) || "");
  const [result, setResult] = useState<EmptyScanResult | null>(null);
  const [sel, setSel] = useState<string[]>([]);
  const [q, setQ] = useState("");

  useEffect(() => onEvent<number>("empty:progress", (dirs) => busy.update(<>Somente leitura. Links e junctions não são seguidos.<br /><b>{nf.format(dirs)}</b> pastas lidas…</>)), [busy]);

  const find = useCallback(async (p: string) => {
    const folder = (p || "").trim();
    if (!folder) { showError("Informe uma pasta", "Digite o caminho ou clique em Escolher pasta."); return; }
    localStorage.setItem(PATH_KEY, folder);
    busy.open("Procurando pastas vazias", "Somente leitura. Links e junctions não são seguidos.", () => { api.CancelEmptyFolders(); toast("Cancelando a busca…"); });
    try {
      const r = await api.FindEmptyFolders(folder);
      setResult(r); setSel([]); setQ("");
      const n = (r.items || []).length;
      toast(r.cancelled ? "Busca cancelada: resultado parcial." : n ? plural(n, "pasta vazia encontrada", "pastas vazias encontradas") + "." : "Nenhuma pasta vazia.", r.cancelled ? "info" : "ok");
    } catch (e) { showError("Não foi possível procurar", e); } finally { busy.close(); }
  }, [busy, showError, toast]);

  const items = useMemo(() => (result?.items || []).filter((i) => !i.sent), [result]);
  const shown = useMemo(() => { const f = norm(q); return f ? items.filter((i) => norm(i.rel).includes(f)) : items; }, [items, q]);
  const old = items.filter((i) => i.selectable && !i.recent);
  const nested = items.reduce((s, i) => s + i.nested + 1, 0);

  const selectOld = () => {
    const ids = shown.filter((i) => i.selectable && !i.recent).map((i) => i.id);
    setSel(ids);
    toast(ids.length ? plural(ids.length, "pasta selecionada", "pastas selecionadas") + "." : "Nenhuma pasta antiga com os filtros atuais.");
  };

  const finish = useCallback((r: EmptyScanResult, res: EmptyCleanResult) => {
    // A lista volta inteira do app: já com as enviadas marcadas e com as
    // pastas de cima que ficaram vazias (essas já vêm selecionadas).
    const fresh = (res.nowEmpty || []).filter((i) => i.selectable);
    setResult({ ...r, bin: res.bin, items: res.items || r.items });
    setSel(fresh.map((i) => i.id));
    const preserved = res.preserved || [];
    info({
      title: "Pastas vazias enviadas", width: 760,
      extra: <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin().catch((e) => showError("Não foi possível abrir a Lixeira", e))}>Abrir Lixeira</Button>,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Enviadas à Lixeira", value: nf.format((res.sent || []).length), sub: plural(res.folders, "pasta no total", "pastas no total"), big: true },
            { label: "Mantidas", value: nf.format(preserved.length) },
          ]} />
          {fresh.length > 0 && (
            <Alert type="success" showIcon style={{ marginBottom: 12 }}
              title={plural(fresh.length, "pasta ficou vazia agora", "pastas ficaram vazias agora")}
              description={<>
                <div className="result-list" style={{ margin: "6px 0" }}>{fresh.map((i) => <div key={i.id} className="mono">{i.rel}</div>)}</div>
                Com o envio, {fresh.length === 1 ? "esta pasta ficou" : "estas pastas ficaram"} sem nada dentro. {fresh.length === 1 ? "Ela já está marcada" : "Elas já estão marcadas"} na lista: se quiser, clique de novo em mandar para a Lixeira.
              </>} />
          )}
          {preserved.length > 0 && <><Typography.Title level={5}>Mantidas e motivos</Typography.Title><div className="result-list">{preserved.map((x) => <div key={x.path}><span className="mono">{x.path}</span><div className="small warn-text">{x.reason}</div></div>)}</div></>}
          <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>Pastas vazias não ocupam espaço; a limpeza só organiza. A operação fica no <b>Histórico e desfazer</b>; para restaurar, use a Lixeira.</>} />
        </>
      ),
    });
  }, [info, showError]);

  const trash = useCallback(async () => {
    if (!result) return;
    const list = items.filter((i) => sel.includes(i.id) && i.selectable);
    if (!list.length) return;
    const ok = await confirm({
      title: "Confirmar envio à Lixeira", okText: "Mandar " + plural(list.length, "pasta", "pastas") + " para a Lixeira", danger: true, width: 780,
      content: (
        <>
          <p>As pastas abaixo estão vazias (nenhum arquivo dentro, em nenhum nível) e vão para a <b>Lixeira do Windows</b>. Dá para restaurar pela Lixeira.</p>
          <div className="result-list">{list.slice(0, 200).map((i) => <div key={i.id}><span className="mono">{i.rel}</span>{i.nested > 0 && <span className="muted"> · com {plural(i.nested, "subpasta vazia", "subpastas vazias")}</span>}</div>)}{list.length > 200 && <div>… e mais {nf.format(list.length - 200)}</div>}</div>
          {list.some((i) => i.recent) && <Alert type="warning" showIcon style={{ marginTop: 8 }} title={"Algumas foram alteradas nos últimos 7 dias: um programa pode estar usando. Se ele precisar, cria de novo."} />}
          <Alert type="info" showIcon style={{ marginTop: 8 }} title="Cada pasta é conferida de novo logo antes do envio. Se aparecer um arquivo dentro, ela fica onde está." />
        </>
      ),
    });
    if (!ok) return;
    busy.open("Enviando à Lixeira", "Conferindo e enviando " + plural(list.length, "pasta", "pastas") + "…");
    let res;
    try { res = await api.TrashEmptyFolders(result.id, list.map((i) => i.id)); } catch (e) { busy.close(); showError("As pastas não foram enviadas", e); return; }
    busy.close();
    finish(result, res);
  }, [result, items, sel, confirm, busy, showError, finish]);

  return (
    <>
      <PageHeader view="empty" />

      <Section title="Pasta para procurar" sub="Escolha uma pasta de trabalho, como Downloads, Documentos ou D:\Projetos. A busca só lê; nada muda até você confirmar.">
        <PathPicker value={path} onChange={setPath} placeholder="Ex.: C:\Users\voce\Downloads" actionLabel="Procurar pastas vazias" onAction={find} />
      </Section>

      {!result && (
        <Section>
          <EmptyState icon={<FolderOutlined style={{ fontSize: 40 }} />} text={<>
            Encontra pastas sem nenhum arquivo dentro (nem nas subpastas). Uma árvore inteira de pastas vazias aparece como um item só.
            Pastas de controle (<span className="mono">.git</span>, <span className="mono">.svn</span>), pastas do Windows (Documentos, Imagens…), pastas ocultas do sistema e links nunca entram.
          </>} />
        </Section>
      )}

      {result && (
        <>
          {result.cancelled && <Alert type="warning" showIcon style={{ marginBottom: 16 }} title="Resultado parcial" description="A busca foi cancelada; podem existir mais pastas vazias." />}
          {result.truncated && <Alert type="info" showIcon style={{ marginBottom: 16 }} title="Lista limitada a 20.000 pastas" description="Depois de enviar estas, procure de novo para ver o resto." />}
          <Row gutter={16}>
            <Col xs={24} xl={16}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <Kpis card={false} items={[
                  { label: "Pastas vazias", value: nf.format(items.length), sub: plural(nested, "pasta no total, contando as de dentro", "pastas no total, contando as de dentro"), big: true },
                  { label: "Sem alteração há 7 dias ou mais", value: nf.format(old.length) },
                  { label: "Alteradas há pouco", value: nf.format(items.filter((i) => i.recent).length), sub: "podem estar em uso" },
                ]} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "16px 0 0" }}>
                  <InfoCircleOutlined /> {nf.format(result.dirs)} pastas lidas em {(result.durationMs / 1000).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} s em <span className="mono">{result.root}</span>
                  {result.skipped > 0 && <> · {plural(result.skipped, "pasta de controle, do sistema ou link foi pulada", "pastas de controle, do sistema ou links foram puladas")}</>}
                  {result.denied > 0 && <> · {plural(result.denied, "pasta sem acesso", "pastas sem acesso")}</>}.
                </Typography.Paragraph>
              </Card>
            </Col>
            <Col xs={24} xl={8}>
              <Card style={{ marginBottom: 16, height: "calc(100% - 16px)" }}>
                <BinCard bin={result.bin} extra={0} />
                <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "12px 0 0" }}>
                  <InfoCircleOutlined /> Pastas vazias não ocupam espaço: a limpeza só organiza.
                </Typography.Paragraph>
              </Card>
            </Col>
          </Row>

          <Section title="Pastas encontradas" sub="Nada vem marcado. As alteradas nos últimos 7 dias ficam fora de “Selecionar as antigas”.">
            <Flex gap={8} wrap align="center" style={{ marginBottom: 12 }}>
              <Input data-hotkey="search" allowClear prefix={<SearchOutlined />} placeholder="Procurar no caminho" value={q} onChange={(e) => setQ(e.target.value)} style={{ width: 260 }} />
              <Button icon={<SafetyOutlined />} onClick={selectOld}>Selecionar as antigas</Button>
              <Button type="text" onClick={() => setSel([])}>Limpar seleção</Button>
            </Flex>
            {!items.length ? <EmptyState icon={<CheckCircleOutlined />} text="Nenhuma pasta vazia nesta pasta." /> : (
              <Table<EmptyDir> size="small" rowKey="id" dataSource={shown}
                pagination={shown.length > 50 ? { pageSize: 50, size: "small", showSizeChanger: false } : false}
                rowSelection={{ selectedRowKeys: sel, onChange: (k) => setSel(k as string[]), getCheckboxProps: (r) => ({ disabled: !r.selectable }) }}
                columns={[
                  { title: "Pasta", dataIndex: "rel", sorter: (a, b) => a.rel.localeCompare(b.rel), render: (_: string, r) => <span className="mono">{r.rel}</span> },
                  { title: "Subpastas vazias", dataIndex: "nested", width: 150, align: "right", sorter: (a, b) => a.nested - b.nested, render: (n: number) => (n ? nf.format(n) : <span className="faint">—</span>) },
                  { title: "Alterada", dataIndex: "mod", width: 190, sorter: (a, b) => a.mod - b.mod, render: (ms: number, r) => (
                    <span>{r.recent && <Tooltip title="Alterada nos últimos 7 dias: um programa pode estar usando."><ClockCircleOutlined className="warn-text" /> </Tooltip>}<b>{relDays(ms)}</b> <span className="muted">· {fmtDate(ms)}</span></span>
                  ) },
                  { title: "", key: "st", width: 150, render: (_: unknown, r) => (!r.selectable ? <Tooltip title={r.reason}><Tag>Protegida</Tag></Tooltip> : r.nowEmpty ? <Tooltip title="Ficou vazia quando as pastas de dentro foram para a Lixeira."><Tag color="blue">ficou vazia agora</Tag></Tooltip> : null) },
                  { title: "", key: "act", width: 90, render: (_: unknown, r) => <PathActions path={r.path} /> },
                ]} />
            )}
          </Section>

          <ActionBar note={<><InfoCircleOutlined /> Cada pasta é conferida de novo antes do envio. Tudo vai para a Lixeira e fica no Histórico.</>}>
            <Button danger type="primary" size="large" icon={<DeleteOutlined />} disabled={!sel.length || !result.bin.available} onClick={trash}>
              {sel.length ? "Mandar " + plural(sel.length, "pasta", "pastas") + " para a Lixeira" : "Selecione pastas para mandar à Lixeira"}
            </Button>
          </ActionBar>
        </>
      )}
      {busy.node}
    </>
  );
}
