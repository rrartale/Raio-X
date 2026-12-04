// Check-up: regras que transformam o que o Raio-X já mede em achados
// (problemas, pontos de atenção, ganhos de espaço e sugestões) e numa nota de
// 0 a 100. Só interpreta dados: quem lê o computador são as telas e a API.
// Regra da casa: toda etapa que rodou deixa pelo menos um achado (nem que seja
// "em ordem"), para o resultado sempre dizer o que foi visto.

import type {
  AboutInfo, AppsResult, Drive, RecycleBinInfo, RestoreSpace, RestoreStatus, ScanSummary, StartupResult, SysScan, UninstallRecord, UpdateInfo, WinHealth,
} from "../api";
import type { ViewKey } from "../Shell";

const DAY = 24 * 3600e3;
const GB = 1024 ** 3;

/** problem: precisa de cuidado · warn: atenção · gain: espaço que pode ser
 *  liberado · tip: melhoria ou sugestão · unverified: verificação incompleta
 *  · ok: está em ordem. */
export type Severity = "problem" | "warn" | "gain" | "tip" | "unverified" | "ok";

/** Etapas do check-up (cada achado diz de qual etapa veio). */
export type StepKey = "drives" | "restore" | "about" | "health" | "startup" | "sys" | "apps" | "bin" | "update" | "scan" | "junk";

export interface Finding {
  id: string;
  step: StepKey;
  severity: Severity;
  title: string;
  detail?: string;
  /** Espaço que pode ser liberado (só nos ganhos). */
  bytes?: number;
  /** Ganho opcional: fica fora do total "pode ser liberado com segurança". */
  optional?: boolean;
  /** Tela que resolve (o botão do achado abre ela). */
  go?: ViewKey;
  action?: string;
  /** Abre as sobras desta desinstalação na tela Programas instalados. */
  leftover?: string;
  /** Acha este programa na lista da tela Programas instalados. */
  find?: string;
  /** Botão "Abrir a Lixeira". */
  openBin?: boolean;
  /** Botão que abre uma ferramenta do Windows direto (só as que não alteram nada). */
  tool?: { id: string; label: string };
}

/** O que significam os erros mais comuns do Windows Update. */
const WU_ERRORS: Record<string, string> = {
  "0x80240034": "o download da atualização falhou (VPN, antivírus ou cache do Windows Update costumam causar)",
  "0x8024200D": "o download ficou incompleto",
  "0x8024402C": "sem conexão com o servidor de atualizações",
  "0x8024401C": "o servidor de atualizações demorou para responder",
  "0x8024401F": "sem conexão com o servidor de atualizações",
  "0x80072EE2": "a conexão com a internet expirou",
  "0x80072EFD": "não conseguiu se conectar à internet",
  "0x80070002": "faltam arquivos da atualização (o cache do Windows Update pode estar corrompido)",
  "0x80070003": "faltam arquivos da atualização (o cache do Windows Update pode estar corrompido)",
  "0x80070070": "falta espaço em disco",
  "0x80070643": "a instalação falhou",
  "0x800F0922": "a instalação falhou (falta espaço na partição reservada ou conexão interrompida)",
  "0x800F081F": "faltam arquivos de componentes do Windows (o DISM costuma resolver)",
  "0x800F0831": "faltam arquivos de componentes do Windows (o DISM costuma resolver)",
  "0x80073712": "componentes do Windows danificados (o DISM costuma resolver)",
  "0x8007000D": "dados da atualização inválidos (o cache do Windows Update pode estar corrompido)",
  "0x80240017": "a atualização não serve para esta versão do Windows",
  "0x8024000B": "a atualização foi cancelada",
};

export function wuError(code: string): string {
  return WU_ERRORS[code.toUpperCase().replace("0X", "0x")] || "erro do Windows Update";
}

/** Sobras encontradas de um programa desinstalado. */
export interface LeftoverCount { id: string; name: string; count: number; bytes: number }

/** O que cada etapa leu. Ausente = a etapa falhou ou foi interrompida. */
export interface CheckupData {
  now: number;
  drives?: Drive[];
  restore?: RestoreStatus;
  restoreSpace?: RestoreSpace | null;
  about?: AboutInfo;
  health?: WinHealth;
  startup?: StartupResult;
  sys?: SysScan;
  uninst?: UninstallRecord[];
  /** Sobras procuradas de verdade em cada desinstalação. */
  leftovers?: LeftoverCount[];
  apps?: AppsResult;
  /** Lixeira de cada disco local. */
  bins?: RecycleBinInfo[];
  update?: UpdateInfo;
  lastScan?: ScanSummary | null;
}

