import { describe, expect, it } from "vitest";
import { evaluate, safeGain, score, scoreLabel, type CheckupData, type Finding } from "./checkup";

const DAY = 24 * 3600e3;
const GB = 1024 ** 3;
const now = Date.UTC(2026, 11, 3);

const drive = (letter: string, total: number, free: number, kind = "Disco local") =>
  ({ letter, root: letter + "\\", label: "", fileSystem: "NTFS", kind, media: "SSD", bus: "NVMe", total, free, used: total - free, ready: true, readyNote: "" });

const find = (f: Finding[], id: string) => f.find((x) => x.id === id);

describe("check-up: regras", () => {
  it("disco abaixo de 10% livre é problema; abaixo de 15%, atenção; rede não conta", () => {
    const f = evaluate({ now, drives: [drive("C:", 100 * GB, 5 * GB), drive("D:", 100 * GB, 12 * GB), drive("Z:", 100 * GB, 1 * GB, "Unidade de rede")] } as CheckupData);
    expect(find(f, "free-C:")?.severity).toBe("problem");
    expect(find(f, "free-D:")?.severity).toBe("warn");
    expect(find(f, "free-Z:")).toBeUndefined();
    expect(find(f, "free")).toBeUndefined();
  });

  it("discos com folga ficam em ordem", () => {
    const f = evaluate({ now, drives: [drive("C:", 100 * GB, 50 * GB)] } as CheckupData);
    expect(find(f, "free")?.severity).toBe("ok");
  });

  it("Proteção do Sistema desligada é problema; ponto antigo é atenção", () => {
    expect(find(evaluate({ now, restore: { enabled: false, frequencyMin: 1440 } } as CheckupData), "restore-off")?.severity).toBe("problem");
    const old = evaluate({ now, restore: { enabled: true, frequencyMin: 1440 }, restoreSpace: { measured: now, volumes: [], points: [{ seq: 1, description: "", created: now - 45 * DAY, kind: "" }], used: 0, note: "" } } as CheckupData);
    expect(find(old, "restore-old")?.severity).toBe("warn");
    const recent = evaluate({ now, restore: { enabled: true, frequencyMin: 1440 }, restoreSpace: { measured: now, volumes: [], points: [{ seq: 1, description: "", created: now - 3 * DAY, kind: "" }], used: 0, note: "" } } as CheckupData);
    expect(find(recent, "restore")?.severity).toBe("ok");
  });

  it("inicialização: inválidas são atenção; muitos programas não são erro", () => {
    const item = (i: number, extra = {}) => ({ id: "s" + i, canToggle: true, enabled: true, microsoft: false, source: "run", fileState: "ok", ...extra });
    const many = Array.from({ length: 22 }, (_, i) => item(i));
    const f = evaluate({ now, startup: { items: [...many, item(99, { fileState: "missing" })], durationMs: 0, warning: "" } } as unknown as CheckupData);
    expect(find(f, "startup-invalid")?.severity).toBe("warn");
    expect(f.filter((x) => x.id.startsWith("startup") && x.severity === "tip")).toEqual([]);
    const ok = evaluate({ now, startup: { items: many, durationMs: 0, warning: "" } } as unknown as CheckupData);
    expect(find(ok, "startup")?.severity).toBe("ok");
  });

  it("sobras: só avisa quando foram procuradas e encontradas, com botão para elas", () => {
    const f = evaluate({ now, leftovers: [{ id: "r1", name: "App A", count: 0, bytes: 0 }, { id: "r2", name: "App B", count: 3, bytes: 10 * 1024 }, { id: "r3", name: "App C", count: 2, bytes: 2 * GB }] });
    expect(find(f, "left-r1")).toBeUndefined();
    expect(find(f, "left-r2")).toMatchObject({ severity: "tip", leftover: "r2", go: "apps" });
    expect(find(f, "left-r3")).toMatchObject({ severity: "gain", bytes: 2 * GB });
  });

  it("programa só no registro: um achado por programa, que acha ele na lista; componentes do Windows ficam fora", () => {
    const f = evaluate({ now, apps: { apps: [{ id: "a", name: "Velho", orphan: true, system: false }, { id: "b", name: "Comp", orphan: true, system: true }], storeError: "", durationMs: 0 } } as unknown as CheckupData);
    expect(find(f, "orphan-a")).toMatchObject({ find: "Velho", go: "apps" });
    expect(find(f, "orphan-b")).toBeUndefined();
  });

  it("arquivos inúteis: sem varredura, sempre vira sugestão de buscar", () => {
    expect(find(evaluate({ now }), "junk")).toMatchObject({ severity: "tip", go: "junk" });
  });

  it("Lixeira é ganho opcional; hibernação e discos virtuais não entram no check-up", () => {
    const f = evaluate({
      now,
      sys: { drive: "C:", free: 0, capacity: 0, excluded: [], durationMs: 0,
        categories: [{ id: "temp", recommended: true, sizeKnown: true, size: 2 * GB }, { id: "x", recommended: false, sizeKnown: true, size: 9 * GB }],
        consumers: [{ id: "h", kind: "hiber", name: "Hibernação", state: "full", size: 25 * GB, actions: [] }, { id: "w", kind: "wsl", name: "Ubuntu", size: 40 * GB, actions: ["compact"] }] },
      bins: [{ volume: "C:", available: true, used: 3 * GB, items: 10, max: 0, note: "" }],
    } as unknown as CheckupData);
    expect(find(f, "sys")?.bytes).toBe(2 * GB);
    expect(find(f, "hiber")).toBeUndefined();
    expect(find(f, "vdisk-w")).toBeUndefined();
    expect(find(f, "bin")?.optional).toBe(true);
    expect(safeGain(f)).toBe(2 * GB);
  });

  it("Lixeira: sempre diz quantos itens tem, somando todos os discos", () => {
    const bin = (volume: string, items: number, used: number) => ({ volume, available: true, used, items, max: 0, note: "" });
    const pequena = find(evaluate({ now, bins: [bin("C:", 120, 300 * 1024 ** 2), bin("D:", 5, 50 * 1024 ** 2)] }), "bin")!;
    expect(pequena).toMatchObject({ severity: "tip", openBin: true });
    expect(pequena.title).toBe("Lixeira com 125 itens (350 MB)");
    expect(pequena.detail).toContain("C: 120 itens");
    expect(pequena.detail).toContain("D: 5 itens");
    expect(find(evaluate({ now, bins: [bin("C:", 0, 0)] }), "bin")).toMatchObject({ severity: "ok", title: "Lixeira vazia" });
    expect(find(evaluate({ now, bins: [bin("C:", 1, 1)] }), "bin")!.title).toBe("Lixeira com 1 item (1 KB)");
    expect(find(evaluate({ now, bins: [{ ...bin("Z:", 0, 0), available: false }] }), "bin")).toBeUndefined();
  });

  it("saúde do Windows: reinicialização, discos, antivírus e atualizações", () => {
    const base = { rebootPending: false, rebootReasons: [], disks: [], diskNote: "", antivirus: [], avNote: "", lastUpdate: 0, updateTitle: "", failedUpdates: [], updateNote: "", durationMs: 0 };
    const h = (x: object) => evaluate({ now, health: { ...base, ...x } } as CheckupData);
    expect(find(h({ rebootPending: true, rebootReasons: ["atualizações do Windows instaladas"] }), "reboot")?.severity).toBe("warn");
    expect(find(h({}), "reboot")?.severity).toBe("ok");
    const disk = (name: string, health: string) => ({ name, media: "SSD", health, status: "OK", size: GB });
    expect(find(h({ disks: [disk("A", "Healthy"), disk("B", "Warning")] }), "disk-B")?.severity).toBe("problem");
    expect(find(h({ disks: [disk("A", "Healthy")] }), "disks")?.severity).toBe("ok");
    expect(find(h({ disks: [disk("A", "Unknown")] }), "disk-A")).toBeUndefined();
    // antivírus: Defender passivo com Kaspersky ligado está em ordem
    expect(find(h({ antivirus: [{ name: "Windows Defender", enabled: false, upToDate: true }, { name: "Kaspersky", enabled: true, upToDate: true }] }), "av")).toMatchObject({ severity: "ok", title: "Antivírus ativo: Kaspersky" });
    expect(find(h({ antivirus: [{ name: "Windows Defender", enabled: false, upToDate: true }] }), "av")?.severity).toBe("problem");
    expect(find(h({ antivirus: [{ name: "X", enabled: true, upToDate: false }] }), "av")?.severity).toBe("warn");
    expect(find(h({ antivirus: [] }), "av")?.severity).toBe("warn");
    expect(find(h({ antivirus: [], avNote: "não respondeu" }), "av")).toBeUndefined();
    // atualizações
    expect(find(h({ lastUpdate: now - 60 * DAY }), "wu-old")?.severity).toBe("warn");
    expect(find(h({ lastUpdate: now - 2 * DAY, updateTitle: "KB1" }), "wu")).toMatchObject({ severity: "ok", title: "Última atualização do Windows: há 2 dias" });
    const fail = h({ failedUpdates: [{ title: "KB5132057", at: now - 2 * DAY }, { title: "KB-velha", at: now - 90 * DAY }] });
    expect(find(fail, "wu-failed")).toMatchObject({ severity: "warn", title: "1 atualização do Windows falhou" });
    expect(find(fail, "wu-failed")!.detail).not.toContain("KB-velha");
  });

  it("toda etapa que rodou aparece no resultado, nem que seja em ordem", () => {
    const full: CheckupData = {
      now,
      drives: [drive("C:", 100 * GB, 50 * GB)],
      restore: { enabled: true, frequencyMin: 1440 }, restoreSpace: null,
      about: { system: { elevated: false, bootTime: now - DAY } },
      health: { rebootPending: false, rebootReasons: [], disks: [], diskNote: "", antivirus: [{ name: "Defender", enabled: true, upToDate: true }], avNote: "", lastUpdate: 0, updateTitle: "", failedUpdates: [], updateNote: "", durationMs: 0 },
      startup: { items: [], durationMs: 0, warning: "" },
      sys: { drive: "C:", free: 0, capacity: 0, categories: [], consumers: [], excluded: [], durationMs: 0 },
      leftovers: [], apps: { apps: [], storeError: "", durationMs: 0 },
      bins: [{ volume: "C:", available: true, used: 0, items: 0, max: 0, note: "" }],
      update: { current: "3.0.2", latest: "3.0.2", newer: false, name: "", url: "", notes: "", published: 0, source: "web" },
      lastScan: { finishedAt: now - DAY },
    } as unknown as CheckupData;
    const steps = new Set(evaluate(full).map((x) => x.step));
    for (const s of ["drives", "restore", "about", "health", "startup", "sys", "apps", "bin", "update", "scan", "junk"]) expect(steps).toContain(s);
    expect(score(evaluate(full))).toBe(98); // só o lembrete dos arquivos inúteis
  });

  it("etapa que falhou não gera achado (só fica o lembrete dos arquivos inúteis)", () => {
    expect(evaluate({ now }).map((x) => x.id)).toEqual(["junk"]);
  });

  it("análise de espaço: nenhuma ou antiga vira sugestão", () => {
    expect(find(evaluate({ now, lastScan: null }), "scan")?.severity).toBe("tip");
    expect(find(evaluate({ now, lastScan: { finishedAt: now - 40 * DAY } } as CheckupData), "scan")?.severity).toBe("tip");
    expect(find(evaluate({ now, lastScan: { finishedAt: now - 2 * DAY } } as CheckupData), "scan")?.severity).toBe("ok");
  });
});

describe("check-up: nota", () => {
  it("tudo em ordem dá 100", () => {
    expect(score([{ id: "a", step: "drives", severity: "ok", title: "" }])).toBe(100);
  });
  it("problemas pesam mais que atenção, e a nota nunca fica negativa", () => {
    const p: Finding = { id: "p", step: "drives", severity: "problem", title: "" };
    const w: Finding = { id: "w", step: "drives", severity: "warn", title: "" };
    expect(score([p])).toBeLessThan(score([w]));
    expect(score(Array(10).fill(p))).toBe(0);
  });
  it("muito espaço para liberar desconta um pouco", () => {
    expect(score([{ id: "g", step: "sys", severity: "gain", title: "", bytes: 30 * GB }])).toBe(92);
    expect(score([{ id: "g", step: "sys", severity: "gain", title: "", bytes: 30 * GB, optional: true }])).toBe(100);
  });
  it("faixas da nota", () => {
    expect(scoreLabel(95).text).toBe("Excelente");
    expect(scoreLabel(80).text).toBe("Bom");
    expect(scoreLabel(60).tone).toBe("warn");
    expect(scoreLabel(30).tone).toBe("danger");
  });
});
