import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Card, Collapse, Flex, Skeleton, Tag, Typography } from "antd";
import { AppstoreOutlined, CheckCircleOutlined, ClearOutlined, CloseOutlined, DeleteOutlined, PartitionOutlined, ReloadOutlined, UndoOutlined } from "@ant-design/icons";
import { api, type OpSummary } from "../api";
import { PageHeader } from "../Shell";
import { EmptyState, Kpis } from "../components/common";
import { baseName, dirName, errMsg, fmtBytes, fmtDate, nf, plural } from "../lib/format";
import { useUi } from "../lib/ui";

/** O que uma restauração do Histórico devolve: chaves do registro e/ou tarefas agendadas. */
export type RestoreWhat = { regs: number; tasks: number };

function restoreTitle(w: RestoreWhat, done: boolean) {
  if (!w.tasks) return done ? "Chaves do registro restauradas" : "Restaurar chaves do registro";
  if (!w.regs) return done ? "Tarefas agendadas recriadas" : "Recriar tarefas agendadas";
  return done ? "Itens restaurados" : "Restaurar chaves do registro e tarefas agendadas";
}

/** Confirma e desfaz uma operação; devolve true se ela foi executada. */
export function useUndo() {
  const { confirm, info, showError } = useUi();
  return useCallback(async (id: string, what?: RestoreWhat) => {
    const ok = await confirm({
      title: what ? restoreTitle(what, false) : "Desfazer movimentações", icon: <UndoOutlined />, okText: what ? "Restaurar" : "Desfazer",
      content: what ? (
        <>
          {what.regs > 0 && <p>As chaves do registro apagadas nesta limpeza serão reimportadas das cópias de segurança (.reg).</p>}
          {what.tasks > 0 && <p>As tarefas agendadas apagadas serão recriadas no Agendador de Tarefas a partir das cópias (.xml).</p>}
          <ul>
            <li>Se o item já tiver sido recriado (por exemplo, ao reinstalar o programa), ele não é sobrescrito.</li>
            {what.regs > 0 && <li>Chaves do sistema (HKLM) e serviços pedem permissão de administrador; um serviço restaurado volta a valer depois de reiniciar o Windows.</li>}
            {what.tasks > 0 && <li>Tarefas que rodavam com privilégios elevados pedem permissão de administrador para serem recriadas.</li>}
            <li>As pastas e atalhos enviados à Lixeira são restaurados pela própria Lixeira.</li>
          </ul>
        </>
      ) : (
        <>
          <p>Os arquivos movidos por esta operação voltarão aos caminhos originais.</p>
          <ul><li>Se um caminho original estiver ocupado, os dois arquivos são preservados e o devolvido recebe “(restaurado)” no nome.</li><li>Arquivos alterados depois da organização ficam onde estão.</li><li>Duplicados enviados à Lixeira são restaurados pela própria Lixeira.</li></ul>
        </>
      ),
    });
    if (!ok) return false;
    let r;
    try { r = await api.UndoOperation(id); } catch (e) { showError("Não foi possível desfazer", e); return false; }
    const notes = (r.items || []).filter((i) => i.status !== "restored");
    const trashed = r.trashed || [];
    await info({
      title: what ? restoreTitle(what, true) : "Movimentações desfeitas", width: 720,
      extra: trashed.length ? <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin()}>Abrir Lixeira</Button> : undefined,
      content: (
        <>
          <Kpis card={false} items={[
            { label: "Devolvidos", value: nf.format(r.restored) },
            { label: "Com conflito (ambos preservados)", value: nf.format(r.conflicts) },
            { label: "Não devolvidos", value: nf.format(r.skipped) },
          ]} />
          {notes.length > 0 && <div className="result-list">{notes.map((n, i) => <div key={i}><span className="mono">{n.from}</span><div className="small warn-text">{n.note}</div></div>)}</div>}
          {trashed.length > 0 && <Alert type="info" showIcon style={{ marginTop: 12 }} title={<>{plural(trashed.length, "duplicado foi enviado", "duplicados foram enviados")} à Lixeira nesta operação. Para recuperá-los, abra a Lixeira, clique com o botão direito em cada um e escolha <b>Restaurar</b>.</>} />}
        </>
      ),
    });
    return true;
  }, [confirm, info, showError]);
}

function restoreLabel(regs: number, tasks: number) {
  if (!tasks) return "Restaurar " + plural(regs, "chave do registro", "chaves do registro");
  if (!regs) return "Recriar " + plural(tasks, "tarefa agendada", "tarefas agendadas");
  return `Restaurar ${plural(regs, "chave", "chaves")} e ${plural(tasks, "tarefa", "tarefas")}`;
}

