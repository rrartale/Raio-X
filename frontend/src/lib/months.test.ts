import { describe, expect, it } from "vitest";
import { appsByMonth, type MonthApp } from "./months";

const at = (y: number, m: number, d: number) => new Date(y, m - 1, d, 12).getTime();
const app = (name: string, installed: number, updated = 0, kind = "win32"): MonthApp => ({ name, installed, updated, kind });

describe("appsByMonth", () => {
  const now = new Date(2026, 11, 2); // 2 de dezembro de 2026
  const months = appsByMonth([
    app("Editor", at(2026, 11, 3), at(2026, 12, 1)),
    app("Jogo", at(2026, 11, 20)),
    app("Antigo", at(2024, 5, 1), at(2026, 11, 20)),
    app("Loja", at(2026, 11, 10), 0, "store"),
    app("Sem data", 0, 0),
    app("Virada", at(2026, 1, 1)),
    app("Fora da janela", at(2025, 12, 31)),
  ], now);
  const by = (label: string) => months.find((m) => m.label === label)!;

  it("devolve 12 meses, do atual para trás", () => {
    expect(months).toHaveLength(12);
    expect(months[0].label).toBe("dez/26");
    expect(months[1].label).toBe("nov/26");
    expect(months[11].label).toBe("jan/26");
  });

  it("põe cada programa no mês em que entrou e no mês em que foi atualizado", () => {
    expect(by("nov/26").installed).toEqual(["Jogo", "Editor"]); // mais recente primeiro
    expect(by("dez/26").updated).toEqual(["Editor"]);
    expect(by("dez/26").installed).toEqual([]);
    expect(by("jan/26").installed).toEqual(["Virada"]);
  });

  it("conta a data dos apps da Store como atualização", () => {
    expect(by("nov/26").updated).toEqual(["Antigo", "Loja"]);
    expect(by("nov/26").installed).not.toContain("Loja");
  });

  it("ignora o que não tem data ou ficou fora dos 12 meses", () => {
    const all = months.flatMap((m) => m.installed.concat(m.updated));
    expect(all).not.toContain("Sem data");
    expect(all).not.toContain("Fora da janela");
  });

  it("aceita outra quantidade de meses e lista vazia", () => {
    expect(appsByMonth([], now, 3).map((m) => m.label)).toEqual(["dez/26", "nov/26", "out/26"]);
  });
});