const fmtGB = (b: number) => {
  if (b >= GB) return (b / GB).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " GB";
  if (b >= 1024 ** 2) return Math.round(b / 1024 ** 2).toLocaleString("pt-BR") + " MB";
  return Math.max(1, Math.round(b / 1024)).toLocaleString("pt-BR") + " KB";
};
const plural = (n: number, one: string, many: string) => `${n.toLocaleString("pt-BR")} ${n === 1 ? one : many}`;
const days = (now: number, t: number) => Math.max(0, Math.floor((now - t) / DAY));
const ago = (n: number) => (n === 0 ? "hoje" : n === 1 ? "ontem" : `há ${n} dias`);

/** Limites usados nas regras (exportados para os testes e a Ajuda). */
export const LIMITS = {
  freeProblem: 0.10, freeWarn: 0.15, restoreAgeDays: 30, uptimeDays: 7,
  binGain: 1 * GB, binTip: 100 * 1024 ** 2, minGain: 100 * 1024 ** 2, scanAgeDays: 30,
  updateAgeDays: 45, failedUpdateDays: 30,
};

const HEALTH_PT: Record<string, string> = { Warning: "com alerta", Unhealthy: "com defeito" };

export function evaluate(d: CheckupData): Finding[] {
  const out: Finding[] = [];
  const add = (f: Finding) => out.push(f);

  // Espaço livre em cada disco local
  if (d.drives) {
    // Unidades virtuais (Google Drive e outras) ficam de fora: o espaço delas é da nuvem.
    const local = d.drives.filter((x) => x.ready && x.total > 0 && x.kind === "Disco local" && !x.virtual);
    let bad = 0;
    for (const x of local) {
      const free = x.free / x.total;
      const name = (x.letter || x.root) + (x.label ? " (" + x.label + ")" : "");
      if (free < LIMITS.freeProblem) {
        bad++;
        add({ id: "free-" + x.letter, step: "drives", severity: "problem", title: `${name} está quase cheio`, detail: `Só ${fmtGB(x.free)} livres (${Math.round(free * 100)}%). Abaixo de 10% o Windows fica lento e pode não conseguir se atualizar.`, go: "scan", action: "Ver o que ocupa" });
      } else if (free < LIMITS.freeWarn) {
        bad++;
        add({ id: "free-" + x.letter, step: "drives", severity: "warn", title: `${name} com pouco espaço`, detail: `${fmtGB(x.free)} livres (${Math.round(free * 100)}%).`, go: "scan", action: "Ver o que ocupa" });
      }
    }
    if (!local.length) add({ id: "free", step: "drives", severity: "ok", title: "Nenhum disco local para conferir" });
    else if (!bad) add({ id: "free", step: "drives", severity: "ok", title: "Espaço livre nas unidades", detail: local.map((x) => `${x.letter} ${Math.round((x.free / x.total) * 100)}% livre (${fmtGB(x.free)})`).join(" · ") });
  }

  // Proteção do Sistema e pontos de restauração
  if (d.restore) {
    if (!d.restore.enabled) {
      add({ id: "restore-off", step: "restore", severity: "problem", title: "Proteção do Sistema desligada", detail: "O Windows não guarda pontos de restauração: se uma atualização ou um driver der problema, não há como voltar atrás.", go: "tools", action: "Resolver" });
    } else {
      const pts = d.restoreSpace?.points || [];
      const last = pts.reduce((m, p) => Math.max(m, p.created || 0), 0);
      if (last && d.now - last > LIMITS.restoreAgeDays * DAY) {
        add({ id: "restore-old", step: "restore", severity: "warn", title: "Último ponto de restauração é antigo", detail: `Criado ${ago(days(d.now, last))}. Vale criar um antes de mudanças grandes.`, go: "tools", action: "Criar ponto" });
      } else {
        add({ id: "restore", step: "restore", severity: "ok", title: "Proteção do Sistema ligada", detail: last ? `Último ponto de restauração: ${ago(days(d.now, last))}.` : "Os pontos ainda não foram listados (a tela Limpeza do sistema mede quando você pedir)." });
      }
    }
  }

  // Este computador
  if (d.about) {
    const s = d.about.system;
    if (s.elevated) add({ id: "admin", step: "about", severity: "warn", title: "O Raio-X está aberto como administrador", detail: "Não é necessário e tira uma camada de proteção. Feche e abra de novo normalmente.", go: "about", action: "Ver" });
    else add({ id: "admin", step: "about", severity: "ok", title: "Rodando sem administrador" });
    if (s.bootTime) {
      const n = days(d.now, s.bootTime);
      if (n >= LIMITS.uptimeDays) add({ id: "uptime", step: "about", severity: "tip", title: `Computador ligado há ${n} dias`, detail: "Reiniciar de vez em quando conclui atualizações pendentes e libera memória." });
      else add({ id: "uptime", step: "about", severity: "ok", title: "Reiniciado recentemente", detail: `Ligado desde ${n === 0 ? "hoje" : n === 1 ? "ontem" : `${n} dias atrás`}.` });
    }
  }

  // Saúde do Windows: reinicialização, discos, antivírus e atualizações
  if (d.health) {
    const h = d.health;
    if (h.rebootPending) add({ id: "reboot", step: "health", severity: "warn", title: "O Windows está esperando reiniciar", detail: "Há " + (h.rebootReasons || []).join(" e ") + ". Até reiniciar, elas não terminam de ser aplicadas." });
    else add({ id: "reboot", step: "health", severity: "ok", title: "Nenhuma reinicialização pendente" });

    const disks = h.disks || [];
    const healthy = disks.filter((x) => x.health === "Healthy");
    const sick = disks.filter((x) => x.health === "Warning" || x.health === "Unhealthy");
    const unknown = disks.filter((x) => x.health !== "Healthy" && x.health !== "Warning" && x.health !== "Unhealthy");
    for (const x of sick)
      add({ id: "disk-" + x.name, step: "health", severity: "problem", title: `Disco ${x.name} ${HEALTH_PT[x.health] || x.health}`, detail: `O Windows avisa que este ${x.media || "disco"} pode estar falhando (estado: ${x.status || x.health}). Faça uma cópia de segurança dos seus arquivos o quanto antes.` });
    if (healthy.length) add({ id: "disks", step: "health", severity: "ok", title: plural(healthy.length, "disco saudável", "discos saudáveis"), detail: healthy.map((x) => `${x.name}${x.media && x.media !== "Unspecified" ? " (" + x.media + ")" : ""}`).join(" · ") });
    if (unknown.length) add({ id: "disks-unknown", step: "health", severity: "unverified", title: plural(unknown.length, "disco não verificado", "discos não verificados"), detail: "O Windows não informou um estado de saúde conclusivo: " + unknown.map((x) => x.name).join(" · ") + "." });
    if (h.diskNote) add({ id: "disks-query", step: "health", severity: "unverified", title: "Consulta à saúde dos discos incompleta", detail: h.diskNote });

    const av = h.antivirus || [];
    const on = av.filter((x) => x.enabled);
    if (h.avNote) add({ id: "av-unverified", step: "health", severity: "unverified", title: "Antivírus não verificado", detail: h.avNote });
    else {
      if (!av.length) add({ id: "av", step: "health", severity: "warn", title: "Nenhum antivírus registrado no Windows", detail: "A Central de Segurança do Windows não lista nenhum antivírus." });
      else if (!on.length) add({ id: "av", step: "health", severity: "problem", title: "Antivírus desligado", detail: av.map((x) => x.name).join(", ") + ": a proteção em tempo real está desligada." });
      else if (!on.some((x) => x.upToDate)) add({ id: "av", step: "health", severity: "warn", title: `${on[0].name} desatualizado`, detail: "As definições de vírus não estão em dia. Abra o antivírus e atualize." });
      else add({ id: "av", step: "health", severity: "ok", title: `Antivírus ativo: ${on.map((x) => x.name).join(", ")}`, detail: "Proteção em tempo real ligada e definições em dia." });
    }

    if (h.updateNote) add({ id: "wu-unverified", step: "health", severity: "unverified", title: "Windows Update não verificado", detail: h.updateNote });
    else if (h.lastUpdate) {
      const n = days(d.now, h.lastUpdate);
      if (n > LIMITS.updateAgeDays) add({ id: "wu-old", step: "health", severity: "warn", title: `Windows sem atualizações há ${n} dias`, detail: "Abra Configurações › Windows Update e procure atualizações." });
      else add({ id: "wu", step: "health", severity: "ok", title: `Última atualização do Windows: ${ago(n)}`, detail: h.updateTitle || undefined });
    }
    // Atualizações prévias são opcionais: falhar nelas não é problema.
    const recent = (h.failedUpdates || []).filter((x) => d.now - x.at <= LIMITS.failedUpdateDays * DAY);
    const failed = recent.filter((x) => !x.preview);
    if (failed.length) {
      const codes = [...new Set(failed.map((x) => x.code).filter(Boolean))];
      const why = codes.map((c) => `${c}: ${wuError(c)}`).join(" · ");
      add({
        id: "wu-failed", step: "health", severity: "warn",
        title: plural(failed.length, "atualização do Windows falhou", "atualizações do Windows falharam"),
        detail: failed.map((x) => `${x.title} (${ago(days(d.now, x.at))})`).join(" · ") + (why ? `. Erro ${why}.` : ".")
          + (h.rebootPending ? " Reinicie primeiro: com uma reinicialização pendente, o Windows Update costuma travar." : "")
          + " Depois tente de novo pelo Windows Update. Se continuar falhando, rode o DISM e o SFC, ou instale a atualização pelo Microsoft Update Catalog.",
        go: "tools", action: "Reparar (DISM e SFC)", tool: { id: "events", label: "Ver no Visualizador de Eventos" },
      });
    }
    const previews = recent.filter((x) => x.preview);
    if (previews.length && !failed.length) add({ id: "wu-preview", step: "health", severity: "ok", title: plural(previews.length, "atualização prévia falhou", "atualizações prévias falharam") + " (opcional)", detail: "Prévias são opcionais e não fazem falta: a próxima atualização obrigatória já traz as correções." });
  }

  // Inicialização
  if (d.startup) {
    const items = d.startup.items || [];
    const invalid = items.filter((x) => x.fileState === "missing");
    if (invalid.length) add({ id: "startup-invalid", step: "startup", severity: "warn", title: plural(invalid.length, "entrada inválida na inicialização", "entradas inválidas na inicialização"), detail: "Apontam para programas que não existem mais e só geram erros escondidos ao ligar.", go: "startup", action: "Revisar" });
    // Quantos abrem com o Windows é só informação (não é erro): fica no "Em ordem".
    const active = items.filter((x) => x.canToggle && x.enabled && !x.microsoft && x.source !== "service").length;
    if (!invalid.length) add({ id: "startup", step: "startup", severity: "ok", title: "Inicialização sem entradas inválidas", detail: plural(active, "programa abre", "programas abrem") + " com o Windows (sem contar os da Microsoft)." });
  }

  // Limpeza do sistema (discos virtuais e hibernação ficam de fora: técnicos
  // demais para um check-up; continuam na tela Limpeza do sistema)
  if (d.sys) {
    const cats = (d.sys.categories || []).filter((c) => c.recommended && c.sizeKnown);
    const bytes = cats.reduce((s, c) => s + c.size, 0);
    if (bytes >= LIMITS.minGain) add({ id: "sys", step: "sys", severity: "gain", bytes, title: "Limpeza de Disco do Windows", detail: "Temporários, caches e restos de atualização que o próprio Windows sabe apagar.", go: "system", action: "Ver" });
    else add({ id: "sys", step: "sys", severity: "ok", title: "Pouco para a Limpeza de Disco", detail: bytes ? `Só ${fmtGB(bytes)} medidos.` : undefined });
  }

  // Sobras de programas: só avisa das desinstalações em que as sobras foram
  // procuradas e encontradas.
  if (d.leftovers) {
    const withLeft = d.leftovers.filter((x) => x.count > 0);
    for (const l of withLeft) {
      const big = l.bytes >= LIMITS.minGain;
      add({ id: "left-" + l.id, step: "apps", severity: big ? "gain" : "tip", bytes: big ? l.bytes : undefined, title: `Sobras de ${l.name}`, detail: plural(l.count, "pasta, atalho ou chave do registro ficou", "pastas, atalhos ou chaves do registro ficaram") + " depois da desinstalação" + (big ? "." : (l.bytes ? ` (${fmtGB(l.bytes)}).` : ".")), go: "apps", leftover: l.id, action: "Ver sobras" });
    }
    if (!withLeft.length) add({ id: "left", step: "apps", severity: "ok", title: "Nenhuma sobra de programa desinstalado", detail: d.leftovers.length ? plural(d.leftovers.length, "desinstalação conferida", "desinstalações conferidas") + "." : undefined });
  }
  if (d.apps) {
    // Componentes do Windows ficam fora: a lista da tela também os esconde.
    const orphans = (d.apps.apps || []).filter((x) => x.orphan && !x.system);
    for (const a of orphans.slice(0, 5))
      add({ id: "orphan-" + a.id, step: "apps", severity: "tip", title: `${a.name}: só sobrou o registro`, detail: "O programa já foi apagado, mas continua na lista do Windows. Na tela, ele aparece com a marca “Só o registro” e o botão “Limpar”.", go: "apps", find: a.name, action: "Mostrar" });
    if (!orphans.length) add({ id: "orphans", step: "apps", severity: "ok", title: "Lista de programas sem registros perdidos", detail: plural((d.apps.apps || []).filter((x) => !x.system).length, "programa conferido", "programas conferidos") + "." });
  }

  // Lixeira (soma de todos os discos locais)
  if (d.bins) {
    const bins = d.bins.filter((b) => b.available);
    const used = bins.reduce((s, b) => s + b.used, 0);
    const items = bins.reduce((s, b) => s + b.items, 0);
    const where = bins.filter((b) => b.items > 0).map((b) => `${b.volume} ${plural(b.items, "item", "itens")} (${fmtGB(b.used)})`).join(" · ");
    const text = `Lixeira com ${plural(items, "item", "itens")} (${fmtGB(used)})`;
    const why = "Esvaziar libera esse espaço de vez. Confira antes se não precisa de nada lá: depois não há como desfazer.";
    if (!bins.length) { /* nenhuma Lixeira disponível: nada a dizer */ }
    else if (!items) add({ id: "bin", step: "bin", severity: "ok", title: "Lixeira vazia" });
    else if (used >= LIMITS.binGain) add({ id: "bin", step: "bin", severity: "gain", optional: true, bytes: used, title: text, detail: (bins.length > 1 ? where + ". " : "") + why, openBin: true });
    else if (used >= LIMITS.binTip) add({ id: "bin", step: "bin", severity: "tip", title: text, detail: (bins.length > 1 ? where + ". " : "") + why, openBin: true });
    // pouca coisa: só informa, sem tirar ponto
    else add({ id: "bin", step: "bin", severity: "ok", title: text, detail: (bins.length > 1 ? where + ". " : "") + "Pouco espaço; esvaziar não faz diferença agora.", openBin: true });
  }

  // Raio-X e análise
  if (d.update) {
    if (d.update.newer) add({ id: "update", step: "update", severity: "tip", title: `Versão nova do Raio-X: ${d.update.latest}`, detail: `Você está usando a ${d.update.current}.`, go: "about", action: "Atualizar" });
    else add({ id: "update", step: "update", severity: "ok", title: "Raio-X atualizado", detail: d.update.current ? "Versão " + d.update.current + "." : undefined });
  }
  if (d.lastScan === null) add({ id: "scan", step: "scan", severity: "tip", title: "Nenhuma análise de espaço feita", detail: "A análise mostra quais pastas ocupam mais o disco.", go: "drives", action: "Analisar" });
  else if (d.lastScan) {
    const n = days(d.now, d.lastScan.finishedAt);
    if (n > LIMITS.scanAgeDays) add({ id: "scan", step: "scan", severity: "tip", title: "A última análise de espaço é antiga", detail: `Feita ${ago(n)}.`, go: "drives", action: "Analisar de novo" });
    else add({ id: "scan", step: "scan", severity: "ok", title: `Análise de espaço feita ${ago(n)}`, detail: d.lastScan.root });
  }

  // Arquivos inúteis: a busca é demorada e os programas sempre deixam alguns,
  // então o check-up não varre; só lembra de buscar.
  add({ id: "junk", step: "junk", severity: "tip", title: "Arquivos inúteis", detail: "Os programas sempre deixam logs antigos, temporários esquecidos e relatórios de falha. A busca leva alguns minutos, por isso fica na tela própria.", go: "junk", action: "Buscar" });

  return out;
}

