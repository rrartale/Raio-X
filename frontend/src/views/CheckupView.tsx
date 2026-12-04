import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Alert, Button, Collapse, Flex, Progress, Tag, Typography } from "antd";
import {
  AlertOutlined, AppstoreOutlined, BulbOutlined, CheckCircleFilled, CheckCircleOutlined, ClearOutlined, ClockCircleOutlined, CloseCircleFilled, CloudDownloadOutlined,
  DatabaseOutlined, DeleteOutlined, HddOutlined, MedicineBoxOutlined, LoadingOutlined, MinusCircleOutlined, RocketOutlined, SafetyOutlined,
  RiseOutlined, ScanOutlined, StopOutlined, UserOutlined, WarningOutlined,
} from "@ant-design/icons";
import { api } from "../api";
import { PageHeader, useNav, type CheckupTrip } from "../Shell";
import { errMsg, fmtBytes, fmtDate, fmtDuration } from "../lib/format";
import { markUpdateChecked } from "../lib/prefs";
import { appsIntent } from "../lib/navShared";
import {
  type CheckupDiff, type LeftoverCount, compare, evaluate, isPartialCheckup, tripOutcome, loadLastCheckup, safeGain, saveLastCheckup, score, scoreLabel, snapshot, type CheckupData, type CheckupSnapshot, type Finding, type Severity,
} from "../lib/checkup";

type StepState = "wait" | "run" | "done" | "fail" | "skip";
interface Step { key: string; label: string; icon: ReactNode; state: StepState; ms?: number; note?: string }

const STEPS: Omit<Step, "state">[] = [
  { key: "drives", label: "Espaço nas unidades", icon: <HddOutlined /> },
  { key: "restore", label: "Proteção e pontos de restauração", icon: <SafetyOutlined /> },
  { key: "about", label: "Este computador", icon: <UserOutlined /> },
  { key: "health", label: "Saúde do Windows: atualizações, antivírus e discos", icon: <MedicineBoxOutlined /> },
  { key: "startup", label: "Inicialização do Windows", icon: <RocketOutlined /> },
  { key: "sys", label: "Limpeza do sistema", icon: <ClearOutlined /> },
  { key: "apps", label: "Programas e sobras de desinstalações", icon: <AppstoreOutlined /> },
  { key: "bin", label: "Lixeira de cada disco", icon: <DeleteOutlined /> },
  { key: "update", label: "Versão do Raio-X", icon: <CloudDownloadOutlined /> },
  { key: "scan", label: "Última análise de espaço", icon: <DatabaseOutlined /> },
];

const GROUPS: { sev: Severity; title: string; icon: ReactNode; cls: string }[] = [
  { sev: "problem", title: "Problemas", icon: <CloseCircleFilled />, cls: "danger" },
  { sev: "warn", title: "Atenção", icon: <WarningOutlined />, cls: "warn" },
  { sev: "unverified", title: "Não verificado", icon: <ClockCircleOutlined />, cls: "warn" },
  { sev: "gain", title: "Ganhos de espaço", icon: <DatabaseOutlined />, cls: "gain" },
  { sev: "tip", title: "Sugestões", icon: <BulbOutlined />, cls: "tip" },
];

const SEV_ICON: Record<Severity, ReactNode> = {
  problem: <AlertOutlined />, warn: <WarningOutlined />, gain: <DatabaseOutlined />, tip: <BulbOutlined />, unverified: <ClockCircleOutlined />, ok: <CheckCircleOutlined />,
};

class Stopped extends Error {}

