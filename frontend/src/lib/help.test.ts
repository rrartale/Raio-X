import { describe, expect, it } from "vitest";
import { HELP } from "./help";

// Mesmas telas do Shell.tsx (as do menu e a Auditoria do Windows Installer,
// que abre de dentro de Ferramentas). Se uma tela nova entrar no menu sem
// ajuda, o TypeScript já reclama (HELP é Record<ViewKey, …>); aqui o teste
// confere que nenhuma ajuda ficou vazia ou pela metade.
const VIEWS = ["home", "checkup", "drives", "scan", "apps", "startup", "system", "junk", "empty", "dups", "projects", "repo", "organize", "tools", "msi", "history", "settings", "about"];

describe("ajuda das telas", () => {
  it("existe para todas as telas do menu, e só para elas", () => {
    expect(Object.keys(HELP).sort()).toEqual([...VIEWS].sort());
  });

  for (const v of VIEWS) {
    it(`"${v}" tem resumo, passo a passo e segurança`, () => {
      const h = HELP[v as keyof typeof HELP];
      expect(h.intro.length).toBeGreaterThan(40);
      expect(h.steps.length).toBeGreaterThan(0);
      expect(h.safety.length).toBeGreaterThan(0);
      for (const s of [...h.steps, ...h.safety, ...(h.tips || [])]) expect(s.trim()).not.toBe("");
      for (const [t, d] of h.terms || []) {
        expect(t.trim()).not.toBe("");
        expect(d.trim()).not.toBe("");
      }
    });
  }
});
