import { beforeEach, describe, expect, it } from "vitest";
import { getPreload, setPreload } from "./prefs";

describe("pré-carga", () => {
  beforeEach(() => {
    const m = new Map<string, string>();
    globalThis.localStorage = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) } as Storage;
  });
  it("vem ligada", () => expect(getPreload()).toBe(true));
  it("desliga e liga", () => {
    setPreload(false); expect(getPreload()).toBe(false);
    setPreload(true); expect(getPreload()).toBe(true);
  });
});