export function HistoryView({ active }: { active: boolean }) {
  const { toast, confirm, showError } = useUi();
  const undo = useUndo();
  const [ops, setOps] = useState<OpSummary[] | null>(null);
  const load = useCallback(async () => {
    try { setOps((await api.ListOperations()) || []); } catch (e) { setOps([]); toast(errMsg(e), "error"); }
  }, [toast]);
  useEffect(() => { if (active) load(); }, [active, load]);

  // Tira um registro da lista, um de cada vez. Só o registro sai (vai para a
  // Lixeira); nada da operação é tocado.
  const remove = useCallback(async (op: OpSummary) => {
    const pend: string[] = [];
    if (op.movesPending > 0) pend.push("desfazer " + plural(op.movesPending, "movimentação", "movimentações"));
    if (op.regPending > 0) pend.push("restaurar " + plural(op.regPending, "chave do registro", "chaves do registro"));
    // tarefas agendadas: o campo só vem nos registros de limpezas que mexem com elas
    const taskPending = "taskPending" in op ? Number(op.taskPending) || 0 : 0;
    if (taskPending > 0) pend.push("recriar " + plural(taskPending, "tarefa agendada", "tarefas agendadas"));
    const nTrash = (op.trashed || []).length;
    const ok = await confirm({
      title: "Remover do histórico", icon: <CloseOutlined />, okText: "Remover", danger: pend.length > 0,
      requireCheck: pend.length > 0 ? "Entendi: sem este registro, não vou poder desfazer esta operação pelo Raio-X" : undefined,
      content: (
        <>
          <p>O registro <b>{op.description}</b>, de {fmtDate(op.created, true)}, sai desta lista.</p>
          <ul>
            <li>Nenhum arquivo seu é apagado, movido ou restaurado.</li>
            {nTrash === 1 && <li>O item enviado à Lixeira continua lá e ainda pode ser restaurado por ela. Só a anotação do local original dele deixa de aparecer aqui.</li>}
            {nTrash > 1 && <li>Os {nf.format(nTrash)} itens enviados à Lixeira continuam lá e ainda podem ser restaurados por ela. Só a lista com o local original de cada um deixa de aparecer aqui.</li>}
            <li>O registro vai para a Lixeira do Windows. Se mudar de ideia, restaure-o por lá e ele volta a aparecer aqui.</li>
          </ul>
          {pend.length > 0 && <Alert type="warning" showIcon title="Este registro ainda serve para desfazer"
            description={<>Hoje ele permite {pend.join(" e ")}. Depois de removido, o Raio-X não consegue mais fazer isso por esta tela. As cópias de segurança continuam guardadas.</>} />}
        </>
      ),
    });
    if (!ok) return;
    try { await api.RemoveOperation(op.id); } catch (e) { showError("Não foi possível remover do histórico", e); return; }
    setOps((cur) => (cur ? cur.filter((o) => o.id !== op.id) : cur));
    toast("Registro removido do histórico. Ele está na Lixeira do Windows.", "ok");
  }, [confirm, showError, toast]);

  return (
    <>
      <PageHeader view="history" actions={<>
        <Button icon={<DeleteOutlined />} onClick={() => api.OpenRecycleBin().catch((e) => toast(errMsg(e), "error"))}>Abrir Lixeira</Button>
        <Button data-hotkey="refresh" icon={<ReloadOutlined />} onClick={() => { setOps(null); load(); }}>Atualizar</Button>
      </>} />
      {!ops ? <Card><Skeleton active /></Card> : !ops.length ? (
        <Card><EmptyState text="Nenhuma operação registrada ainda. Organizações e limpezas concluídas aparecem aqui." /></Card>
      ) : (
        <>
          <Alert type="info" showIcon style={{ marginBottom: 16 }} title="Como restaurar itens da Lixeira"
            description={<>Abra a Lixeira, localize o item pelo nome (a coluna <i>Local original</i> mostra de onde ele saiu), clique com o botão direito e escolha <b>Restaurar</b>. Ele volta exatamente para o caminho original.</>} />
          {ops.map((op) => {
            const isOrg = op.type === "organize";
            const isLeft = op.type === "leftovers" || op.type === "orphan" || op.type === "startup";
            const icon = isOrg ? <PartitionOutlined /> : isLeft ? <AppstoreOutlined /> : <ClearOutlined />;
            const sections: { key: string; label: string; children: React.ReactNode }[] = [];
            if (op.regKeys && op.regKeys.length) sections.push({
              key: "r", label: plural(op.regKeys.length, "chave do registro apagada", "chaves do registro apagadas") + " (com cópia de segurança)",
              children: <div className="result-list">{op.regKeys.map((k) => <div key={k.seq} className={k.undone ? "faint" : undefined}><span className="mono">{k.key}</span>{k.undone && <Tag style={{ marginLeft: 6 }}>restaurada</Tag>}<div className="small muted">Cópia: <span className="mono">{k.backup}</span></div></div>)}</div>,
            });
            if (op.tasks && op.tasks.length) sections.push({
              key: "k", label: plural(op.tasks.length, "tarefa agendada apagada", "tarefas agendadas apagadas") + " (com cópia .xml)",
              children: <div className="result-list">{op.tasks.map((k) => <div key={k.seq} className={k.undone ? "faint" : undefined}><span className="mono">{k.key}</span>{k.undone && <Tag style={{ marginLeft: 6 }}>recriada</Tag>}<div className="small muted">Cópia: <span className="mono">{k.backup}</span></div></div>)}</div>,
            });
            if (op.moves && op.moves.length) sections.push({
              key: "m", label: plural(op.moves.length, "movimentação", "movimentações") + (op.movesUndone ? ` · ${op.movesUndone} desfeita(s)` : ""),
              children: <div className="result-list">{op.moves.map((m) => <div key={m.seq} className={m.undone ? "faint" : undefined}><span className="mono">{m.from}</span> → <span className="mono">{m.to}</span>{m.undone && <Tag style={{ marginLeft: 6 }}>desfeita</Tag>}{m.note && <div className="small warn-text">{m.note}</div>}</div>)}</div>,
            });
            if (op.trashed && op.trashed.length) sections.push({
              key: "t", label: plural(op.trashed.length, "item enviado", "itens enviados") + ` à Lixeira (${fmtBytes(op.trashedBytes)}) — restaure pela Lixeira`,
              children: <div className="result-list">{op.trashed.map((t, i) => <div key={i}><b>{baseName(t.path)}</b> · {fmtBytes(t.size)}<div className="small muted">Local original: <span className="mono">{dirName(t.path)}</span>{t.kept && <><br />Cópia preservada: <span className="mono">{t.kept}</span></>}</div></div>)}</div>,
            });
            return (
              <Card key={op.id} style={{ marginBottom: 16 }} styles={{ body: { padding: "4px 8px" } }}
                title={<div style={{ padding: "12px 0", whiteSpace: "normal" }}><div style={{ fontSize: 16 }}>{icon} {op.description}</div>
                  <Typography.Text type="secondary" style={{ fontSize: 12, fontWeight: 400 }}>{fmtDate(op.created, true)} · <span className="mono">{op.folder}</span></Typography.Text></div>}
                extra={<Flex gap={8}>
                  {isOrg && op.movesPending > 0 && <Button type="primary" icon={<UndoOutlined />} onClick={async () => { if (await undo(op.id)) load(); }}>Desfazer ({plural(op.movesPending, "arquivo", "arquivos")})</Button>}
                  {isOrg && !op.movesPending && op.movesUndone > 0 && <Tag color="success" icon={<CheckCircleOutlined />}>Movimentações desfeitas</Tag>}
                  {isLeft && (op.regPending > 0 || op.taskPending > 0) && <Button type="primary" icon={<UndoOutlined />} onClick={async () => { if (await undo(op.id, { regs: op.regPending, tasks: op.taskPending })) load(); }}>{restoreLabel(op.regPending, op.taskPending)}</Button>}
                  {isLeft && !op.regPending && !op.taskPending && ((op.regKeys || []).length > 0 || (op.tasks || []).length > 0) && <Tag color="success" icon={<CheckCircleOutlined />}>{!(op.tasks || []).length ? "Chaves restauradas" : !(op.regKeys || []).length ? "Tarefas recriadas" : "Itens restaurados"}</Tag>}
                  <Button icon={<CloseOutlined />} onClick={() => remove(op)}>Remover do histórico</Button>
                </Flex>}>
                {sections.length ? <Collapse ghost size="small" items={sections} /> : <Typography.Text type="secondary" style={{ display: "block", padding: "8px 16px" }}>Sem detalhes.</Typography.Text>}
              </Card>
            );
          })}
        </>
      )}
    </>
  );
}
