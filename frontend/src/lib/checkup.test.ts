import { describe, expect, it } from "vitest";
import { compare, evaluate, isPartialCheckup, safeGain, score, scoreLabel, snapshot, tripOutcome, wuError, type CheckupData, type Finding } from "./checkup";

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

  it("unidade virtual (Google Drive) não conta como disco cheio", () => {
    const g = { ...drive("G:", 15 * GB, 0.5 * GB), virtual: true };
    const f = evaluate({ now, drives: [drive("C:", 100 * GB, 50 * GB), g] } as CheckupData);
    expect(find(f, "free-G:")).toBeUndefined();
    expect(find(f, "free")?.detail).not.toContain("G:");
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
    // pouca coisa (como os 18 itens daqui): só informa, sem tirar ponto
    const poucos = evaluate({ now, bins: [bin("C:", 18, 300 * 1024)] });
    expect(find(poucos, "bin")).toMatchObject({ severity: "ok", title: "Lixeira com 18 itens (300 KB)" });
    expect(score(poucos.filter((x) => x.id === "bin"))).toBe(100);
    expect(find(evaluate({ now, bins: [bin("C:", 3000, 5 * GB)] }), "bin")).toMatchObject({ severity: "gain", optional: true });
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
    const fail = h({ failedUpdates: [{ title: "Segurança KB5132061", at: now - 2 * DAY, code: "0x80240034", preview: false }, { title: "KB-velha", at: now - 90 * DAY, code: "", preview: false }] });
    expect(find(fail, "wu-failed")).toMatchObject({ severity: "warn", title: "1 atualização do Windows falhou", go: "tools", action: "Reparar o Windows Update", tool: { id: "events" } });
    expect(find(fail, "wu-failed")!.detail).not.toContain("KB-velha");
    expect(find(fail, "wu-failed")!.detail).toContain("0x80240034: o download da atualização falhou");
    // com reinicialização pendente, o conselho é reiniciar primeiro
    expect(find(h({ rebootPending: true, failedUpdates: [{ title: "KB1", at: now - DAY, code: "0x80240034", preview: false }] }), "wu-failed")!.detail).toContain("Reinicie primeiro");
  });

  it("atualização prévia que falhou não pesa na nota (é opcional)", () => {
    const base = { rebootPending: false, rebootReasons: [], disks: [], diskNote: "", antivirus: [], avNote: "x", lastUpdate: 0, updateTitle: "", updateNote: "", durationMs: 0 };
    const f = evaluate({ now, health: { ...base, failedUpdates: [{ title: "Atualização Prévia (KB5132057)", at: now - DAY, code: "0x80240034", preview: true }] } } as CheckupData);
    expect(find(f, "wu-failed")).toBeUndefined();
    expect(find(f, "wu-preview")?.severity).toBe("ok");
  });

  it("explica os erros do Windows Update", () => {
    expect(wuError("0x80240034")).toContain("download");
    expect(wuError("0X800F081F")).toContain("DISM");
    expect(wuError("0x12345678")).toBe("erro do Windows Update");
  });

  const healthFixture = (extra: Partial<NonNullable<CheckupData["health"]>> = {}) => ({
    rebootPending: false, rebootReasons: [], disks: [], diskNote: "",
    antivirus: [{ name: "Defender", enabled: true, upToDate: true }], avNote: "",
    lastUpdate: now - DAY, updateTitle: "", failedUpdates: [], updateNote: "", durationMs: 0,
    ...extra,
  });
  const physicalDisk = (name: string, health: string) => ({ name, health, media: "SSD", status: "", size: GB });

  it("conta apenas discos confirmados como saudáveis e separa os estados inconclusivos", () => {
    const f = evaluate({ now, health: healthFixture({ disks: [physicalDisk("A", "Healthy"), physicalDisk("B", "Unknown")] }) });
    expect(find(f, "disks")).toMatchObject({ severity: "ok", title: "1 disco saudável", detail: "A (SSD)" });
    expect(find(f, "disks-unknown")).toMatchObject({ severity: "unverified", title: "1 disco não verificado" });
    expect(find(f, "disks-unknown")?.detail).toContain("B");
    expect(snapshot(f, now, 0).coverage).toBe("partial");
  });

  it("não chama de saudável nem de defeituoso um disco sem estado conclusivo", () => {
    const f = evaluate({ now, health: healthFixture({ disks: [physicalDisk("A", "Unknown"), physicalDisk("B", "")] }) });
    expect(find(f, "disks")).toBeUndefined();
    expect(find(f, "disks-unknown")?.title).toBe("2 discos não verificados");
    expect(f.some((x) => x.severity === "problem")).toBe(false);
  });

  it("mostra individualmente as consultas incompletas sem penalizá-las como falhas do computador", () => {
    const f = evaluate({ now, health: healthFixture({ diskNote: "sem resposta", avNote: "sem acesso", updateNote: "sem histórico" }) });
    for (const id of ["disks-query", "av-unverified", "wu-unverified"]) {
      expect(find(f, id)?.severity).toBe("unverified");
    }
    expect(find(f, "av")).toBeUndefined();
    expect(find(f, "wu")).toBeUndefined();
    expect(isPartialCheckup(f, 0)).toBe(true);
    expect(score(f)).toBe(score(f.filter((x) => x.severity !== "unverified")));
  });

  it("registra a cobertura ao guardar a nota, inclusive quando uma etapa externa falha", () => {
    const f = evaluate({ now, health: healthFixture({ disks: [physicalDisk("A", "Healthy")] }) });
    expect(find(f, "disks")).toMatchObject({ severity: "ok", title: "1 disco saudável" });
    expect(snapshot(f, now, 0).coverage).toBe("complete");
    expect(snapshot(f, now, 1).coverage).toBe("partial");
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

describe("check-up: verificar de novo", () => {
  const f = (id: string, severity: Finding["severity"], extra = {}): Finding => ({ id, step: "drives", severity, title: id, ...extra });

  it("separa o que foi resolvido, o que melhorou e o que apareceu", () => {
    const before = [f("startup-invalid", "warn"), f("free-C:", "problem"), f("bin", "tip"), f("junk", "tip"), f("admin", "ok")];
    const after = [f("free-C:", "warn"), f("bin", "ok"), f("junk", "tip"), f("reboot", "warn"), f("admin", "ok")];
    const d = compare(before, after);
    expect(d.resolved.map((x) => x.id)).toEqual(["startup-invalid", "bin"]);
    expect(d.improved.map((x) => x.id)).toEqual(["free-C:"]);
    expect(d.appeared.map((x) => x.id)).toEqual(["reboot"]);
  });

  it("itens não verificados não aparecem como novos nem como resolvidos", () => {
    const d = compare([f("av-unverified", "unverified"), f("bin", "tip")], [f("wu-unverified", "unverified"), f("bin", "tip")]);
    expect(d).toEqual({ resolved: [], improved: [], appeared: [] });
  });

  it("nada mudou: tudo vazio", () => {
    const same = [f("bin", "tip"), f("junk", "tip")];
    expect(compare(same, same)).toEqual({ resolved: [], improved: [], appeared: [] });
  });

  it("situação do item que você foi resolver", () => {
    const before = [f("bin", "tip"), f("free-C:", "problem"), f("startup-invalid", "warn"), f("junk", "tip")];
    expect(tripOutcome("bin", before, [f("bin", "ok")])).toBe("resolved");
    expect(tripOutcome("startup-invalid", before, [])).toBe("resolved");
    expect(tripOutcome("free-C:", before, [f("free-C:", "warn")])).toBe("improved");
    expect(tripOutcome("free-C:", before, [f("free-C:", "problem")])).toBe("same");
    expect(tripOutcome("junk", before, [f("junk", "tip")])).toBe("always");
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