const RANK: Record<Severity, number> = { problem: 4, warn: 3, gain: 2, tip: 1, unverified: 0, ok: 0 };
// "Não verificado" fala da consulta, não do computador: fica fora da comparação.
const pending = (f: Finding[]) => new Map(f.filter((x) => x.severity !== "ok" && x.severity !== "unverified").map((x) => [x.id, x]));

/** Lembretes que aparecem sempre (não dá para "resolver" de vez). */
export const ALWAYS = new Set(["junk"]);

export interface CheckupDiff {
  /** Estavam pendentes e sumiram (ou ficaram em ordem). */
  resolved: Finding[];
  /** Continuam pendentes, mas ficaram menos graves. */
  improved: Finding[];
  /** Não estavam pendentes antes. */
  appeared: Finding[];
}

/** O que mudou entre duas verificações (só os achados pendentes contam). */
export function compare(before: Finding[], after: Finding[]): CheckupDiff {
  const a = pending(before), b = pending(after);
  const resolved = [...a.values()].filter((x) => !b.has(x.id) && !ALWAYS.has(x.id));
  const improved = [...b.values()].filter((x) => a.has(x.id) && RANK[x.severity] < RANK[a.get(x.id)!.severity]);
  const appeared = [...b.values()].filter((x) => !a.has(x.id));
  return { resolved, improved, appeared };
}

