// Preferências simples deste computador, guardadas no navegador interno do app.

const PRELOAD_KEY = "raiox.preload";

/** Carregar as outras telas em segundo plano logo ao abrir (padrão: sim). */
export function getPreload(): boolean {
  try { return localStorage.getItem(PRELOAD_KEY) !== "0"; } catch { return true; }
}

export function setPreload(on: boolean) {
  try { localStorage.setItem(PRELOAD_KEY, on ? "1" : "0"); } catch { /* sem armazenamento: fica o padrão */ }
}

const UPDATES_KEY = "raiox.updates";
const UPDATES_AT_KEY = "raiox.updatesCheckedAt";
const DAY = 24 * 3600e3;

/** Procurar versão nova ao abrir o app (padrão: sim). */
export function getUpdateCheck(): boolean {
  try { return localStorage.getItem(UPDATES_KEY) !== "0"; } catch { return true; }
}

export function setUpdateCheck(on: boolean) {
  try { localStorage.setItem(UPDATES_KEY, on ? "1" : "0"); } catch { /* fica o padrão */ }
}

/** Na abertura, consulta no máximo uma vez por dia. */
export function updateCheckDue(now = Date.now()): boolean {
  if (!getUpdateCheck()) return false;
  try {
    const last = Number(localStorage.getItem(UPDATES_AT_KEY) || 0);
    return !(last > 0 && last <= now && now - last < DAY);
  } catch { return true; }
}

export function markUpdateChecked(now = Date.now()) {
  try { localStorage.setItem(UPDATES_AT_KEY, String(now)); } catch { /* sem armazenamento */ }
}

const SCAN_VIEW_KEY = "raiox.scan.view";
export type ScanViewMode = "bars" | "map";

/** Como a Análise de espaço mostra as pastas: barras (padrão) ou mapa. */
export function getScanView(): ScanViewMode {
  try { return localStorage.getItem(SCAN_VIEW_KEY) === "map" ? "map" : "bars"; } catch { return "bars"; }
}

export function setScanView(m: ScanViewMode) {
  try { localStorage.setItem(SCAN_VIEW_KEY, m); } catch { /* fica o padrão */ }
}
