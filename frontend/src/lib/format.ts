export const nf = new Intl.NumberFormat("pt-BR");

export const norm = (s: string | undefined | null) =>
  String(s || "").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();

export function fmtBytes(n: number | undefined | null): string {
  let v = Number(n || 0);
  if (v < 1024) return nf.format(v) + (v === 1 ? " byte" : " bytes");
  const u = ["KB", "MB", "GB", "TB", "PB"];
  let i = -1;
  do { v /= 1024; i++; } while (v >= 1024 && i < u.length - 1);
  return v.toLocaleString("pt-BR", { maximumFractionDigits: v >= 100 ? 0 : 1 }) + " " + u[i];
}

export function fmtDate(ms: number | undefined | null, withTime = false): string {
  if (!ms) return "—";
  const d = new Date(ms);
  const s = d.toLocaleDateString("pt-BR");
  return withTime ? s + " " + d.toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" }) : s;
}

export function fmtDuration(ms: number): string {
  const s = Math.round((ms || 0) / 1000);
  if (s < 60) return s + " s";
  const m = Math.floor(s / 60);
  return m + " min " + (s % 60) + " s";
}

/** Dias de calendário (no fuso do computador) entre a data e hoje: o que foi
 *  ontem às 23h é "ontem", mesmo que tenham passado só algumas horas. */
export function calendarDays(ms: number, now = Date.now()): number {
  const a = new Date(ms), b = new Date(now);
  const da = new Date(a.getFullYear(), a.getMonth(), a.getDate()).getTime();
  const db = new Date(b.getFullYear(), b.getMonth(), b.getDate()).getTime();
  return Math.round((db - da) / 86400000); // arredonda: dias de 23 ou 25 h no horário de verão
}

export function relDays(ms: number): string {
  const days = calendarDays(ms);
  if (days <= 0) return "hoje";
  if (days === 1) return "ontem";
  if (days < 60) return "há " + days + " dias";
  if (days < 730) return "há " + Math.round(days / 30.4) + " meses";
  return "há " + Math.floor(days / 365) + " anos";
}

export const plural = (n: number, one: string, many: string) => nf.format(n) + " " + (n === 1 ? one : many);

export const errMsg = (e: unknown) => String((e as { message?: string })?.message || e || "Erro desconhecido");

export const pct = (part: number, total: number) => (total > 0 ? (part / total) * 100 : 0);

export const fmtPct = (v: number, digits = 1) => v.toLocaleString("pt-BR", { maximumFractionDigits: digits, minimumFractionDigits: digits }) + "%";

export const baseName = (p: string) => p.split("\\").pop() || p;
export const dirName = (p: string) => p.split("\\").slice(0, -1).join("\\");
