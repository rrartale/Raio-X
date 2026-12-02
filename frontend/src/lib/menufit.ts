// Altura dos itens do menu lateral: encolhe o bastante para todos caberem na
// janela sem barra de rolagem, e não passa do tamanho confortável.

/** Espaço entre um item e outro (e antes do primeiro e depois do último). */
export const MENU_GAP = 2;
export const MENU_ITEM_MIN = 28;
export const MENU_ITEM_MAX = 38;

/**
 * Altura de cada item para `count` itens caberem em `avail` px. Abaixo de
 * MENU_ITEM_MIN o texto ficaria apertado: aí o menu rola.
 */
export function menuItemHeight(avail: number, count: number): number {
  if (!(avail > 0) || count <= 0) return MENU_ITEM_MAX;
  const h = Math.floor((avail - MENU_GAP * (count + 1)) / count);
  return Math.max(MENU_ITEM_MIN, Math.min(MENU_ITEM_MAX, h));
}
