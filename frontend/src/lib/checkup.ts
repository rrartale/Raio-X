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
 *  liberado · tip: melhoria ou sugestão · ok: está em ordem. */
export type Severity = "problem" | "warn" | "gain" | "tip" | "ok";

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
  binGain: 1 * GB, minGain: 100 * 1024 ** 2, scanAgeDays: 30,
  updateAgeDays: 45, failedUpdateDays: 30,
};

const HEALTH_PT: Record<string, string> = { Healthy: "saudável", Warning: "com alerta", Unhealthy: "com defeito", Unknown: "sem informação" };

export function evaluate(d: CheckupData): Finding[] {
  const out: Finding[] = [];
  const add = (f: Finding) => out.push(f);

  // Espaço livre em cada disco local
  if (d.drives) {
    const local = d.drives.filter((x) => x.ready && x.total > 0 && x.kind === "Disco local");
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
    const sick = disks.filter((x) => x.health && x.health !== "Healthy" && x.health !== "Unknown");
    for (const x of sick)
      add({ id: "disk-" + x.name, step: "health", severity: "problem", title: `Disco ${x.name} ${HEALTH_PT[x.health] || x.health}`, detail: `O Windows avisa que este ${x.media || "disco"} pode estar falhando (estado: ${x.status || x.health}). Faça uma cópia de segurança dos seus arquivos o quanto antes.` });
    if (disks.length && !sick.length) add({ id: "disks", step: "health", severity: "ok", title: plural(disks.length, "disco saudável", "discos saudáveis"), detail: disks.map((x) => `${x.name}${x.media && x.media !== "Unspecified" ? " (" + x.media + ")" : ""}`).join(" · ") });

    const av = h.antivirus || [];
    const on = av.filter((x) => x.enabled);
    if (!h.avNote) {
      if (!av.length) add({ id: "av", step: "health", severity: "warn", title: "Nenhum antivírus registrado no Windows", detail: "A Central de Segurança do Windows não lista nenhum antivírus." });
      else if (!on.length) add({ id: "av", step: "health", severity: "problem", title: "Antivírus desligado", detail: av.map((x) => x.name).join(", ") + ": a proteção em tempo real está desligada." });
      else if (!on.some((x) => x.upToDate)) add({ id: "av", step: "health", severity: "warn", title: `${on[0].name} desatualizado`, detail: "As definições de vírus não estão em dia. Abra o antivírus e atualize." });
      else add({ id: "av", step: "health", severity: "ok", title: `Antivírus ativo: ${on.map((x) => x.name).join(", ")}`, detail: "Proteção em tempo real ligada e definições em dia." });
    }

    if (h.lastUpdate) {
      const n = days(d.now, h.lastUpdate);
      if (n > LIMITS.updateAgeDays) add({ id: "wu-old", step: "health", severity: "warn", title: `Windows sem atualizações há ${n} dias`, detail: "Abra Configurações › Windows Update e procure atualizações." });
      else add({ id: "wu", step: "health", severity: "ok", title: `Última atualização do Windows: ${ago(n)}`, detail: h.updateTitle || undefined });
    }
    const failed = (h.failedUpdates || []).filter((x) => d.now - x.at <= LIMITS.failedUpdateDays * DAY);
    if (failed.length) add({ id: "wu-failed", step: "health", severity: "warn", title: plural(failed.length, "atualização do Windows falhou", "atualizações do Windows falharam"), detail: failed.map((x) => `${x.title} (${ago(days(d.now, x.at))})`).join(" · ") + ". Em Configurações › Windows Update, clique em “Tentar novamente”; se a mesma falhar de novo, reiniciar antes costuma resolver." });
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
    else add({ id: "bin", step: "bin", severity: "tip", title: text, detail: (bins.length > 1 ? where + ". " : "") + why, openBin: true });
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

export interface CheckupSnapshot { at: number; score: number; gain: number; problems: number; warns: number }

export function snapshot(f: Finding[], at: number): CheckupSnapshot {
  return { at, score: score(f), gain: safeGain(f), problems: f.filter((x) => x.severity === "problem").length, warns: f.filter((x) => x.severity === "warn").length };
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
