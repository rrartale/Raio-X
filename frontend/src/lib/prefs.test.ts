import { beforeEach, describe, expect, it } from "vitest";
import { getPreload, getScanView, getUpdateCheck, markUpdateChecked, setPreload, setScanView, setUpdateCheck, updateCheckDue } from "./prefs";

beforeEach(() => {
  const m = new Map<string, string>();
  globalThis.localStorage = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) } as Storage;
});

describe("pré-carga", () => {
  it("vem ligada", () => expect(getPreload()).toBe(true));
  it("desliga e liga", () => {
    setPreload(false); expect(getPreload()).toBe(false);
    setPreload(true); expect(getPreload()).toBe(true);
  });
});

describe("versão nova", () => {
  const H = 3600e3;
  it("vem ligada e consulta na primeira abertura", () => {
    expect(getUpdateCheck()).toBe(true);
    expect(updateCheckDue(1000 * H)).toBe(true);
  });
  it("só uma vez por dia", () => {
    markUpdateChecked(1000 * H);
    expect(updateCheckDue(1010 * H)).toBe(false);
    expect(updateCheckDue(1025 * H)).toBe(true);
  });
  it("relógio que voltou no tempo não trava a consulta", () => {
    markUpdateChecked(1000 * H);
    expect(updateCheckDue(900 * H)).toBe(true);
  });
  it("desligada não consulta", () => {
    setUpdateCheck(false);
    expect(updateCheckDue(1000 * H)).toBe(false);
    setUpdateCheck(true);
    expect(updateCheckDue(1000 * H)).toBe(true);
  });
});

describe("visão da Análise de espaço", () => {
  it("começa em barras e lembra o mapa", () => {
    expect(getScanView()).toBe("bars");
    setScanView("map"); expect(getScanView()).toBe("map");
    setScanView("bars"); expect(getScanView()).toBe("bars");
  });
  it("valor desconhecido volta para barras", () => {
    localStorage.setItem("raiox.scan.view", "outra-coisa");
    expect(getScanView()).toBe("bars");
  });
});
