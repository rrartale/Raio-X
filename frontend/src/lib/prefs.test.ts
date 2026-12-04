import { beforeEach, describe, expect, it } from "vitest";
import { getPreload, getScanView, getUpdateCheck, setPreload, setScanView, setUpdateCheck } from "./prefs";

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
  it("vem ligada", () => expect(getUpdateCheck()).toBe(true));
  it("desliga e liga", () => {
    setUpdateCheck(false); expect(getUpdateCheck()).toBe(false);
    setUpdateCheck(true); expect(getUpdateCheck()).toBe(true);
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
