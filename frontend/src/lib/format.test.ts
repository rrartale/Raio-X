import { describe, expect, it } from "vitest";
import { baseName, calendarDays, dirName, errMsg, fmtBytes, fmtDuration, fmtPct, norm, pct, plural, relDays } from "./format";

// Datas montadas no fuso do computador (new Date(ano, mês, dia, hora)):
// os testes valem em qualquer fuso.
const at = (y: number, m: number, d: number, h = 12, min = 0) => new Date(y, m - 1, d, h, min).getTime();

describe("calendarDays (hoje/ontem pelo calendário)", () => {
  const now = at(2026, 11, 28, 9, 0);

  it("mesmo dia é 0, mesmo de madrugada", () => {
    expect(calendarDays(at(2026, 11, 28, 0, 1), now)).toBe(0);
    expect(calendarDays(at(2026, 11, 28, 8, 59), now)).toBe(0);
  });

  it("ontem às 23h é 1 dia, mesmo tendo passado poucas horas", () => {
    expect(calendarDays(at(2026, 11, 27, 23, 30), now)).toBe(1);
  });

  it("ontem de manhã também é 1 dia (não conta blocos de 24 h)", () => {
    expect(calendarDays(at(2026, 11, 27, 6, 0), now)).toBe(1);
  });

  it("atravessa mês e ano", () => {
    expect(calendarDays(at(2026, 10, 31), at(2026, 11, 1))).toBe(1);
    expect(calendarDays(at(2025, 12, 31), at(2026, 1, 1))).toBe(1);
    expect(calendarDays(at(2025, 11, 28), now)).toBe(365);
  });

  it("data no futuro dá número negativo", () => {
    expect(calendarDays(at(2026, 11, 29), now)).toBe(-1);
  });
});

describe("relDays", () => {
  const ago = (days: number) => Date.now() - days * 86400000;
  it("hoje, ontem, dias, meses e anos", () => {
    expect(relDays(Date.now())).toBe("hoje");
    expect(relDays(Date.now() + 86400000)).toBe("hoje"); // futuro não vira "há -1 dias"
    expect(relDays(ago(1))).toBe("ontem");
    expect(relDays(ago(10))).toBe("há 10 dias");
    expect(relDays(ago(90))).toBe("há 3 meses");
    expect(relDays(ago(800))).toBe("há 2 anos");
  });
});

describe("fmtBytes", () => {
  it("bytes no singular e no plural", () => {
    expect(fmtBytes(0)).toBe("0 bytes");
    expect(fmtBytes(1)).toBe("1 byte");
    expect(fmtBytes(1023)).toBe("1.023 bytes");
  });
  it("KB, MB, GB e TB com vírgula", () => {
    expect(fmtBytes(1024)).toBe("1 KB");
    expect(fmtBytes(1536)).toBe("1,5 KB");
    expect(fmtBytes(5 * 1024 ** 2)).toBe("5 MB");
    expect(fmtBytes(60.8 * 1024 ** 3)).toBe("60,8 GB");
    expect(fmtBytes(890 * 1024 ** 3)).toBe("890 GB"); // 100 ou mais: sem casa decimal
    expect(fmtBytes(2 * 1024 ** 4)).toBe("2 TB");
  });
  it("valor vazio vira 0", () => {
    expect(fmtBytes(undefined)).toBe("0 bytes");
    expect(fmtBytes(null)).toBe("0 bytes");
  });
});

describe("outros formatos", () => {
  it("fmtDuration", () => {
    expect(fmtDuration(0)).toBe("0 s");
    expect(fmtDuration(45_400)).toBe("45 s");
    expect(fmtDuration(125_000)).toBe("2 min 5 s");
  });
  it("plural com separador de milhar", () => {
    expect(plural(1, "arquivo", "arquivos")).toBe("1 arquivo");
    expect(plural(0, "arquivo", "arquivos")).toBe("0 arquivos");
    expect(plural(1786, "arquivo", "arquivos")).toBe("1.786 arquivos");
  });
  it("pct e fmtPct", () => {
    expect(pct(1, 0)).toBe(0);
    expect(pct(890, 951)).toBeCloseTo(93.59, 1);
    expect(fmtPct(93.586)).toBe("93,6%");
    expect(fmtPct(19, 0)).toBe("19%");
  });
  it("norm ignora acentos e maiúsculas", () => {
    expect(norm("Inicialização")).toBe("inicializacao");
    expect(norm(undefined)).toBe("");
  });
  it("baseName e dirName com barra do Windows", () => {
    expect(baseName("C:\\Users\\voce\\arquivo.txt")).toBe("arquivo.txt");
    expect(dirName("C:\\Users\\voce\\arquivo.txt")).toBe("C:\\Users\\voce");
  });
  it("errMsg aceita Error, texto e vazio", () => {
    expect(errMsg(new Error("falhou"))).toBe("falhou");
    expect(errMsg("texto")).toBe("texto");
    expect(errMsg(null)).toBe("Erro desconhecido");
  });
});
