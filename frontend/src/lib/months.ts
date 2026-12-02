// Programas instalados e atualizados em cada um dos últimos meses, com os
// nomes, para a lista "O que entrou e o que foi atualizado".

export interface MonthApp { name: string; installed: number; updated: number; kind: string }

export interface MonthApps {
  key: string;         // "2026-11" (ano e mês de 0 a 11)
  label: string;       // "nov/26"
  installed: string[]; // nomes, do mais recente para o mais antigo
  updated: string[];
}

const monthKey = (d: Date) => d.getFullYear() + "-" + d.getMonth();
const monthLabel = (d: Date) => d.toLocaleDateString("pt-BR", { month: "short", year: "2-digit" }).replace(". de ", "/").replace(" de ", "/");

/**
 * Agrupa os programas pelos últimos `count` meses, do mês atual para trás.
 * Nos apps da Store o Windows só informa a data da versão atual (quase sempre
 * uma atualização automática), então ela conta como atualização.
 */
export function appsByMonth(apps: MonthApp[], now = new Date(), count = 12): MonthApps[] {
  const out: MonthApps[] = [];
  const idx = new Map<string, { m: MonthApps; ins: [number, string][]; upd: [number, string][] }>();
  for (let i = 0; i < count; i++) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    const m: MonthApps = { key: monthKey(d), label: monthLabel(d), installed: [], updated: [] };
    idx.set(m.key, { m, ins: [], upd: [] });
    out.push(m);
  }
  const put = (ms: number, name: string, f: "ins" | "upd") => {
    if (!ms) return;
    idx.get(monthKey(new Date(ms)))?.[f].push([ms, name]);
  };
  for (const a of apps) {
    if (a.kind === "store") put(a.installed, a.name, "upd");
    else { put(a.installed, a.name, "ins"); put(a.updated, a.name, "upd"); }
  }
  const names = (l: [number, string][]) => l.sort((a, b) => b[0] - a[0] || a[1].localeCompare(b[1], "pt-BR")).map((x) => x[1]);
  for (const { m, ins, upd } of idx.values()) { m.installed = names(ins); m.updated = names(upd); }
  return out;
}
