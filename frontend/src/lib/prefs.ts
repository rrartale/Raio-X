// Preferências simples deste computador, guardadas no navegador interno do app.

const PRELOAD_KEY = "raiox.preload";

/** Carregar as outras telas em segundo plano logo ao abrir (padrão: sim). */
export function getPreload(): boolean {
  try { return localStorage.getItem(PRELOAD_KEY) !== "0"; } catch { return true; }
}

export function setPreload(on: boolean) {
  try { localStorage.setItem(PRELOAD_KEY, on ? "1" : "0"); } catch { /* sem armazenamento: fica o padrão */ }
}