export function CheckupView() {
  const { goFromCheckup, recheck, clearRecheck } = useNav();
  const [steps, setSteps] = useState<Step[] | null>(null);
  const [running, setRunning] = useState(false);
  const [found, setFound] = useState<Finding[] | null>(null);
  const [finishedAt, setFinishedAt] = useState(0);
  const [prev, setPrev] = useState<CheckupSnapshot | null>(() => loadLastCheckup());
  // O que mudou desde a verificação anterior (e o item que você foi resolver).
  const [diff, setDiff] = useState<{ d: CheckupDiff; trip: CheckupTrip | null; outcome: ReturnType<typeof tripOutcome> | null } | null>(null);
  const lastFound = useRef<Finding[] | null>(null);
  const stop = useRef(false);

  const setStep = (key: string, patch: Partial<Step>) => setSteps((s) => s && s.map((x) => (x.key === key ? { ...x, ...patch } : x)));

  const start = useCallback(async (trip: CheckupTrip | null = null) => {
    stop.current = false;
    setRunning(true); setFound(null); setDiff(null);
    setSteps(STEPS.map((s) => ({ ...s, state: "wait" })));
    const data: CheckupData = { now: Date.now() };
    let incompleteSteps = 0;
    const step = async (key: string, fn: () => Promise<unknown>) => {
      if (stop.current) throw new Stopped();
      setStep(key, { state: "run" });
      const t0 = performance.now();
      try {
        const skipped = (await fn()) === "skip";
        if (skipped) incompleteSteps++;
        setStep(key, { state: skipped ? "skip" : "done", ms: performance.now() - t0, note: skipped ? "pulada" : undefined });
      } catch (e) {
        if (e instanceof Stopped) throw e;
        incompleteSteps++;
        setStep(key, { state: "fail", ms: performance.now() - t0, note: errMsg(e) });
      }
    };
    try {
      await step("drives", async () => { data.drives = (await api.GetDrives()) || []; });
      await step("restore", async () => { const [r, s] = await Promise.all([api.GetRestoreStatus(), api.GetRestoreSpace()]); data.restore = r; data.restoreSpace = s; });
      await step("about", async () => { data.about = await api.GetAboutInfo(); });
      await step("health", async () => { data.health = await api.GetWindowsHealth(); });
      await step("startup", async () => { data.startup = await api.ListStartup(); });
      await step("sys", async () => { data.sys = (await api.ScanSystemCleanup()) || undefined; });
      await step("apps", async () => {
        const [a, u] = await Promise.all([api.ListInstalledApps(), api.ListUninstalled()]);
        data.apps = a; data.uninst = u || [];
        // Procura de verdade as sobras de cada desinstalação (só leitura).
        const found: LeftoverCount[] = [];
        for (const r of data.uninst.filter((x) => !x.stillInstalled)) {
          if (stop.current) throw new Stopped();
          try {
            const v = await api.ScanLeftovers(r.id);
            if (v.stillInstalled) continue;
            const items = (v.items || []).filter((i) => i.removable && !i.sent);
            found.push({ id: r.id, name: r.name, count: items.length, bytes: items.reduce((s, i) => s + (i.kind === "regkey" ? 0 : i.size), 0) });
          } catch { /* uma busca que falhou não impede as outras */ }
        }
        data.leftovers = found;
      });
      await step("bin", async () => {
        const letters = (data.drives || []).filter((x) => x.ready && x.kind === "Disco local" && !x.virtual && x.letter).map((x) => x.letter);
        data.bins = await Promise.all((letters.length ? letters : ["C:"]).map((l) => api.GetRecycleBinStatus(l + "\\")));
      });
      await step("update", async () => { data.update = await api.CheckUpdate(); markUpdateChecked(); });
      await step("scan", async () => { data.lastScan = await api.OpenLastScan(); });
    } catch (e) {
      if (!(e instanceof Stopped)) throw e;
    }
    data.now = Date.now();
    const f = evaluate(data);
    const at = Date.now();
    setFound(f); setFinishedAt(at); setRunning(false);
    if (!stop.current) {
      const before = lastFound.current;
      if (before) setDiff({ d: compare(before, f), trip, outcome: trip ? tripOutcome(trip.id, before, f) : null });
      lastFound.current = f;
      setPrev(loadLastCheckup());
      saveLastCheckup(snapshot(f, at, incompleteSteps));
    }
  }, []);

  // Voltou pela faixa "Voltar e verificar de novo": verifica na hora.
  useEffect(() => {
    if (!recheck || running) return;
    clearRecheck();
    start(recheck);
  }, [recheck, running, clearRecheck, start]);


  // Antes do primeiro check-up o botão fica só no cartão de abertura (sem
  // repetir no topo); depois, o do topo vira “Parar” ou “Verificar de novo”.
  const header = (hero: boolean) => (
    <PageHeader view="checkup" actions={running
      ? <Button icon={<StopOutlined />} onClick={() => { stop.current = true; }}>Parar</Button>
      : hero ? undefined
      : <Button type="primary" icon={<ScanOutlined />} data-hotkey="refresh" onClick={() => start()}>{found ? "Verificar de novo" : "Fazer check-up"}</Button>} />
  );

  // Antes do primeiro check-up
  if (!steps) {
    return (
      <>
        {header(true)}
        <section className="checkup-hero">
          <span className="checkup-hero-ico"><ScanOutlined /></span>
          <div style={{ flex: 1, minWidth: 0 }}>
            <Typography.Title level={4} style={{ margin: 0 }}>Como está o seu computador?</Typography.Title>
            <div className="muted" style={{ marginTop: 4, lineHeight: 1.55 }}>
              O Check-up passa por espaço livre, proteção, atualizações do Windows, antivírus, saúde dos discos, inicialização, limpezas, sobras de programas e Lixeira, dá uma nota de 0 a 100 e mostra o que vale a pena resolver.
              Ele só lê: nada é apagado nem alterado. Cada item leva à tela que resolve, com a prévia e a confirmação de sempre.
            </div>
            {prev && <div className="small muted" style={{ marginTop: 8 }}>Último check-up: {fmtDate(prev.at, true)} · nota {prev.score}{prev.coverage === "partial" ? " (parcial)" : prev.coverage !== "complete" ? " (cobertura não registrada)" : ""}{prev.gain > 0 ? " · " + fmtBytes(prev.gain) + " para liberar" : ""}</div>}
          </div>
          <Button type="primary" size="large" icon={<ScanOutlined />} data-hotkey="refresh" disabled={running} onClick={() => start()}>Fazer check-up</Button>
        </section>
      </>
    );
  }

  const doneCount = steps.filter((s) => s.state !== "wait" && s.state !== "run").length;
  const pct = Math.round((doneCount / steps.length) * 100);
  const current = steps.find((s) => s.state === "run");

  // Na lista de etapas, cada etapa mostra o que achou (depois de concluída).
  const stepList = (
    <div className="checkup-steps">
      {steps.map((s) => {
        const findings = found?.filter((f) => f.step === s.key) || [];
        const partial = s.state === "done" && findings.some((f) => f.severity === "unverified");
        return (
          <div key={s.key} className={"checkup-step " + (partial ? "partial" : s.state)}>
            <span className="checkup-step-ico">
              {s.state === "run" ? <LoadingOutlined /> : partial ? <ClockCircleOutlined /> : s.state === "done" ? <CheckCircleFilled /> : s.state === "fail" ? <CloseCircleFilled /> : s.state === "skip" ? <MinusCircleOutlined /> : s.icon}
            </span>
            <span style={{ flex: 1, minWidth: 0 }}>
              {s.label}{partial && <span className="small warn-text"> (parcial)</span>}
              {s.state === "fail" && s.note && <span className="small warn-text" style={{ display: "block" }}>Não foi possível verificar: {s.note}</span>}
              {found && s.state === "done" && (
                <span className="checkup-step-found">
                  {findings.map((f) => <span key={f.id} className={"checkup-dot " + f.severity}>{f.title}</span>)}
                </span>
              )}
            </span>
            {s.ms != null && s.state !== "run" && <span className="small faint">{s.note === "pulada" ? "pulada" : s.ms < 950 ? "menos de 1 s" : fmtDuration(Math.round(s.ms))}</span>}
          </div>
        );
      })}
    </div>
  );

  if (running || !found) {
    return (
      <>
        {header(false)}
        <section className="checkup-run">
          <Flex vertical align="center" gap={10} style={{ minWidth: 220 }}>
            <Progress type="circle" percent={pct} size={150} strokeColor="var(--accent)" format={(p) => <span style={{ fontSize: 30, fontWeight: 650 }}>{p}%</span>} />
            <div className="muted" style={{ textAlign: "center" }}>{current ? current.label + "…" : "Concluindo…"}</div>
          </Flex>
          <div style={{ flex: 1, minWidth: 280 }}>{stepList}</div>
        </section>
        <p className="small faint" style={{ marginTop: 12 }}>Só leitura: nada é alterado durante a verificação.</p>
      </>
    );
  }

  // Resultado
  const n = score(found);
  const lab = scoreLabel(n);
  const gain = safeGain(found);
  const ok = found.filter((f) => f.severity === "ok");
  const pending = found.filter((f) => f.severity === "problem" || f.severity === "warn" || f.severity === "tip").length;
  const failed = steps.filter((s) => s.state !== "done");
  const unverified = found.filter((f) => f.severity === "unverified");
  const partial = isPartialCheckup(found, failed.length);
  const color = partial ? "var(--warn-text)" : lab.tone === "ok" ? "#2f9e6e" : lab.tone === "warn" ? "#d98a1e" : "#d33f3f";

  const item = (f: Finding) => (
    <div key={f.id} className={"checkup-item " + f.severity}>
      <span className="checkup-item-ico">{SEV_ICON[f.severity]}</span>
      <div style={{ flex: 1, minWidth: 0 }}>
        <b>{f.title}</b>{f.optional && <Tag style={{ marginLeft: 8 }}>opcional</Tag>}
        {f.detail && <div className="small muted">{f.detail}</div>}
      </div>
      {f.bytes ? <span className="checkup-bytes">{fmtBytes(f.bytes)}</span> : null}
      {f.go && <Button onClick={() => {
        if (f.leftover) appsIntent.leftoverRecord = f.leftover;
        if (f.find) appsIntent.findName = f.find;
        goFromCheckup(f.go!, f);
      }}>{f.action || "Ver"}</Button>}
      {f.openBin && <Button onClick={() => api.OpenRecycleBin()}>Abrir a Lixeira</Button>}
      {f.tool && <Button onClick={() => api.RunWindowsTool(f.tool!.id).catch(() => {})}>{f.tool.label}</Button>}
    </div>
  );

  // Depois de verificar de novo: o item que você foi resolver e o que mudou.
  const diffBox = diff && (() => {
    const { trip, outcome } = diff;
    // o item que você foi resolver já está no título; a lista mostra só o resto
    const other = (l: Finding[]) => l.filter((x) => x.id !== trip?.id);
    const d = { resolved: other(diff.d.resolved), improved: other(diff.d.improved), appeared: other(diff.d.appeared) };
    const nothing = !d.resolved.length && !d.improved.length && !d.appeared.length;
    const head = trip && outcome
      ? outcome === "resolved" ? { type: "success" as const, text: <>Resolvido: <b>{trip.title}</b> não aparece mais.</> }
        : outcome === "improved" ? { type: "info" as const, text: <>Melhorou: <b>{trip.title}</b> ficou menos grave, mas ainda aparece.</> }
        : outcome === "always" ? { type: "info" as const, text: <><b>{trip.title}</b> é um lembrete que sempre aparece: os programas voltam a criar esses arquivos. Se você limpou, está feito.</> }
        : { type: "warning" as const, text: <>Ainda aparece: <b>{trip.title}</b>. Se você não concluiu na outra tela, é só voltar a ela pelo botão do item.</> }
      : { type: nothing ? "info" as const : "success" as const, text: nothing ? <>Nada mudou desde a verificação anterior.</> : <>Desde a verificação anterior:</> };
    return (
      <Alert type={head.type} showIcon closable onClose={() => setDiff(null)} style={{ marginBottom: 16 }}
        title={<>{head.text}{trip && !nothing && <span className="muted"> Também mudou desde a verificação anterior:</span>}</>}
        description={nothing ? undefined : (
          <div className="checkup-diff">
            {d.resolved.length > 0 && <div><CheckCircleFilled className="ok-text" /> Resolvido{d.resolved.length > 1 ? "s" : ""}: {d.resolved.map((x) => x.title).join(" · ")}</div>}
            {d.improved.length > 0 && <div><RiseOutlined /> Melhorou: {d.improved.map((x) => x.title).join(" · ")}</div>}
            {d.appeared.length > 0 && <div><WarningOutlined className="warn-text" /> Novo: {d.appeared.map((x) => x.title).join(" · ")}</div>}
          </div>
        )} />
    );
  })();

  return (
    <>
      {header(false)}
      {diffBox}
      <section className="checkup-score" style={{ ["--score" as string]: color }}>
        <Progress type="dashboard" percent={n} size={130} strokeColor={color} format={() => <span style={{ fontSize: 34, fontWeight: 700, color }}>{n}</span>} />
        <div style={{ flex: 1, minWidth: 0 }}>
          <Typography.Title level={3} style={{ margin: 0 }}>{partial ? "Nota parcial" : lab.text}{!partial && pending ? `, com ${pending} ${pending === 1 ? "ponto" : "pontos"} para melhorar` : ""}</Typography.Title>
          {gain > 0 && <div style={{ fontSize: 15, marginTop: 4 }}>Até <b>{fmtBytes(gain)}</b> podem ser liberados com segurança.</div>}
          <div className="small muted" style={{ marginTop: 6 }}>
            Verificado em {fmtDate(finishedAt, true)}
            {!partial && prev?.coverage === "complete" && prev.at < finishedAt && <> · no check-up anterior ({fmtDate(prev.at, true)}) a nota era <b>{prev.score}</b>{n !== prev.score && <> ({n > prev.score ? "+" : ""}{n - prev.score})</>}</>}
          </div>
          {partial && <div className="small warn-text" style={{ marginTop: 4 }}>A nota considera apenas as verificações concluídas e não é comparável à de um Check-up completo.</div>}
          {unverified.length > 0 && <div className="small warn-text" style={{ marginTop: 4 }}>Cobertura parcial: {unverified.map((f) => f.title).join(" · ")}.</div>}
          {failed.length > 0 && <div className="small warn-text" style={{ marginTop: 4 }}><ClockCircleOutlined /> Não verificado: {failed.map((s) => s.label).join(", ")}.</div>}
        </div>
      </section>

      {GROUPS.map((g) => {
        const list = found.filter((f) => f.severity === g.sev);
        if (!list.length) return null;
        return (
          <section key={g.sev} className={"checkup-group " + g.cls}>
            <h2 className="checkup-group-h">{g.icon} {g.title} <span className="faint">({list.length})</span></h2>
            {list.map(item)}
          </section>
        );
      })}

      {ok.length > 0 && (
        <Collapse ghost style={{ marginTop: 12 }} items={[{
          key: "ok",
          label: <span className="ok-text"><CheckCircleFilled /> Em ordem ({ok.length})</span>,
          children: <div className="checkup-group ok" style={{ margin: 0 }}>{ok.map(item)}</div>,
        }]} />
      )}

      <Collapse ghost items={[{ key: "steps", label: <span className="muted">Etapas da verificação</span>, children: stepList }]} />
      <p className="small faint" style={{ marginTop: 8 }}>O Check-up só leu informações. Para resolver um item, use o botão dele: a tela aberta mostra a prévia e pede confirmação antes de qualquer mudança.</p>
    </>
  );
}