/** Situação do achado que você foi resolver: resolvido, melhorou ou continua. */
export function tripOutcome(id: string, before: Finding[], after: Finding[]): "resolved" | "improved" | "same" | "always" {
  if (ALWAYS.has(id)) return "always";
  const was = pending(before).get(id), now = pending(after).get(id);
  if (!now) return "resolved";
  if (was && RANK[now.severity] < RANK[was.severity]) return "improved";
  return "same";
}

/** Espaço que pode ser liberado com segurança (sem os ganhos opcionais). */
export function safeGain(f: Finding[]): number {
  return f.filter((x) => x.severity === "gain" && !x.optional).reduce((s, x) => s + (x.bytes || 0), 0);
}

/** Nota de 0 a 100: problemas pesam mais; ganhos de espaço pesam pouco. */
export function score(f: Finding[]): number {
  let s = 100;
  for (const x of f) {
    if (x.severity === "problem") s -= 20;
    else if (x.severity === "warn") s -= 8;
    else if (x.severity === "tip") s -= 2;
  }
  const g = safeGain(f);
  s -= g >= 20 * GB ? 8 : g >= 5 * GB ? 5 : g >= GB ? 2 : 0;
  return Math.max(0, Math.min(100, Math.round(s)));
}

export function scoreLabel(n: number): { text: string; tone: "ok" | "warn" | "danger" } {
  if (n >= 90) return { text: "Excelente", tone: "ok" };
  if (n >= 75) return { text: "Bom", tone: "ok" };
  if (n >= 50) return { text: "Precisa de atenção", tone: "warn" };
  return { text: "Precisa de cuidado", tone: "danger" };
}

// ---------- Último check-up (guardado neste computador) ----------

const LAST_KEY = "raiox.checkup.last";

export interface CheckupSnapshot { at: number; score: number; gain: number; problems: number; warns: number; coverage?: "complete" | "partial" }

export function isPartialCheckup(f: Finding[], incompleteSteps: number): boolean {
  return incompleteSteps > 0 || f.some((x) => x.severity === "unverified");
}

export function snapshot(f: Finding[], at: number, incompleteSteps: number): CheckupSnapshot {
  return { at, score: score(f), gain: safeGain(f), problems: f.filter((x) => x.severity === "problem").length, warns: f.filter((x) => x.severity === "warn").length, coverage: isPartialCheckup(f, incompleteSteps) ? "partial" : "complete" };
}

export function loadLastCheckup(): CheckupSnapshot | null {
  try {
    const v = JSON.parse(localStorage.getItem(LAST_KEY) || "null");
    return v && typeof v.at === "number" && typeof v.score === "number" ? v : null;
  } catch { return null; }
}

export function saveLastCheckup(s: CheckupSnapshot) {
  try { localStorage.setItem(LAST_KEY, JSON.stringify(s)); } catch { /* sem armazenamento */ }
}
