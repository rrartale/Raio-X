import { describe, expect, it } from "vitest";
import { MENU_GAP, MENU_ITEM_MAX, MENU_ITEM_MIN, menuItemHeight } from "./menufit";

const total = (h: number, n: number) => n * h + MENU_GAP * (n + 1);

describe("menuItemHeight", () => {
  it("usa o tamanho confortável quando sobra espaço", () => {
    expect(menuItemHeight(900, 16)).toBe(MENU_ITEM_MAX);
  });

  it("encolhe para todos os itens caberem sem rolar", () => {
    for (const avail of [494, 514, 540, 572, 600, 640]) {
      const h = menuItemHeight(avail, 16);
      expect(h).toBeGreaterThanOrEqual(MENU_ITEM_MIN);
      expect(h).toBeLessThanOrEqual(MENU_ITEM_MAX);
      expect(total(h, 16)).toBeLessThanOrEqual(avail);
    }
  });

  it("cabe na menor janela que o app permite", () => {
    // janela de 700 px: medidos 494 px livres para o menu
    expect(total(menuItemHeight(494, 16), 16)).toBeLessThanOrEqual(494);
  });

  it("não encolhe além do mínimo: aí o menu rola", () => {
    expect(menuItemHeight(300, 16)).toBe(MENU_ITEM_MIN);
  });

  it("desconta os títulos dos grupos", () => {
    const h = menuItemHeight(700, 16, 104);
    expect(h).toBeLessThan(menuItemHeight(700, 16));
    expect(total(h, 16) + 104).toBeLessThanOrEqual(700);
  });

  it("aguenta medida ainda desconhecida", () => {
    expect(menuItemHeight(0, 16)).toBe(MENU_ITEM_MAX);
    expect(menuItemHeight(600, 0)).toBe(MENU_ITEM_MAX);
  });
});
