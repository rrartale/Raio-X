// Backend simulado para ver a interface no navegador (npm run mock). Nenhum
// arquivo é lido ou alterado: tudo aqui é fictício.
import type * as T from "./types";

export const isMock = true;

type Cb = (d: unknown) => void;
const subs = new Map<string, Set<Cb>>();
export function onEvent<D>(name: string, cb: (data: D) => void): () => void {
  const set = subs.get(name) || new Set<Cb>();
  set.add(cb as Cb);
  subs.set(name, set);
  return () => set.delete(cb as Cb);
}
const emit = (name: string, data: unknown) => subs.get(name)?.forEach((cb) => cb(data));
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));
const GB = 1024 ** 3, MB = 1024 ** 2;
const DAY = 86400000;
const now = Date.now();
let seq = 1;
const nid = () => "m" + seq++;

export async function GetAppInfo(): Promise<T.AppInfo> {
  return { version: "2.4.0 (prévia)", journalDir: "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\operacoes", initError: "" };
}
export async function GetDrives(): Promise<T.Drive[]> {
  await wait(300);
  return [
    { letter: "C:", root: "C:\\", label: "Windows", fileSystem: "NTFS", kind: "Disco local", media: "SSD", bus: "NVMe", total: 953 * GB, free: 88 * GB, used: 865 * GB, ready: true, virtual: false, readyNote: "" },
    { letter: "D:", root: "D:\\", label: "Dados", fileSystem: "NTFS", kind: "Disco local", media: "HD", bus: "SATA", total: 1863 * GB, free: 702 * GB, used: 1161 * GB, ready: true, virtual: false, readyNote: "" },
    { letter: "E:", root: "E:\\", label: "Pendrive", fileSystem: "exFAT", kind: "Unidade removível", media: "Tipo não identificado", bus: "USB", total: 58 * GB, free: 12 * GB, used: 46 * GB, ready: true, virtual: false, readyNote: "" },
    { letter: "G:", root: "G:\\", label: "Google Drive", fileSystem: "FAT32", kind: "Disco local", media: "Tipo não identificado", bus: "", total: 15 * GB, free: 0.5 * GB, used: 14.5 * GB, ready: true, virtual: true, readyNote: "" },
    { letter: "Z:", root: "Z:\\", label: "Rede", fileSystem: "", kind: "Unidade de rede", media: "Tipo não identificado", bus: "", total: 0, free: 0, used: 0, ready: false, virtual: false, readyNote: "A unidade de rede não respondeu." },
  ];
}
export async function PickFolder(_t: string) { return "D:\\Projetos"; }
export async function CheckWorkFolder(path: string): Promise<T.CheckResult> { return { path, ok: true, reason: "" }; }

let scanRoot = "";
export async function StartScan(path: string) {
  const id = nid();
  scanRoot = path;
  (async () => {
    for (let i = 1; i <= 6; i++) {
      await wait(350);
      emit("scan:progress", { scanId: id, current: path + "\\Users\\voce\\pasta" + i, files: i * 41234, dirs: i * 3100, bytes: i * 61 * GB, denied: i * 2, elapsedMs: i * 350, running: true, cancelled: false, partial: false, error: "" });
    }
    emit("scan:done", await GetScanSummary(id));
  })();
  return id;
}
export async function CancelScan() {}
export async function GetScanSummary(id: string): Promise<T.ScanSummary> {
  const cats: [string, string, number, number][] = [["video", "Vídeos", 212, 340], ["dev", "Desenvolvimento", 148, 512000], ["sistema", "Sistema e programas", 131, 90210], ["foto", "Fotos e imagens", 96, 41200], ["compactado", "Compactados", 61, 410], ["instalador", "Instaladores", 43, 220], ["documento", "Documentos", 22, 8100], ["audio", "Áudio", 18, 3200], ["disco", "Imagens de disco", 14, 6], ["planilha", "Planilhas", 3, 640], ["outros", "Outros", 37, 22000]];
  return {
    scanId: id, root: scanRoot, files: 247_402, dirs: 18_630, bytes: 785 * GB, partial: false, cancelled: false,
    denied: ["C:\\System Volume Information", "C:\\Users\\Default\\AppData\\Local\\Temp"], deniedTotal: 2, errors: [], linksSkipped: 14,
    categories: cats.map(([key, label, gb, files]) => ({ key, label, bytes: gb * GB, files })), durationMs: 2100, finishedAt: now,
  };
}
// Última análise guardada: na prévia, uma análise do C:\ feita ontem.
export async function OpenLastScan(): Promise<T.ScanSummary | null> {
  await wait(500);
  scanRoot = "C:\\";
  return { ...(await GetScanSummary(nid())), finishedAt: now - 26 * 3600e3, durationMs: 47_000 };
}
export async function GetScanGrowth(_id: string): Promise<T.ScanGrowth | null> {
  const r = scanRoot.replace(/\\$/, "");
  const it = (rel: string, before: number, after: number, extra: Partial<T.GrowthItem> = {}): T.GrowthItem => ({ path: r + "\\" + rel, rel, before, after, delta: after - before, new: false, gone: false, ...extra });
  return {
    root: scanRoot, prevAt: now - 9 * DAY, prevBytes: 771 * GB, prevFiles: 239_880, bytes: 785 * GB, files: 247_402,
    grew: [
      it("Users\\voce\\AppData\\Local\\Docker", 18 * GB, 27 * GB),
      it("Jogos\\Steam\\steamapps", 140 * GB, 146 * GB),
      it("Users\\voce\\Downloads", 3 * GB, 4.2 * GB),
      it("Projetos\\novo-app", 0, 820 * MB, { new: true }),
    ],
    shrank: [
      it("Windows\\SoftwareDistribution", 6 * GB, 1.1 * GB),
      it("Temp\\instaladores", 2.4 * GB, 0, { gone: true }),
    ],
  };
}
const FOLDERS = ["Users", "Program Files", "Windows", "ProgramData", "Program Files (x86)", "Jogos", "VMs", "Projetos", "Downloads antigos", "Fotos", "Backup", "Temp", "Drivers"];
const CRITICAL: Record<string, string> = { Installer: "Cache do Windows Installer", WinSxS: "Repositório de componentes (WinSxS)", System32: "System32" };
export async function GetLevel(_id: string, path: string): Promise<T.Level> {
  const depth = path.split("\\").filter(Boolean).length;
  const base = path.replace(/\\$/, "");
  const inWindows = /^[a-z]:\\windows$/i.test(base);
  const inside = Object.keys(CRITICAL).find((k) => base.toLowerCase().includes("\\windows\\" + k.toLowerCase())) || "";
  const names = inWindows ? [...Object.keys(CRITICAL), ...FOLDERS.slice(3)] : FOLDERS;
  const children = names.map((n, i) => ({ name: depth > 1 && !(inWindows && CRITICAL[n]) ? n + " " + depth : n, path: base + "\\" + n, protected: inside ? CRITICAL[inside] : inWindows ? CRITICAL[n] || "" : "", size: Math.round((260 / (i + 1.3)) * GB / depth), files: 5000 - i * 300, percent: 0, denied: i === 11, hasSub: depth < 4 }));
  const total = children.reduce((s, c) => s + c.size, 0) + 3 * GB;
  children.forEach((c) => { c.percent = (c.size / total) * 100; });
  const parts = path.split("\\").filter(Boolean);
  const crumbs = parts.map((p, i) => ({ name: i === 0 ? p + "\\" : p, path: parts.slice(0, i + 1).join("\\") + (i === 0 ? "\\" : "") }));
  return { path, size: total, files: 120000, ownFiles: 12, ownSize: 3 * GB, denied: false, children, breadcrumbs: crumbs,
    protected: inside ? CRITICAL[inside] : "", protectedWhy: inside ? "O Windows usa esta pasta para reparar, atualizar e desinstalar programas e componentes." : "" };
}
export async function GetTopFiles(_id: string, path: string): Promise<T.FileEntry[]> {
  const exts: [string, string, string][] = [[".mp4", "Vídeo MP4", "video"], [".iso", "Imagem de disco", "disco"], [".zip", "Arquivo ZIP", "compactado"], [".vhdx", "Disco virtual", "disco"], [".exe", "Aplicativo", "instalador"], [".mkv", "Vídeo MKV", "video"], [".psd", "Imagem do Photoshop", "foto"], ["", "Arquivo", "outros"]];
  return Array.from({ length: 400 }, (_, i) => {
    const [ext, type, category] = exts[i % exts.length];
    const dir = path.replace(/\\$/, "") + "\\Users\\voce\\" + ["Vídeos", "Downloads", "Documentos", "VMs"][i % 4];
    return { name: `arquivo-${i + 1}${ext}`, ext, type, category, dir, path: dir + `\\arquivo-${i + 1}${ext}`, protected: "", size: Math.round((48 * GB) / (i + 1.5)), modTime: now - i * 3.7 * DAY };
  });
}
export async function RevealInExplorer(_p: string) {}
export async function OpenFolder(_p: string) {}
export async function OpenRecycleBin() {}
export async function CopyText(_t: string) {}
export async function OpenAppsSettings() {}

const APPS: T.InstalledApp[] = [
  ["Google Chrome", "Google LLC", "131.0.6778.86", "win32", 400, 2, 612],
  ["Visual Studio Code", "Microsoft Corporation", "1.96.2", "win32", 700, 6, 410],
  ["Docker Desktop", "Docker Inc.", "4.37.1", "win32", 210, 12, 2300],
  ["7-Zip 24.09 (x64)", "Igor Pavlov", "24.09", "win32", 900, 0, 6],
  ["Steam", "Valve Corporation", "2.10.91.91", "win32", 1200, 40, 0],
  ["Spotify", "Spotify AB", "1.2.52.442", "store", 15, 0, 380],
  ["WhatsApp", "WhatsApp Inc.", "2.2450.6.0", "store", 9, 0, 290],
  ["Node.js", "Node.js Foundation", "24.19.0", "win32", 25, 0, 98],
  ["Go Programming Language amd64", "https://go.dev", "1.27.4", "win32", 60, 0, 280],
  ["Microsoft Teams", "Microsoft Corporation", "24335.208.3315.1951", "store", 120, 3, 1100],
  ["Adobe Acrobat (64-bit)", "Adobe", "24.005.20320", "win32", 500, 20, 0],
  ["T3 Code", "T3 Tools", "0.9.1", "win32", 4, 0, 160],
  ["Citrix Workspace 2409", "Citrix Systems, Inc.", "24.9.0.133", "win32", 300, 90, 520],
  ["Windows Terminal", "Microsoft Corporation", "1.21.3231.0", "store", 70, 0, 54],
].map(([name, publisher, version, kind, inst, upd, mb], i) => ({
  id: "app" + i, name: name as string, publisher: publisher as string, version: version as string, kind: kind as string, system: false,
  scope: i % 3 ? "Todos os usuários" : "Usuário atual", arch: i % 4 ? "64 bits" : "32 bits",
  installed: now - (inst as number) * DAY, installedNote: i === 7 ? "Estimada pela criação da pasta do programa" : "",
  updated: upd ? now - (upd as number) * DAY : 0, updatedNote: "", size: (mb as number) * MB, sizeSource: "Informado pelo instalador",
  location: mb ? "C:\\Program Files\\" + (name as string) : "C:\\Program Files (x86)\\" + (name as string), locationMissing: false, orphan: false,
  canUninstall: true, canModify: i % 3 === 0, uninstallNote: "", helpLink: i % 2 ? "https://example.com/" : "", source: "HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall",
}));
APPS.push({ ...APPS[13], id: "sys1", name: "Microsoft.UI.Xaml.2.8", publisher: "Microsoft Corporation", system: true, size: 12 * MB, canUninstall: false, uninstallNote: "Componente do Windows" });
APPS.push({
  ...APPS[0], id: "orf1", name: "Editor Antigo", publisher: "Antiga Software", version: "3.2.1", size: 0, installed: now - 3 * DAY, installedNote: "Estimada pela gravação no registro", updated: 0,
  location: "C:\\Program Files\\Editor Antigo", locationMissing: true, orphan: true, canUninstall: false,
  uninstallNote: "O desinstalador não existe mais (C:\\Program Files\\Editor Antigo\\Desinstalar.exe). O programa parece ter sido apagado sem passar pelo desinstalador; só sobrou o registro no Windows.",
});
const UNINST: T.UninstallRecord[] = [];
export async function ListInstalledApps(): Promise<T.AppsResult> { await wait(600); return { apps: APPS.map((a) => ({ ...a })), storeError: "", durationMs: 1840 }; }
export async function MeasureAppSizes(ids: string[]): Promise<T.AppSize[]> { await wait(900); return ids.map((id, i) => ({ id, size: (i + 1) * 180 * MB, files: 900 + i * 40, note: "Medido na pasta de instalação" })); }
export async function CancelAppSizes() {}
export async function ModifyApp(_id: string) { await wait(200); }
export async function OpenAppRegistryKey(_id: string) { await wait(200); }
export async function OpenRegistryKey(_path: string) { await wait(200); }
export async function UninstallApp(id: string) {
  const a = APPS.find((x) => x.id === id)!;
  const rid = nid();
  UNINST.unshift({ id: rid, appId: id, name: a.name, publisher: a.publisher, version: a.version, kind: a.kind, location: a.location, uninstDir: a.location, family: "", at: Date.now(), stillInstalled: false });
  // simula o desinstalador terminando e a busca de sobras feita na hora
  if (a.kind !== "store") setTimeout(async () => {
    const i = APPS.findIndex((x) => x.id === id);
    if (i >= 0) APPS.splice(i, 1);
    emit("apps:uninstalled", { id, name: a.name, recordId: rid, view: await ScanLeftovers(rid), error: "" });
  }, 2500);
  return a.kind === "store" ? "settings" : "uninstaller";
}
export async function StoreAppAction(id: string, action: string): Promise<T.StoreActionResult> {
  await wait(900);
  const i = APPS.findIndex((x) => x.id === id);
  if (action === "uninstall" && i >= 0) {
    const a = APPS[i];
    const rid = nid();
    UNINST.unshift({ id: rid, appId: id, name: a.name, publisher: a.publisher, version: a.version, kind: a.kind, location: a.location, uninstDir: "", family: "", at: Date.now(), stillInstalled: false });
    APPS.splice(i, 1);
    setTimeout(async () => emit("apps:uninstalled", { id, name: a.name, recordId: rid, view: await ScanLeftovers(rid), error: "" }), 300);
    return { action, ok: true, message: "App desinstalado pelo Windows.", count: 0 };
  }
  if (action === "reset") return { action, ok: true, message: "App redefinido: os dados e as configurações dele voltaram ao estado de recém-instalado.", count: 0 };
  return { action, ok: true, message: "2 processos do app foram encerrados.", count: 2 };
}
export async function GetRestoreStatus(): Promise<T.RestoreStatus> { return { enabled: true, frequencyMin: 1440 }; }
export async function GetWindowsHealth(): Promise<T.WinHealth> {
  await wait(1200);
  return {
    rebootPending: true, rebootReasons: ["atualizações do Windows instaladas"],
    disks: [{ name: "Samsung SSD 990 PRO 1TB", media: "SSD", health: "Healthy", status: "OK", size: 1024 * GB }],
    diskNote: "", antivirus: [{ name: "Microsoft Defender Antivirus", enabled: true, upToDate: true }], avNote: "",
    lastUpdate: Date.now() - 6 * DAY, updateTitle: "2026-11 Atualização cumulativa para Windows 11 (KB5132061)",
    failedUpdates: [
      { title: "2026-11 Atualização Prévia (KB5132057)", at: Date.now() - 2 * DAY, code: "0x80240034", preview: true },
      { title: "2026-11 Atualização de Segurança (KB5132061)", at: Date.now() - 17 * DAY, code: "0x80240034", preview: false },
    ], updateNote: "", durationMs: 2240,
  };
}
let lastPoint = 0;
export async function CreateRestorePoint(description: string): Promise<T.RestorePointResult> {
  await wait(2500);
  if (lastPoint && Date.now() - lastPoint < DAY) {
    return { status: "recent", message: "O Windows não cria um ponto novo quando já existe um feito nas últimas 24 horas; o mais recente continua disponível para voltar atrás.", when: lastPoint, name: "Raio-X do Disco" };
  }
  lastPoint = Date.now();
  return { status: "created", message: "Ponto de restauração criado: " + description + ".", when: lastPoint, name: description };
}
export async function SaveTextFile(_t: string, filename: string, content: string): Promise<string> {
  // prévia no navegador: baixa o arquivo
  const blob = new Blob([content], { type: filename.endsWith(".html") ? "text/html" : "text/csv" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob); a.download = filename; a.click();
  return "C:\\Users\\voce\\Documents\\" + filename;
}
export async function ListUninstalled() { return UNINST.map((r) => ({ ...r })); }
export async function ForgetUninstall(id: string) { const i = UNINST.findIndex((r) => r.id === id); if (i >= 0) UNINST.splice(i, 1); }
export async function ScanLeftovers(recordID: string): Promise<T.LeftoverView> {
  await wait(700);
  const rec = UNINST.find((r) => r.id === recordID)!;
  const n = rec.name.split(" ")[0];
  return {
    id: nid(), record: rec, stillInstalled: false, keys: [n.toLowerCase()], durationMs: 640,
    items: [
      { id: "l1", kind: "folder", path: "C:\\Users\\voce\\AppData\\Local\\" + n, size: 412 * MB, files: 1840, confidence: "alta", reason: "Pasta com o nome do programa no seu perfil", removable: true, note: "", sent: false },
      { id: "l2", kind: "folder", path: "C:\\Users\\voce\\AppData\\Roaming\\" + n, size: 12 * MB, files: 61, confidence: "media", reason: "Pasta de dados com nome parecido; pode guardar configurações", removable: true, note: "", sent: false },
      { id: "l3", kind: "file", path: "C:\\Users\\voce\\Desktop\\" + rec.name + ".lnk", size: 2048, files: 1, confidence: "alta", reason: "Atalho que aponta para a pasta removida", removable: true, note: "", sent: false },
      { id: "l4", kind: "regkey", path: "HKCU\\Software\\" + n, size: 0, files: 14, confidence: "alta", reason: "Chave do registro com o nome do programa", removable: true, note: "", sent: false },
      { id: "l5", kind: "folder", path: "C:\\Program Files\\" + rec.name, size: 3 * MB, files: 4, confidence: "alta", reason: "Pasta de instalação que ficou para trás", removable: false, note: "Exige administrador: fica só listada.", sent: false },
    ],
  };
}
export async function SearchLeftoversFor(name: string, folder: string): Promise<T.LeftoverView> {
  name = name.trim() || (folder.split(/[\\/]/).filter(Boolean).pop() || "");
  if (name.replace(/[^\p{L}\p{N}]/gu, "").length < 4) throw new Error("“" + name + "” é curto ou comum demais para identificar um programa; use pelo menos 4 letras, de preferência o nome da pasta dele");
  const id = nid();
  UNINST.unshift({ id, appId: "manual|" + id, name, publisher: "", version: "", kind: "manual", location: folder, uninstDir: "", family: "", at: 0, stillInstalled: false });
  return ScanLeftovers(id);
}
export async function RemoveLeftovers(_s: string, ids: string[]): Promise<T.LeftoverResult> {
  await wait(500);
  const v = await ScanLeftovers(UNINST[0]?.id);
  const removed = (v.items || []).filter((i) => ids.includes(i.id)).map((i) => ({ path: i.path, kind: i.kind, size: i.size, reason: "", backup: "" }));
  return { opId: nid(), removed, preserved: [], sentBytes: removed.reduce((s, i) => s + i.size, 0) };
}

const KINDS: T.ArtifactKind[] = [
  ...["node_modules", "dist", "build", "target", ".next", "out", "bin", "obj", "vendor", ".venv", ".gradle", ".dart_tool"].map((name) => ({ name, group: "build", label: "Recriada ao instalar dependências ou compilar", default: !["bin", "vendor", "out"].includes(name) })),
  ...["__pycache__", ".pytest_cache", ".turbo", ".parcel-cache", ".angular"].map((name) => ({ name, group: "cache", label: "Cache de ferramenta", default: true })),
  ...["tmp", "temp", ".tmp"].map((name) => ({ name, group: "temp", label: "Pasta temporária", default: false })),
  ...[".idea", ".vs"].map((name) => ({ name, group: "ide", label: "Configurações do IDE", default: false })),
];
export async function GetArtifactKinds() { return KINDS; }
let projScan: T.ProjectResult | null = null;
function makeArtifacts(root: string): T.Artifact[] {
  const projs = ["loja-online", "api-pagamentos", "site-portfolio", "app-mobile", "dashboard-vendas", "cli-backup", "ml-precos", "blog", "landing-2023", "chat-interno", "jogo-puzzle", "scripts-etl"];
  const out: T.Artifact[] = [];
  projs.forEach((p, i) => {
    const kinds = i % 3 === 0 ? ["node_modules", "dist"] : i % 3 === 1 ? ["target", ".idea"] : [".venv", "__pycache__", "tmp"];
    kinds.forEach((k, j) => {
      const age = [3, 40, 120, 400, 95, 210][(i + j) % 6];
      const eligible = !(k === "tmp" && i % 2) && !(i === 4 && j === 1);
      out.push({
        id: nid(), project: p, projectPath: root + "\\" + p, path: root + "\\" + p + "\\" + k, rel: k, kind: k, group: KINDS.find((x) => x.name === k)?.group || "build",
        label: KINDS.find((x) => x.name === k)?.label || "", size: Math.round(((i + 2) * (j + 1) * 140 * MB) / (j + 1.2)), files: 1200 * (i + 1), lastMod: now - age * DAY, ageDays: age,
        ageKnown: (i + j) % 7 !== 5, ageNote: "Sem arquivos com data confiável", recent: age < 14, eligible,
        reason: eligible ? "package.json/Cargo.toml ao lado; nada versionado no Git dentro da pasta" : "Contém arquivos versionados no Git", sized: true, sent: false,
      });
    });
  });
  return out;
}
function summarize(root: string, arts: T.Artifact[], scanRoot: string, workOk: boolean, reason: string): T.ProjectResult {
  const by = new Map<string, T.ProjectTotal>();
  arts.forEach((a) => {
    const t = by.get(a.projectPath) || { name: a.project, path: a.projectPath, recoverable: 0, diagnostic: 0, count: 0 };
    if (a.eligible) t.recoverable += a.size; else t.diagnostic += a.size;
    t.count++; by.set(a.projectPath, t);
  });
  return {
    scanId: "p1", root, artifacts: arts, recoverable: arts.filter((a) => a.eligible).reduce((s, a) => s + a.size, 0), diagnostic: arts.filter((a) => !a.eligible).reduce((s, a) => s + a.size, 0),
    top: [...by.values()].sort((a, b) => b.recoverable + b.diagnostic - (a.recoverable + a.diagnostic)).slice(0, 10), denied: ["D:\\Projetos\\privado"], partial: false,
    workOk, workReason: reason, durationMs: 1500, scanRoot, narrowed: root !== scanRoot,
    suggestions: workOk ? [] : [{ path: scanRoot + "\\voce\\Projetos", recoverable: 9 * GB, diagnostic: GB, count: 30, eligible: 24 }, { path: scanRoot + "\\voce\\Downloads", recoverable: 0, diagnostic: 200 * MB, count: 2, eligible: 0 }],
  };
}
export async function StartProjectScan(path: string, _names: string[]) {
  const blocked = /^c:\\users\\?$/i.test(path);
  (async () => {
    for (let i = 1; i <= 4; i++) { await wait(350); emit("proj:progress", { scanId: "p1", phase: i < 3 ? "Procurando pastas" : "Medindo tamanhos", current: path + "\\projeto" + i, dirs: i * 900, found: i * 8, sized: i * 6, bytes: i * 2 * GB, running: true, cancelled: false }); }
    projScan = summarize(path, makeArtifacts(blocked ? path + "\\voce\\Projetos" : path), path, !blocked,
      blocked ? "C:\\Users contém a sua pasta de perfil inteira (C:\\Users\\voce), por isso não pode ser usada como pasta de trabalho. Escolha uma subpasta do perfil, como Downloads ou Documentos\\Projetos." : "");
    emit("proj:done", projScan);
  })();
  return "p1";
}
export async function CancelProjectScan() {}
export async function RestrictProjects(_id: string, path: string) {
  if (!projScan) throw new Error("Análise não encontrada");
  if (!path) return summarize(projScan.scanRoot, projScan.artifacts || [], projScan.scanRoot, false, projScan.workReason || "Pasta bloqueada.");
  return summarize(path, (projScan.artifacts || []).filter((a) => a.path.toLowerCase().startsWith(path.toLowerCase())), projScan.scanRoot, true, "");
}
export async function CleanArtifacts(_id: string, ids: string[]): Promise<T.CleanResult> {
  await wait(600);
  const arts = (projScan?.artifacts || []).filter((a) => ids.includes(a.id));
  const sent = arts.slice(0, Math.max(1, arts.length - 1)).map((a) => ({ path: a.path, size: a.size, reason: "" }));
  const preserved = arts.length > 1 ? [{ path: arts[arts.length - 1].path, size: 0, reason: "A pasta mudou desde a análise (arquivo novo encontrado)." }] : [];
  return { opId: nid(), sent, preserved, sentBytes: sent.reduce((s, a) => s + a.size, 0) };
}

// ---------- Sobras de repositório ----------
let repoScan: T.RepoAuditResult | null = null;
let repoBin: T.RecycleBinInfo = { volume: "C:", available: true, used: 31 * GB, items: 412, max: 47.6 * GB, note: "" };
function makeRepoItems(root: string): T.RepoItem[] {
  const W = "Worktree do Git";
  const rows: [string, T.RepoSection, string, number, number, T.RepoRec, string, string[], string?][] = [
    [".claude\\worktrees\\deps-update", "worktree", W, 6.5 * GB, 2, "keep", "Tem 13 arquivo(s) alterado(s) ou novo(s) sem commit.", [], "deps-update"],
    [".claude\\worktrees\\design-etapa-1", "worktree", W, 1.8 * GB, 0.2, "keep", "Tem 66 commit(s) que não estão em origin/main / main nem em nenhuma branch remota.", ["alterado nas últimas 24 h"], "design-etapa-1"],
    ["outputs\\cinco-frentes\\worktree", "worktree", W, 2.6 * GB, 30, "delete", "Sem alterações pendentes e com o commit atual já em origin/main / main ou numa branch remota. A branch continua no repositório.", [], "cinco-frentes"],
    [".claude\\worktrees\\seg-002", "worktree", W, 1.1 * GB, 12, "delete", "Sem alterações pendentes e com o commit atual já em origin/main / main ou numa branch remota. A branch continua no repositório.", [], "seg-002"],
    ["C:\\Users\\voce\\.codex\\worktrees\\estabilizacao\\app", "external", W, 4.8 * GB, 20, "decide", "Sem alterações pendentes e com o commit atual já em origin/main / main ou numa branch remota. A branch continua no repositório. Fica fora da pasta do projeto e pode pertencer a outra ferramenta; confira antes de enviar.", ["contém links"], "estabilizacao"],
    [".tmp\\clone-revisao", "ignored", "Clone temporário", 3.2 * GB, 25, "delete", "Clone do próprio repositório sem alterações e sem conteúdo exclusivo: todos os arquivos já existem no repositório principal.", []],
    [".tmp\\clone-experimento", "ignored", "Clone temporário", 640 * MB, 25, "keep", "Tem 3 arquivo(s) com conteúdo que não existe no repositório principal.", []],
    [".tmp\\pa-hist-incompleto", "ignored", "Clone incompleto", 1.4 * GB, 40, "delete", "Pasta .git sem HEAD: clone interrompido, não dá para usar.", []],
    ["build\\bin", "ignored", "Saída de build", 2.1 * GB, 3, "rebuild", "Ignorado pelo Git; é gerado de novo ao compilar ou empacotar.", []],
    ["build\\.rollback", "ignored", "Cópias para voltar versão", 3.9 * GB, 9, "rebuild", "Cópias de versões anteriores guardadas para voltar versão localmente.", []],
    ["frontend\\node_modules", "ignored", "Dependências do Node.js", 272 * MB, 6, "rebuild", "Ignorado pelo Git e recriado ao instalar dependências, compilar ou usar a ferramenta.", []],
    ["visual-tests\\results-old", "ignored", "Resultados de testes", 820 * MB, 45, "rebuild", "Resultados de testes ignorados pelo Git; são gerados de novo ao rodar os testes.", []],
    ["outputs\\installer-i18n", "ignored", "Ignorado pelo Git", 1.5 * GB, 35, "decide", "Documentos versionados citam esta pasta (provável evidência de teste ou homologação). Apagar não afeta o projeto, só a trilha de evidências.", ["citado nos docs"]],
    ["outputs\\pgdata-teste", "ignored", "Banco de dados local", 2.3 * GB, 3, "keep", "Há um banco PostgreSQL em execução nesta pasta (postmaster.pid).", []],
    [".env.local", "ignored", "Configuração ou chave local", 2048, 50, "keep", "Pode conter senhas, chaves ou configurações locais. O Raio-X não recomenda apagar.", []],
    ["docs\\rascunho-plano.md", "local", "Não versionado", 18 * 1024, 0.1, "keep", "Não está no Git nem é ignorado: pode ser trabalho em andamento que ainda não foi adicionado ao repositório.", ["alterado nas últimas 24 h"]],
    ["meu-app-check-8812", "temp", "Temporário do projeto", 950 * MB, 12, "delete", "Pasta da Temp com o nome do projeto, sem uso há mais de 24 horas.", []],
    ["meu-app-gomodcache", "temp", "Cache de módulos Go", 1.2 * GB, 8, "delete", "Cache de módulos Go copiado para a Temp; é baixado de novo quando necessário.", ["somente leitura"]],
  ];
  return rows.map(([rel, section, kindLabel, size, days, rec, reason, badges, branch]) => {
    const abs = /^[A-Z]:/.test(rel) ? rel : section === "temp" ? "C:\\Users\\voce\\AppData\\Local\\Temp\\" + rel : root + "\\" + rel;
    const isDir = !/\.(md|local)$/.test(rel);
    return {
      id: nid(), path: abs, rel, section, kind: section === "worktree" || section === "external" ? "worktree" : "dir", kindLabel, isDir,
      size, files: isDir ? Math.round(size / (180 * 1024)) : 1, readOnly: badges.includes("somente leitura") ? 300 : 0, cloudOnly: 0, lastMod: now - days * DAY,
      rec, reason, badges, links: badges.includes("contém links") ? [abs + "\\node_modules"] : [], branch: branch || "",
      selectable: rec !== "keep", sent: false, partial: false,
    };
  });
}
function repoTotals(items: T.RepoItem[]): T.RepoTotals {
  const t = { delete: 0, rebuild: 0, decide: 0, keep: 0 };
  items.forEach((i) => { t[i.rec] += i.size; });
  return t;
}
export async function StartRepoAudit(path: string) {
  const id = nid();
  (async () => {
    const phases = ["Lendo o Git", "Listando worktrees e pastas ignoradas", "Medindo tamanhos", "Conferindo integração dos commits"];
    for (let i = 0; i < phases.length; i++) { await wait(400); emit("repo:progress", { scanId: id, phase: phases[i], current: path + "\\outputs", items: 18, measured: Math.min(18, i * 6), bytes: i * 9 * GB, running: true, cancelled: false }); }
    const items = makeRepoItems(path);
    repoScan = {
      scanId: id, root: path, branch: "main", gitFound: true, gitNote: "", refs: ["origin/main", "main"], items, totals: repoTotals(items), prunable: 2,
      bin: { ...repoBin }, warnings: ["2 worktree(s) registrado(s) não existem mais no disco. O registro é limpo (git worktree prune) depois de uma limpeza."],
      partial: false, workOk: true, workReason: "", durationMs: 38200,
    };
    emit("repo:done", repoScan);
  })();
  return id;
}
export async function CancelRepoAudit() {}
export async function GetRecycleBinStatus(_p: string): Promise<T.RecycleBinInfo> { return { ...repoBin }; }
export async function CleanRepoItems(_id: string, ids: string[]): Promise<T.RepoCleanResult> {
  await wait(700);
  const list = (repoScan?.items || []).filter((i) => ids.includes(i.id)).sort((a, b) => a.size - b.size);
  const sent: T.TrashOutcome[] = [], preserved: T.TrashOutcome[] = [], pending: T.TrashOutcome[] = [];
  list.forEach((i, n) => {
    if (n === 0 && list.length > 2) { preserved.push({ path: i.path, size: 0, reason: "O conteúdo mudou após a análise. Refaça a análise para conferir." }); return; }
    if (repoBin.used + i.size > repoBin.max * 0.97) { pending.push({ path: i.path, size: i.size, reason: "A Lixeira chegaria ao limite; esvazie a Lixeira e envie de novo." }); return; }
    repoBin = { ...repoBin, used: repoBin.used + i.size, items: repoBin.items + 1 };
    sent.push({ path: i.path, size: i.size, reason: "" });
  });
  const wt = sent.some((s) => list.find((i) => i.path === s.path)?.kind === "worktree");
  return {
    opId: nid(), sent, preserved, pending, sentBytes: sent.reduce((s, x) => s + x.size, 0),
    pruned: wt, pruneNote: wt ? "Registros de worktree limpos com git worktree prune. As branches continuam no repositório." : "", bin: { ...repoBin },
  };
}

let plan: T.PlanView | null = null;
const ORG_FILES: [string, string, string][] = [
  ["boleto-energia-nov.pdf", "Documento PDF", "Boletos"], ["NF-e 3512.xml", "Documento XML", "Notas fiscais"], ["Captura de tela 2026-11-02.png", "Imagem PNG", "Prints"],
  ["orçamento 2027.xlsx", "Planilha do Excel", "Planilhas"], ["Setup-Programa-x64.exe", "Aplicativo", "Instaladores"], ["IMG_2031.jpg", "Imagem JPEG", "Fotos"], ["IMG_2031 (1).jpg", "Imagem JPEG", "Fotos"],
  ["contrato-aluguel.docx", "Documento do Word", "Documentos"], ["relatorio.pdf", "Documento PDF", "Documentos"], ["anotacoes.txt", "Documento de texto", ""], ["video-aniversario.mp4", "Vídeo MP4", "Vídeos"],
];
function planCounts(items: T.PlanItem[]): T.PlanCounts {
  const sel = items.filter((i) => i.selected);
  return {
    moves: sel.filter((i) => i.action === "move").length, trash: sel.filter((i) => i.action === "trash").length,
    unresolved: sel.filter((i) => i.action === "move" && i.conflict && !i.resolution).length,
    moveBytes: sel.filter((i) => i.action === "move").reduce((s, i) => s + i.size, 0), trashBytes: sel.filter((i) => i.action === "trash").reduce((s, i) => s + i.size, 0),
  };
}
function refresh(p: T.PlanView): T.PlanView {
  (p.items || []).forEach((i) => {
    if (i.action !== "move") return;
    const target = (i.destRel ? i.destRel + "\\" : "") + i.name;
    i.finalRel = i.resolution === "rename" ? target.replace(/(\.[^.]+)?$/, " (2)$1") : target;
    i.destPath = p.folder + "\\" + i.finalRel;
    i.conflict = i.name === "relatorio.pdf" && i.destRel === "Documentos" ? "Já existe um arquivo com este nome no destino." : "";
    i.conflictKind = i.conflict ? "exists" : "";
  });
  p.counts = planCounts(p.items || []);
  return p;
}
export async function BuildPlan(path: string): Promise<T.PlanView> {
  await wait(400);
  if (/^[a-z]:\\?$/i.test(path)) throw new Error(path + " é a raiz do disco. Escolha uma pasta de trabalho específica.");
  const files: T.OrgFile[] = ORG_FILES.map(([name, type], i) => ({ name, ext: name.slice(name.lastIndexOf(".")), type, path: path + "\\" + name, size: (i + 1) * 730 * 1024, modTime: now - i * 2 * DAY }));
  plan = refresh({
    id: nid(), folder: path, files, created: now, workOk: true, workReason: "", dupCandidates: 2, dupChecked: false, dupGroups: 0, claudeApplied: 0, counts: { moves: 0, trash: 0, unresolved: 0, moveBytes: 0, trashBytes: 0 },
    items: ORG_FILES.map(([name, type, dest], i) => ({
      id: "o" + i, action: "move", source: path + "\\" + name, name, type, size: files[i].size, modTime: files[i].modTime, destRel: dest, finalRel: "", destPath: "", category: dest ? dest.toLowerCase() : "",
      origin: dest ? "local" : "", selected: !!dest, conflict: "", conflictKind: "", resolution: "", dupGroup: "", keepPath: "", hash: "",
    })),
  });
  return structuredClone(plan);
}
export async function UpdatePlan(_id: string, edits: T.PlanEdit[]): Promise<T.PlanView> {
  if (!plan) throw new Error("Proposta não encontrada");
  edits.forEach((e) => { const it = plan!.items!.find((i) => i.id === e.id); if (it) { if (it.action === "move" && it.destRel !== e.destRel) it.origin = "usuário"; it.selected = e.selected; it.destRel = e.destRel; it.resolution = e.resolution; } });
  return structuredClone(refresh(plan));
}
export async function VerifyDuplicates(id: string, edits: T.PlanEdit[]): Promise<T.PlanView> {
  for (let i = 1; i <= 2; i++) { await wait(400); emit("dup:progress", { planId: id, file: plan!.folder + "\\IMG_2031" + (i === 2 ? " (1)" : "") + ".jpg", done: i, total: 2, bytes: i * 50, bytesAll: 100, finished: i === 2, cancelled: false }); }
  await UpdatePlan(id, edits);
  const dup = plan!.items!.find((i) => i.name === "IMG_2031 (1).jpg")!;
  plan!.items!.push({ ...dup, id: "t1", action: "trash", selected: false, keepPath: plan!.folder + "\\IMG_2031.jpg", hash: "9f2c4e1a7b3d5f60a1c2e3f4a5b6c7d8e9f00112233445566778899aabbccdd", destRel: "", origin: "" });
  plan!.dupChecked = true; plan!.dupGroups = 1;
  return structuredClone(refresh(plan!));
}
export async function CancelDuplicates() {}
export async function ExecutePlan(_id: string, edits: T.PlanEdit[]): Promise<T.ExecResult> {
  await wait(600);
  await UpdatePlan(_id, edits);
  const sel = plan!.items!.filter((i) => i.selected);
  const moved = sel.filter((i) => i.action === "move");
  const trashed = sel.filter((i) => i.action === "trash");
  OPS.unshift({
    id: nid(), type: "organize", folder: plan!.folder, created: Date.now(), description: "Organização de " + plan!.folder.split("\\").pop(),
    moves: moved.map((m, k) => ({ seq: k, from: m.source, to: m.destPath, size: m.size, undone: false, note: "" })), trashed: trashed.map((t) => ({ path: t.source, kept: t.keepPath, size: t.size, at: Date.now() })),
    regKeys: [], movesPending: moved.length, movesUndone: 0, regPending: 0, trashedBytes: trashed.reduce((s, t) => s + t.size, 0), tasks: [], taskPending: 0,
  });
  return { opId: OPS[0].id, moved: moved.length, trashed: trashed.length, movedBytes: moved.reduce((s, i) => s + i.size, 0), trashedBytes: trashed.reduce((s, i) => s + i.size, 0), preserved: 0, items: [] };
}

const OPS: T.OpSummary[] = [
  {
    id: "op-left", type: "leftovers", folder: "Sobras de Exemplo App", created: now - 2 * DAY, description: "Sobras removidas de Exemplo App", moves: [],
    trashed: [{ path: "C:\\Users\\voce\\AppData\\Local\\ExemploApp", kept: "", size: 412 * MB, at: now - 2 * DAY }],
    regKeys: [{ seq: 1, key: "HKCU\\Software\\ExemploApp", backup: "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\registro\\ExemploApp.reg", undone: false, note: "" }],
    movesPending: 0, movesUndone: 0, regPending: 1, trashedBytes: 412 * MB, tasks: [], taskPending: 0,
  },
  {
    id: "op-clean", type: "clean", folder: "D:\\Projetos", created: now - 9 * DAY, description: "Limpeza de pastas de projetos", moves: [],
    trashed: [{ path: "D:\\Projetos\\loja-online\\node_modules", kept: "", size: 1.2 * GB, at: now - 9 * DAY }], regKeys: [], movesPending: 0, movesUndone: 0, regPending: 0, trashedBytes: 1.2 * GB, tasks: [], taskPending: 0,
  },
];
export async function ListOperations() { return structuredClone(OPS); }
// Tira um registro do histórico, um de cada vez (na prévia, só some da lista).
export async function RemoveOperation(id: string): Promise<void> {
  await wait(300);
  const i = OPS.findIndex((o) => o.id === id);
  if (i < 0) throw new Error("este registro não está mais no Histórico");
  OPS.splice(i, 1);
}

function orphanPlan(id: string): T.OrphanPlan & { items: T.OrphanItem[]; dirs: string[] } {
  const a = APPS.find((x) => x.id === id && x.orphan);
  if (!a) throw new Error("a pasta ou o desinstalador deste programa ainda existem; use o desinstalador dele");
  const it = (kind: string, path: string, detail: string, admin = true) => ({ id: kind + path.length, kind, path, detail, admin });
  return {
    appId: a.id, name: a.name, dirs: [a.location], needsAdmin: true, kept: ["C:\\ProgramData\\" + a.name],
    items: [
      it("service", "EditorAntigoSync", "Serviço “Editor Antigo Sync”, cujo executável não existe mais (início automático): " + a.location + "\\sync.exe"),
      it("regkey", "HKLM\\SOFTWARE\\Editor Antigo", "Chave do instalador com caminhos para a pasta que não existe mais"),
      it("shortcut", "C:\\ProgramData\\Microsoft\\Windows\\Start Menu\\Programs\\Editor Antigo\\Editor Antigo.lnk", "Atalho para o programa que não existe mais (vai para a Lixeira)"),
      it("folder", "C:\\ProgramData\\Microsoft\\Windows\\Start Menu\\Programs\\Editor Antigo", "Pasta de atalhos; é removida só se ficar vazia"),
      it("uninstall", "HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Editor Antigo", "Entrada do programa em Configurações › Aplicativos"),
    ],
  };
}
// Prévia: um quadrado colorido com a inicial (o app real extrai o ícone do executável/da Store).
export async function GetAppIcons(ids: string[] | null): Promise<Record<string, string>> {
  await wait(250);
  const out: Record<string, string> = {};
  (ids || []).forEach((id, i) => {
    if (i % 7 === 6) return; // alguns sem ícone, como na vida real
    const name = id.split("|").pop() || "?";
    const hue = [...name].reduce((h, c) => (h * 31 + c.charCodeAt(0)) % 360, 7);
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect x="2" y="2" width="28" height="28" rx="7" fill="hsl(${hue} 60% 48%)"/><text x="16" y="21.5" font-family="Segoe UI,sans-serif" font-size="15" font-weight="700" fill="#fff" text-anchor="middle">${name.replace(/[^A-Za-z0-9]/g, "").charAt(0).toUpperCase() || "?"}</text></svg>`;
    out[id] = "data:image/svg+xml;utf8," + encodeURIComponent(svg);
  });
  return out;
}
export async function PlanOrphanCleanup(id: string): Promise<T.OrphanPlan | null> { await wait(400); return orphanPlan(id); }
export async function CleanOrphan(id: string, _ids: string[] | null): Promise<T.OrphanResult> {
  const p = orphanPlan(id);
  await wait(1200);
  APPS.splice(APPS.findIndex((x) => x.id === id), 1);
  const backupDir = "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\registro\\20261126-210000-" + p.name;
  const keys = p.items.filter((i) => i.kind !== "shortcut" && i.kind !== "folder");
  OPS.unshift({
    id: nid(), type: "orphan", folder: p.dirs[0], created: Date.now(), description: "Limpeza do registro de " + p.name, moves: [],
    trashed: [{ path: p.items[2].path, kept: "", size: 0, at: Date.now() }],
    regKeys: keys.map((k, i) => ({ seq: i + 1, key: k.path, backup: backupDir + "\\0" + (i + 1) + ".reg", undone: false, note: "" })),
    movesPending: 0, movesUndone: 0, regPending: keys.length, trashedBytes: 0, tasks: [], taskPending: 0,
  });
  return {
    removed: 4, failed: 0, backupDir, opId: OPS[0].id,
    items: p.items.map((i) => ({ id: i.id, kind: i.kind, path: i.path, status: i.kind === "folder" ? "kept" : "removed", note: i.kind === "folder" ? "Mantida: ainda tem outros itens." : "", backup: "" })),
  };
}
export async function UndoOperation(id: string): Promise<T.UndoResult> {
  const op = OPS.find((o) => o.id === id)!;
  op.moves?.forEach((m) => { m.undone = true; });
  op.regKeys?.forEach((k) => { k.undone = true; });
  op.tasks?.forEach((k) => { k.undone = true; });
  const restored = (op.moves || []).length + (op.regKeys || []).length + (op.tasks || []).length;
  op.movesUndone = (op.moves || []).length; op.movesPending = 0; op.regPending = 0; op.taskPending = 0;
  return { restored, conflicts: 0, skipped: 0, items: [], trashed: op.type === "organize" ? op.trashed : [] };
}

let claude: T.ClaudeStatus = { configured: false, model: "claude-haiku-5-5", keyHint: "" };
export async function GetClaudeStatus() { return { ...claude }; }
export async function SaveClaudeSettings(key: string, model: string) { claude = { configured: true, model, keyHint: key ? "sk-ant-…" + key.slice(-4) : claude.keyHint }; return { ...claude }; }
export async function RemoveClaudeKey() { claude = { configured: false, model: claude.model, keyHint: "" }; return { ...claude }; }
export async function SuggestWithClaude(id: string, edits: T.PlanEdit[], _a: boolean): Promise<T.PlanView> {
  emit("claude:progress", { planId: id, batch: 1, batches: 1, files: 11, message: "Enviando nomes e tipos de 11 arquivos (lote 1 de 1)…", done: false });
  await wait(900);
  await UpdatePlan(id, edits);
  const it = plan!.items!.find((i) => i.name === "anotacoes.txt")!;
  it.destRel = "Documentos\\Anotações"; it.selected = true; it.origin = "claude";
  plan!.claudeApplied = 1;
  return structuredClone(refresh(plan!));
}
export async function CancelClaude() {}

// ---------- limpeza do sistema (prévia) ----------
export async function ExploreSysCategory(id: string): Promise<T.SysExplore> {
  await wait(900);
  const day = 86400000, now = Date.now();
  const e = (root: string, name: string, isDir: boolean, size: number, old: number, files: number, daysAgo: number, denied = false, kept = 0): T.SysEntry =>
    ({ name, path: root + "\\" + name, root, isDir, size, old, kept, files, lastUse: now - daysAgo * day, denied });
  const userTemp = "C:\\Users\\voce\\AppData\\Local\\Temp", winTemp = "C:\\Windows\\Temp";
  const sets: Record<string, { name: string; olderOnly: boolean; roots: T.SysRoot[]; entries: T.SysEntry[] }> = {
    temp: {
      name: "Arquivos temporários", olderOnly: true,
      roots: [{ path: userTemp, size: 16.9 * GB, files: 27120, missing: false, denied: false }, { path: winTemp, size: 0.3 * GB, files: 190, missing: false, denied: true }],
      entries: [
        e(userTemp, "docker-desktop-build", true, 9.8 * GB, 0, 1840, 0),
        e(userTemp, "go-build3141592", true, 4.1 * GB, 120 * MB, 21500, 1),
        e(userTemp, "ms-playwright", true, 1.6 * GB, 310 * MB, 2210, 3),
        e(winTemp, "MsEdgeCrashpad", true, 0.3 * GB, 96 * MB, 150, 12, true),
        e(userTemp, "npm-cache-tmp", true, 0.9 * GB, 0, 1200, 0),
        e(userTemp, "pdu-modcache", true, 303 * MB, 0, 20029, 16, false, 303 * MB),
        e(userTemp, "projeto-pilot-20260916", true, 161 * MB, 2 * MB, 29, 17, false, 95 * MB),
        e(userTemp, "instalador-antigo.msi", false, 45 * MB, 45 * MB, 1, 40),
        e(userTemp, "log-2026-11-27.txt", false, 2 * MB, 0, 1, 0),
      ],
    },
    shader: { name: "Cache de sombreamento do DirectX", olderOnly: false, roots: [{ path: "C:\\Users\\voce\\AppData\\Local\\D3DSCache", size: 80 * 1024, files: 4, missing: false, denied: false }],
      entries: [e("C:\\Users\\voce\\AppData\\Local\\D3DSCache", "5f1c2a90", true, 80 * 1024, 0, 4, 2)] },
    internet: { name: "Arquivos temporários de Internet", olderOnly: false, roots: [{ path: "C:\\Users\\voce\\AppData\\Local\\Microsoft\\Windows\\INetCache", size: 10.7 * MB, files: 412, missing: false, denied: false }],
      entries: [e("C:\\Users\\voce\\AppData\\Local\\Microsoft\\Windows\\INetCache", "IE", true, 9.9 * MB, 0, 400, 5), e("C:\\Users\\voce\\AppData\\Local\\Microsoft\\Windows\\INetCache", "Low", true, 0.8 * MB, 0, 12, 30)] },
    thumbs: { name: "Miniaturas", olderOnly: false, roots: [{ path: "C:\\Users\\voce\\AppData\\Local\\Microsoft\\Windows\\Explorer", size: 1 * MB, files: 9, missing: false, denied: false }],
      entries: [e("C:\\Users\\voce\\AppData\\Local\\Microsoft\\Windows\\Explorer", "thumbcache_256.db", false, 0.7 * MB, 0, 1, 0), e("C:\\Users\\voce\\AppData\\Local\\Microsoft\\Windows\\Explorer", "thumbcache_96.db", false, 0.3 * MB, 0, 1, 1)] },
  };
  const s = sets[id];
  if (!s) throw new Error("só o Windows consegue ver o que há nesta categoria");
  const sum = (f: (x: T.SysEntry) => number) => s.entries.reduce((a, x) => a + f(x), 0);
  return { id, name: s.name, olderOnly: s.olderOnly, ageDays: 7, size: sum((x) => x.size), old: s.olderOnly ? sum((x) => x.old) : 0, kept: s.olderOnly ? sum((x) => x.kept) : 0,
    keptWhy: "somente leitura, ocultos ou do sistema", files: sum((x) => x.files),
    roots: s.roots, entries: [...s.entries].sort((a, b) => b.size - a.size), hidden: 0, hiddenSize: 0, durationMs: 1430 };
}

let hiber: "full" | "reduced" | "off" = "full";
let sysFree = 49.6 * GB;
export async function ScanSystemCleanup(): Promise<T.SysScan> {
  await wait(700);
  const cat = (id: string, name: string, description: string, size: number, total: number, files: number, known: boolean, recommended: boolean, note = "", warning = "", slow = false, folder = "", kept = 0): T.SysCategory =>
    ({ id, name, description, size, total, kept, files, sizeKnown: known, recommended, note, warning, slow, folder });
  const hiberSize = hiber === "full" ? 25.5 * GB : hiber === "reduced" ? 12.7 * GB : 0;
  return {
    drive: "C:", free: sysFree, capacity: 951 * GB, durationMs: 2075,
    excluded: [
      "Lixeira — o Raio-X usa a Lixeira para você poder desfazer; esvazie você mesmo quando tiver certeza.",
      "Downloads — são arquivos pessoais; use Organizar pasta para revisar.",
      "Versões de arquivos do Histórico de Arquivos — são os seus backups.",
    ],
    categories: [
      cat("temp", "Arquivos temporários", "Arquivos que os programas criam para uso passageiro e esquecem de apagar.", 571 * MB, 17.2 * GB, 27310, true, true, "A Limpeza de Disco só apaga o que não é usado há mais de 7 dias (571 MB de 17,2 GB). Outros 398 MB também estão sem uso, mas ficam: são arquivos somente leitura, ocultos ou do sistema, que ela não apaga (costumam ser caches de ferramentas como Go e git). O resto foi usado há pouco e pode estar em uso agora.", "", false, "C:\\Users\\voce\\AppData\\Local\\Temp", 398 * MB),
      cat("update", "Limpeza do Windows Update", "Versões antigas de atualizações já substituídas por outras mais novas.", 0, 0, 0, false, true, "O Windows calcula o tamanho na hora. Para referência: a pasta de downloads do Windows Update tem 2,4 GB."),
      cat("delivery", "Otimização de Entrega", "Cópias de atualizações guardadas para compartilhar com outros PCs da rede.", 0, 0, 0, false, true, "A pasta é do sistema e não pode ser lida sem administrador; o Windows calcula na hora."),
      cat("shader", "Cache de sombreamento do DirectX", "Gerado pelos jogos e programas gráficos; é recriado quando necessário.", 80 * 1024, 80 * 1024, 4, true, true),
      cat("wer", "Relatórios de erros do Windows", "Relatórios de programas que travaram.", 0, 0, 0, true, true),
      cat("internet", "Arquivos temporários de Internet", "Cache de páginas de programas que usam o mecanismo antigo.", 10.7 * MB, 10.7 * MB, 412, true, true),
      cat("thumbs", "Miniaturas", "Prévias de fotos e vídeos do Explorador de Arquivos.", 1 * MB, 1 * MB, 9, true, false),
      cat("drivers", "Pacotes de drivers antigos", "Versões anteriores de drivers que já foram atualizados.", 0, 0, 0, false, false, "O Windows calcula na hora.", "Depois de apagar, não dá para voltar um driver para a versão anterior."),
      cat("dism", "Componentes antigos do Windows (DISM)", "Remove versões antigas de componentes da pasta WinSxS.", 0, 0, 0, false, false, "Só dá para medir com administrador.", "Demora (de 5 a 30 minutos).", true),
    ],
    consumers: [
      { id: "vhd1", kind: "wsl", name: "Linux (WSL) — Ubuntu", path: "C:\\Users\\voce\\AppData\\Local\\Packages\\CanonicalGroupLimited.Ubuntu\\LocalState\\ext4.vhdx", size: 96.9 * GB, detail: "Disco virtual da distribuição Ubuntu. Ele cresce quando você grava arquivos no Linux, mas não encolhe sozinho.", state: "", note: "", actions: ["compact"], docker: null },
      { id: "vhd2", kind: "docker", name: "Docker Desktop — imagens, contêineres e volumes", path: "C:\\Users\\voce\\AppData\\Local\\Docker\\wsl\\disk\\docker_data.vhdx", size: 63.4 * GB, detail: "Disco virtual onde o Docker guarda tudo.", state: "", note: "", actions: ["compact", "prune"],
        docker: { running: true, reclaimable: 21.3 * GB, note: "", rows: [{ type: "Imagens", total: "42", active: "6", size: 38.2 * GB, reclaimable: 17.9 * GB }, { type: "Contêineres", total: "9", active: "3", size: 1.1 * GB, reclaimable: 0.4 * GB }, { type: "Volumes", total: "7", active: "4", size: 6.3 * GB, reclaimable: 0 }, { type: "Cache de build", total: "120", active: "0", size: 3 * GB, reclaimable: 3 * GB }] } },
      { id: "hiber", kind: "hiber", name: "Arquivo de hibernação", path: "C:\\hiberfil.sys", size: hiberSize, state: hiber,
        detail: hiber === "full" ? "Hibernação completa ligada." : hiber === "reduced" ? "Modo reduzido: só a Inicialização Rápida usa o arquivo." : "Hibernação desligada: nenhum espaço reservado.",
        note: "Reduzir mantém a Inicialização Rápida. Desligar libera tudo, mas também desliga a Inicialização Rápida.", actions: hiber === "full" ? ["hiber-reduced", "hiber-off"] : hiber === "reduced" ? ["hiber-full", "hiber-off"] : ["hiber-full"], docker: null },
      { id: "pagefile.sys", kind: "pagefile", name: "Arquivo de paginação", path: "C:\\pagefile.sys", size: 4 * GB, detail: "Memória virtual gerenciada pelo Windows.", state: "", note: "Apenas informativo.", actions: [], docker: null },
    ],
  };
}
const sysRes = (steps: T.SysStep[], freed: number): T.SysResult => {
  const before = sysFree; sysFree += freed;
  return { freeBefore: before, freeAfter: sysFree, freed, steps, logDir: "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\sistema\\exemplo", durationMs: 48000 };
};
export async function RunSystemCleanup(ids: string[] | null): Promise<T.SysResult> {
  await wait(1500);
  const steps: T.SysStep[] = [{ id: "cleanmgr", name: "Limpeza de Disco do Windows", ok: true, note: "", before: 0, after: 0 }];
  if ((ids || []).includes("dism")) steps.push({ id: "dism", name: "Componentes antigos do Windows (DISM)", ok: true, note: "", before: 0, after: 0 });
  return sysRes(steps, 1.3 * GB);
}
export async function CompactDisks(ids: string[] | null): Promise<T.SysResult> {
  await wait(1500);
  return sysRes((ids || []).map((id) => ({ id, name: id === "vhd1" ? "Linux (WSL) — Ubuntu" : "Docker Desktop", ok: true, note: "", before: 96.9 * GB, after: 71.2 * GB })), 25.7 * GB);
}
export async function DockerPrune(all: boolean): Promise<string> { await wait(1000); return all ? "21.3GB" : "3.4GB"; }
export async function SetHibernation(mode: string): Promise<void> {
  await wait(600);
  const size = (m: string) => (m === "full" ? 25.5 : m === "reduced" ? 12.7 : 0) * GB;
  sysFree += size(hiber) - size(mode);
  hiber = mode as typeof hiber;
}

// ---------- Sobre (prévia) ----------
export async function GetAboutInfo(): Promise<T.AboutInfo> {
  await wait(200);
  const base = "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco";
  const text = "Raio-X do Disco 2.4.0 (prévia)\nWindows 11 Pro 26H2 (build 26300.9818)\n";
  return {
    version: "2.4.0 (prévia)", text, operations: OPS.length,
    build: { goVersion: "1.27.4", wailsVersion: "3.1.0", commit: "c7bccae", commitTime: now - 2 * 3600e3, modified: false, arch: "amd64" },
    system: { windows: "Windows 11 Pro", displayVer: "26H2", build: "26300.9818", cpu: "13th Gen Intel(R) Core(TM) i9-13900H", cores: 20, ram: 64 * GB, webView2: "158.0.4370.45", elevated: false, bootTime: now - 5 * 3600e3, installDate: now - 400 * DAY },
    dataDir: base, journalDir: base + "\\operacoes", backupDir: base + "\\registro", systemDir: base + "\\sistema",
  };
}
export async function OpenURL(_u: string) {}

// ---------- Inicialização e Ferramentas (prévia) ----------
const st = (p: Partial<T.StartupItem> & { id: string; name: string }): T.StartupItem => ({
  command: p.path || "", path: "", source: "run", location: "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run", scope: "user",
  enabled: true, disabledAt: 0, canToggle: true, needsAdmin: false, publisher: "", description: "", fileState: "ok", running: false,
  canRemove: false, trigger: "", note: "", microsoft: false, ...p,
});
const STARTUP: T.StartupItem[] = [
  st({ id: "s1", name: "OneDrive", path: "C:\\Users\\voce\\AppData\\Local\\Microsoft\\OneDrive\\OneDrive.exe", publisher: "Microsoft Corporation", description: "Microsoft OneDrive", running: true, microsoft: true }),
  st({ id: "s2", name: "Docker Desktop", path: "C:\\Program Files\\Docker\\Docker\\Docker Desktop.exe", publisher: "Docker Inc.", enabled: false, disabledAt: 0 }),
  st({ id: "s3", name: "Spotify", path: "C:\\Users\\voce\\AppData\\Roaming\\Spotify\\Spotify.exe", publisher: "Spotify AB", description: "Spotify", running: true }),
  st({ id: "s4", name: "Atualizador Antigo", path: "C:\\Program Files (x86)\\Antiga\\updater.exe", fileState: "missing", canRemove: true, location: "HKLM\\SOFTWARE\\WOW6432Node\\Microsoft\\Windows\\CurrentVersion\\Run", scope: "machine", needsAdmin: true }),
  st({ id: "s5", name: "Ollama", source: "folder", location: "Pasta Inicializar (sua conta)", path: "C:\\Users\\voce\\AppData\\Local\\Programs\\Ollama\\ollama app.exe", running: true }),
  st({ id: "s6", name: "Ferramenta Removida", source: "folder", location: "Pasta Inicializar (sua conta)", path: "D:\\Apps\\Ferramenta\\tool.exe", fileState: "missing", canRemove: true }),
  st({ id: "s7", name: "SecurityHealth", path: "C:\\WINDOWS\\system32\\SecurityHealthSystray.exe", publisher: "Microsoft Corporation", description: "Windows Security notification icon", location: "HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Run", scope: "machine", needsAdmin: true, running: true, microsoft: true }),
  st({ id: "t1", name: "GoogleUpdaterTaskUser", source: "task", location: "Agendador de Tarefas · \\GoogleSystem\\GoogleUpdater\\", path: "C:\\Users\\voce\\AppData\\Local\\Google\\GoogleUpdater\\updater.exe", publisher: "Google LLC", trigger: "ao entrar na conta" }),
  st({ id: "t2", name: "McUpdaterModuleTask", source: "task", location: "Agendador de Tarefas · \\", path: "C:\\Program Files (x86)\\McAfee Security Scan\\McUpdaterModule.exe", fileState: "missing", canRemove: true, scope: "machine", needsAdmin: true, trigger: "ao ligar o computador" }),
  st({ id: "t3", name: "SecurityScannerScheduler", source: "task", location: "Agendador de Tarefas · \\", path: "C:\\Program Files (x86)\\McAfee Security Scan\\SSScheduler.exe", fileState: "missing", canRemove: true, scope: "machine", needsAdmin: true, trigger: "ao entrar na conta" }),
  st({ id: "v1", name: "PostgreSQL Server 18", source: "service", location: "Serviço · postgresql-x64-18", path: "C:\\Program Files\\PostgreSQL\\18\\bin\\pg_ctl.exe", publisher: "PostgreSQL Global Development Group", canToggle: false, scope: "machine", running: true, trigger: "ao ligar o computador" }),
  st({ id: "v2", name: "TeamViewer", source: "service", location: "Serviço · TeamViewer", path: "C:\\Program Files\\TeamViewer\\TeamViewer_Service.exe", publisher: "TeamViewer Germany GmbH", canToggle: false, scope: "machine", running: true, trigger: "ao ligar o computador" }),
];
export async function ListStartup(): Promise<T.StartupResult> { await wait(700); return { items: STARTUP.map((x) => ({ ...x })), durationMs: 2140, warning: "" }; }
export async function SetStartupEnabled(id: string, enable: boolean) {
  await wait(400);
  const x = STARTUP.find((s) => s.id === id)!;
  x.enabled = enable; x.disabledAt = enable ? 0 : Date.now();
}
export async function RemoveInvalidStartup(ids: string[]): Promise<T.StartupRemoveResult> {
  await wait(900);
  const dir = "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\registro\\20261126-inicializacao";
  const items = ids.map((id, i) => { const x = STARTUP.find((s) => s.id === id)!; return { id, name: x.name, ok: true, note: "", backup: x.source === "run" ? dir + "\\0" + (i + 1) + "-x.reg" : x.source === "task" ? dir + "\\0" + (i + 1) + "-" + x.name + ".xml" : "" }; });
  const tasks = items.filter((x) => x.backup.endsWith(".xml"));
  if (tasks.length) OPS.unshift({ id: nid(), type: "startup", folder: "Inicialização do Windows", created: Date.now(), description: "Inicialização: entradas inválidas removidas", moves: [], trashed: [], regKeys: [],
    movesPending: 0, movesUndone: 0, regPending: 0, trashedBytes: 0, tasks: tasks.map((x, i) => ({ seq: i + 1, key: "\\" + x.name, backup: x.backup, undone: false, note: "" })), taskPending: tasks.length });
  for (const id of ids) { const i = STARTUP.findIndex((s) => s.id === id); if (i >= 0) STARTUP.splice(i, 1); }
  return { removed: items.length, failed: 0, items, backupDir: "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\registro\\20261126-inicializacao", opId: nid() };
}
export async function GetStartupIcons(_ids: string[]): Promise<Record<string, string>> { return {}; }
export async function ListWindowsTools(): Promise<T.WindowsTool[]> {
  const t = (id: string, group: string, name: string, description: string, admin = false, command = ""): T.WindowsTool => ({ id, group, name, description, admin, console: !!command, command });
  return [
    t("protection", "system", "Proteção do Sistema", "Ligar ou desligar os pontos de restauração, escolher o espaço reservado e criar um ponto.", true),
    t("restore", "system", "Restauração do Sistema", "Voltar o Windows a um ponto de restauração. Seus documentos não são afetados.", true),
    t("services", "system", "Serviços", "Ver, iniciar, parar e mudar a inicialização dos serviços do Windows e de outros programas."),
    t("tasks", "system", "Agendador de Tarefas", "Tarefas que rodam sozinhas: ao ligar, ao entrar, em horários marcados."),
    t("features", "system", "Recursos do Windows", "Ativar ou desativar recursos opcionais (Hyper-V, WSL, .NET Framework, Sandbox…).", true),
    t("devices", "system", "Gerenciador de Dispositivos", "Hardware instalado, drivers e dispositivos com problema."),
    t("cleanmgr", "disk", "Limpeza de Disco", "A ferramenta clássica do Windows (a tela Limpeza do sistema do Raio-X usa ela por baixo)."),
    t("defrag", "disk", "Otimizar Unidades", "Desfragmentar HDs e enviar o TRIM aos SSDs; mostra quando cada unidade foi otimizada."),
    t("diskmgmt", "disk", "Gerenciamento de Disco", "Partições, letras de unidade e discos virtuais.", true),
    t("resmon", "diag", "Monitor de Recursos", "Quem está usando o processador, a memória, o disco e a rede, em tempo real."),
    t("reliability", "diag", "Monitor de Confiabilidade", "Histórico de travamentos, erros e instalações, dia a dia."),
    t("events", "diag", "Visualizador de Eventos", "Os registros detalhados do Windows e dos programas."),
    t("msinfo", "diag", "Informações do Sistema", "Resumo completo de hardware, componentes e software."),
    t("dxdiag", "diag", "Diagnóstico do DirectX", "Placa de vídeo, som e drivers do DirectX."),
    t("sfc", "repair", "Verificar arquivos do sistema (SFC)", "Confere os arquivos protegidos do Windows e troca os corrompidos por cópias boas.", true, "sfc /scannow"),
    t("dism", "repair", "Reparar a imagem do Windows (DISM)", "Repara o repositório de onde o SFC tira as cópias boas.", true, "DISM /Online /Cleanup-Image /RestoreHealth"),
    t("chkdsk", "repair", "Verificar o disco do sistema (CHKDSK)", "Procura erros no sistema de arquivos da unidade do Windows, sem alterar nada.", true, "chkdsk C: (somente leitura)"),
    t("dns", "repair", "Limpar o cache de DNS", "Resolve sites que não abrem depois de uma mudança de rede ou de endereço.", false, "ipconfig /flushdns"),
  ];
}
export async function RunWindowsTool(_id: string) {}

// Reparo do Windows Update: na prévia, as etapas só avançam no tempo (nada roda).
const WU_STEPS = ["Parar os serviços do Windows Update", "Guardar o cache antigo do Windows Update", "Ligar os serviços de novo", "Reparar a imagem do Windows (DISM)", "Verificar os arquivos do sistema (SFC)"];
const WU_NOTES = ["Serviços parados.", "SoftwareDistribution → SoftwareDistribution.raiox-20261204-120000 · catroot2 → catroot2.raiox-20261204-120000", "Serviços ligados.", "A imagem do Windows foi verificada e reparada.", "Os arquivos do sistema foram verificados."];
let wuStarted = 0;
function wuStatus(): T.WURepairStatus | null {
  if (!wuStarted) return null;
  const done = Math.min(WU_STEPS.length, Math.floor((Date.now() - wuStarted) / 3000));
  const steps = WU_STEPS.map((title, i) => ({ key: String(i), title, state: i < done ? "ok" : i === done ? "run" : "wait", note: i < done ? WU_NOTES[i] : "" }));
  const finished = done >= WU_STEPS.length;
  return { dir: "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\sistema\\20261204-120000-windows-update", started: wuStarted, finished: finished ? wuStarted + 15000 : 0, done: finished, steps, renamed: done > 1 ? ["C:\\Windows\\SoftwareDistribution.raiox-20261204-120000", "C:\\Windows\\System32\\catroot2.raiox-20261204-120000"] : [], stale: false };
}
export async function RepairWindowsUpdate(): Promise<T.WURepairStatus> {
  await wait(600);
  wuStarted = Date.now();
  return wuStatus()!;
}
export async function GetWindowsUpdateRepair(): Promise<T.WURepairStatus | null> { return wuStatus(); }
export async function OpenWindowsUpdateSettings(_page: string) {}
let wuOld: T.WUOldCache[] = [
  { path: "C:\\Windows\\SoftwareDistribution.raiox-20261204-113529", kind: "SoftwareDistribution", size: 2.47 * GB, files: 17275, saved: Date.now() - 3 * 3600e3, live: true },
  { path: "C:\\Windows\\System32\\catroot2.raiox-20261204-113529", kind: "catroot2", size: 0.13 * GB, files: 7, saved: Date.now() - 3 * 3600e3, live: true },
];
export async function ListWUOldCaches(): Promise<T.WUOldCache[]> { await wait(300); return wuOld; }
export async function DeleteWUOldCaches(paths: string[]): Promise<T.WUOldCacheResult> {
  await wait(1800);
  const gone = wuOld.filter((c) => paths.includes(c.path));
  wuOld = wuOld.filter((c) => !paths.includes(c.path));
  return { removed: gone.length, failed: 0, freed: gone.reduce((s, c) => s + c.size, 0), items: gone.map((c) => ({ path: c.path, ok: true, note: "", size: c.size })), logDir: "C:\\Users\\voce\\AppData\\Roaming\\RaioXDoDisco\\sistema\\20261204-150000-cache-windows-update" };
}

// ---------- Arquivos inúteis ----------
let junkScan: T.JunkResult | null = null;
function makeJunkItems(): T.JunkItem[] {
  const L = "C:\\Users\\voce\\AppData\\Local", R = "C:\\Users\\voce\\AppData\\Roaming";
  const rows: [string, string, string, string, number, number, string][] = [
    [L + "\\CrashDumps\\explorer.exe.3340.dmp", "AppData\\Local", "CrashDumps", "dmp", 12.9 * MB, 9, "ok"],
    [L + "\\Google\\DriveFS\\Crashpad\\reports\\08590a71-e4af.dmp", "AppData\\Local", "Google\\DriveFS", "dmp", 2.3 * MB, 40, "ok"],
    [L + "\\Google\\DriveFS\\Crashpad\\reports\\fa3ac1d7-a1b8.dmp", "AppData\\Local", "Google\\DriveFS", "dmp", 2 * MB, 61, "ok"],
    [L + "\\Google\\GoogleUpdater\\updater.log.old", "AppData\\Local", "Google\\GoogleUpdater", "oldlog", 1 * MB, 0.3, "ok"],
    [L + "\\Google\\GoogleUpdater\\updater_history.jsonl.old", "AppData\\Local", "Google\\GoogleUpdater", "oldlog", 1 * MB, 1, "ok"],
    ["C:\\Program Files (x86)\\Google\\GoogleUpdater\\updater.log.old", "Arquivos de Programas (x86)", "Google\\GoogleUpdater", "oldlog", 1 * MB, 0.5, "protected"],
    [L + "\\Packages\\5319275A.WhatsAppDesktop_cv1g1gvanyjgm\\LocalCache\\EBWebView\\Default\\IndexedDB\\https_web.whatsapp.com_0.indexeddb.leveldb\\LOG.old", "AppData\\Local", "WhatsAppDesktop", "leveldb", 238 * 1024, 0.4, "ok"],
    [L + "\\Microsoft\\OneAuth\\accounts\\d6e65d42f8a0e263~RF96cc22.TMP", "AppData\\Local", "Microsoft\\OneAuth", "tmp", 2.8 * 1024, 30, "ok"],
    [L + "\\Microsoft\\OneAuth\\accounts\\d6e65d42f8a0e263~RF97ab10.TMP", "AppData\\Local", "Microsoft\\OneAuth", "tmp", 2.8 * 1024, 28, "ok"],
    [L + "\\Temp\\cv_debug.log.old", "AppData\\Local", "Pasta Temp", "oldlog", 48 * 1024, 2, "inuse"],
    [L + "\\Google\\Chrome\\User Data\\Default\\Local Storage\\leveldb\\LOG.old", "AppData\\Local", "Google\\Chrome", "leveldb", 310, 0.2, "ok"],
    [L + "\\Packages\\MSTeams_8wekyb3d8bbwe\\LocalCache\\Microsoft\\MSTeams\\EBWebView\\WV2Profile_tfl\\Local Storage\\leveldb\\LOG.old", "AppData\\Local", "MSTeams", "leveldb", 12.6 * 1024, 0.3, "ok"],
    [R + "\\Code\\Local Storage\\leveldb\\LOG.old", "AppData\\Roaming", "Code\\Local Storage", "leveldb", 420, 3, "ok"],
    ["C:\\ProgramData\\Kaspersky Lab\\AVP21.27\\dummy_1284097878.tmp", "ProgramData", "Kaspersky Lab\\AVP21.27", "tmp", 0, 90, "protected"],
  ];
  const label: Record<string, string> = { dmp: "Relatório de falha (.dmp)", oldlog: "Log antigo (.old)", leveldb: "Diário antigo (LOG.old)", tmp: "Temporário antigo (.tmp)" };
  const reason: Record<string, string> = { ok: "Pode ir para a Lixeira.", inuse: "Está aberto por um programa agora. Feche o programa e busque de novo.", protected: "Fica numa pasta protegida do sistema (Arquivos de Programas ou ProgramData). Apagar ali exige administrador, e o Raio-X não usa administrador." };
  return rows.map(([path, where, program, kind, size, days, state]) => ({
    id: nid(), path, where, program, kind, kindLabel: label[kind], size: Math.round(size), lastMod: now - days * DAY, state, reason: reason[state], selectable: state === "ok", sent: false,
  }));
}
export async function StartJunkScan(): Promise<T.JunkProgress> {
  const id = nid();
  (async () => {
    const dirs = ["C:\\Users\\voce\\AppData\\Local\\Google\\Chrome\\User Data", "C:\\Users\\voce\\AppData\\Local\\Packages", "C:\\Program Files\\Common Files"];
    for (let i = 0; i < dirs.length; i++) { await wait(500); emit("junk:progress", { scanId: id, current: dirs[i], dirs: (i + 1) * 61000, found: (i + 1) * 480, bytes: (i + 1) * 8 * MB, running: true }); }
    junkScan = { scanId: id, roots: [], items: makeJunkItems(), dirs: 290880, denied: 149, bin: { ...repoBin }, partial: false, durationMs: 57600 };
    emit("junk:done", id);
  })();
  return { scanId: id, current: "", dirs: 0, found: 0, bytes: 0, running: true };
}
export async function CancelJunkScan() {}
export async function GetJunkResult(_id: string): Promise<T.JunkResult> { return structuredClone(junkScan!); }
export async function CleanJunkFiles(_id: string, ids: string[]): Promise<T.JunkCleanResult> {
  await wait(600);
  const list = (junkScan?.items || []).filter((i) => ids.includes(i.id));
  const sent = list.slice(1).map((i) => ({ path: i.path, size: i.size, reason: "" }));
  const preserved = list.slice(0, 1).map((i) => ({ path: i.path, size: i.size, reason: "O arquivo mudou depois da busca (o programa voltou a usá-lo). Busque de novo." }));
  const sentBytes = sent.reduce((s, x) => s + x.size, 0);
  repoBin = { ...repoBin, used: repoBin.used + sentBytes, items: repoBin.items + sent.length };
  return { opId: nid(), sent, preserved, pending: [], sentBytes, bin: { ...repoBin } };
}
export async function CleanProtectedJunk(_id: string, ids: string[]): Promise<T.JunkCleanResult> {
  await wait(1500);
  const list = (junkScan?.items || []).filter((i) => ids.includes(i.id));
  const sent = list.filter((i) => !i.path.includes("Kaspersky")).map((i) => ({ path: i.path, size: i.size, reason: "" }));
  const preserved = list.filter((i) => i.path.includes("Kaspersky")).map((i) => ({ path: i.path, size: i.size, reason: "Acesso negado ao caminho. (o antivírus protege os próprios arquivos)" }));
  const sentBytes = sent.reduce((s, x) => s + x.size, 0);
  return { opId: nid(), sent, preserved, pending: [], sentBytes, bin: { ...repoBin } };
}

// ---------- Pontos de restauração ----------
let restoreSpace: T.RestoreSpace | null = null;
export async function GetRestoreSpace(): Promise<T.RestoreSpace | null> { return restoreSpace ? structuredClone(restoreSpace) : null; }
export async function MeasureRestoreSpace(): Promise<T.RestoreSpace> {
  await wait(1500);
  restoreSpace = {
    measured: Date.now(), used: 12.4 * GB, note: "",
    volumes: [{ volume: "C:", label: "Windows", used: 12.4 * GB, allocated: 13 * GB, max: 23.8 * GB, capacity: 476 * GB, copies: 5 }],
    points: [
      { seq: 52, description: "Antes de desinstalar Zoom Workplace (Raio-X)", created: now - 2 * DAY, kind: "Alteração de configuração" },
      { seq: 51, description: "Windows Update", created: now - 9 * DAY, kind: "Instalação de programa" },
      { seq: 50, description: "Ponto de verificação automático", created: now - 16 * DAY, kind: "Ponto de verificação" },
      { seq: 49, description: "Instalou NVIDIA Graphics Driver", created: now - 30 * DAY, kind: "Instalação de driver" },
    ],
  };
  return structuredClone(restoreSpace);
}


// ---------- Pastas vazias ----------
let emptyScan: T.EmptyScanResult | null = null;
let emptyStop = false;
export async function FindEmptyFolders(path: string): Promise<T.EmptyScanResult> {
  emptyStop = false;
  for (let i = 1; i <= 4 && !emptyStop; i++) { await wait(350); emit("empty:progress", i * 3100); }
  const root = path.replace(/[\\/]+$/, "");
  const rows: [string, number, number][] = [
    ["Instaladores\\setup_temp", 0, 210],
    ["Fotos 2019\\Viagem\\editadas", 2, 1500],
    ["projeto-antigo\\build\\obj", 5, 640],
    ["Nova pasta", 0, 33],
    ["Nova pasta (2)", 0, 33],
    ["jogos\\mods\\desativados", 1, 95],
    ["exportacoes\\2026-11", 0, 2],
  ];
  const items = rows.map(([rel, nested, days]) => ({ id: nid(), path: root + "\\" + rel, rel, nested, mod: now - days * DAY, recent: days < 7, selectable: true, reason: "", sent: false, nowEmpty: false }));
  emptyScan = { id: nid(), root, items, dirs: 12400, skipped: 37, denied: 2, truncated: false, cancelled: emptyStop, durationMs: 1400, bin: { ...repoBin } };
  return structuredClone(emptyScan);
}
export async function CancelEmptyFolders() { emptyStop = true; }
export async function TrashEmptyFolders(_id: string, ids: string[]): Promise<T.EmptyCleanResult> {
  await wait(500);
  const list = (emptyScan?.items || []).filter((i) => ids.includes(i.id));
  const keep = list.find((i) => i.recent);
  const sent = list.filter((i) => i !== keep).map((i) => ({ path: i.path, size: 0, reason: "" }));
  const preserved = keep ? [{ path: keep.path, size: 0, reason: "Apareceu um arquivo dentro depois da busca. A pasta ficou onde estava." }] : [];
  const folders = list.filter((i) => i !== keep).reduce((s, i) => s + i.nested + 1, 0);
  repoBin = { ...repoBin, items: repoBin.items + sent.length };
  // Simula a pasta de cima que ficou vazia: a do primeiro item enviado que
  // está dentro de outra pasta.
  const sentSet = new Set(sent.map((s) => s.path));
  let items = (emptyScan?.items || []).map((i) => (sentSet.has(i.path) ? { ...i, sent: true, selectable: false, reason: "Enviada à Lixeira." } : i));
  const nowEmpty: T.EmptyDir[] = [];
  const first = list.find((i) => sentSet.has(i.path) && i.rel.includes("\\"));
  if (first) {
    const rel = first.rel.slice(0, first.rel.lastIndexOf("\\"));
    const path = first.path.slice(0, first.path.lastIndexOf("\\"));
    if (!items.some((i) => i.path === path)) {
      nowEmpty.push({ id: nid(), path, rel, nested: 0, mod: now - 2 * DAY, recent: false, selectable: true, reason: "", sent: false, nowEmpty: true });
      items = [...items, ...nowEmpty];
    }
  }
  if (emptyScan) emptyScan = { ...emptyScan, items };
  return { opId: nid(), sent, preserved, folders, bin: { ...repoBin }, nowEmpty, items: structuredClone(items) };
}

// ---------- Versão nova ----------
export async function CheckUpdate(): Promise<T.UpdateInfo> {
  await wait(600);
  return {
    current: "2.4.0", latest: "2.5.0", newer: true, name: "Raio-X do Disco 2.5.0", source: "web",
    url: "https://github.com/rrartale/Raio-X/releases/tag/v2.5.0", notes: "Arquivos repetidos e outras melhorias.", published: now - 2 * DAY,
  };
}
// Na prévia, baixar e instalar só simulam (nada é baixado nem trocado).
export async function DownloadUpdate(): Promise<T.UpdateReady> {
  await wait(1500);
  const dir = "C:\\Users\\voce\\Programas";
  return { version: "2.5.0", path: dir + "\\RaioXDoDisco-2.5.0.novo", size: 14.2 * MB, sha256: "55E78661AD38B9E6F304ED219903A2801689744F2763B457F294C6917ADE7898", exe: dir + "\\RaioXDoDisco.exe", backup: dir + "\\RaioXDoDisco (versão anterior 2.4.0).exe" };
}
export async function InstallUpdate(): Promise<void> {
  await wait(800);
  throw new Error("Na prévia o programa não é trocado.");
}

// ---------- Arquivos repetidos ----------
let dupScan: T.DupScanResult | null = null;
let dupStop = false;
export async function FindDuplicateFiles(path: string, minSize: number): Promise<T.DupScanResult> {
  dupStop = false;
  for (let i = 1; i <= 3 && !dupStop; i++) { await wait(300); emit("dupfind:progress", { phase: "list", files: i * 9000, done: 0, total: 0, bytes: 0, file: "" }); }
  for (let i = 1; i <= 4 && !dupStop; i++) { await wait(300); emit("dupfind:progress", { phase: "full", files: 27000, done: i * 40, total: 160, bytes: i * 900 * MB, file: path + "\\Fotos\\IMG_" + (2000 + i) + ".jpg" }); }
  const root = path.replace(/[\\/]+$/, "");
  let n = 0;
  const f = (rel: string, days: number, keep = false, reason = ""): T.DupFile => ({ id: String(++n), path: root + "\\" + rel, rel, mod: now - days * DAY, keep, selectable: !reason, reason, sent: false });
  const dll = "Parte de programa: cópias iguais em vários lugares são normais.";
  const groups: T.DupGroup[] = [
    { id: "g1", size: 3.8 * GB, hash: "a1", ext: ".iso", files: [f("Win11_24H2.iso", 300, true), f("Instaladores\\Win11_24H2 (1).iso", 120)] },
    { id: "g2", size: 1.2 * GB, hash: "b2", ext: ".mp4", files: [f("Vídeos\\aniversario.mp4", 700, true), f("Celular\\DCIM\\VID_20250412.mp4", 690), f("Backup celular\\VID_20250412.mp4", 400)] },
    { id: "g3", size: 412 * MB, hash: "c3", ext: ".zip", files: [f("projeto-final.zip", 60, true), f("projeto-final - Cópia.zip", 58)] },
    { id: "g4", size: 18 * MB, hash: "d4", ext: ".dll", files: [f("Jogos\\A\\bin\\engine.dll", 200, true, dll), f("Jogos\\B\\bin\\engine.dll", 150, false, dll)] },
    ...Array.from({ length: 24 }, (_, i): T.DupGroup => ({ id: "f" + i, size: (4 + i) * MB, hash: "e" + i, ext: ".jpg", files: [f(`Imagens\\2024\\IMG_${3000 + i}.jpg`, 500, true), f(`Downloads\\IMG_${3000 + i}.jpg`, 30)] })),
  ];
  dupScan = { id: nid(), root, minSize, groups, files: 27184, compared: 160, readBytes: 5.4 * GB, skipped: 42, cloudOnly: 318, hardLinks: 3, denied: 1, truncated: false, cancelled: dupStop, durationMs: 41000, bin: { ...repoBin } };
  return structuredClone(dupScan);
}
export async function CancelDuplicateFiles() { dupStop = true; }
export async function TrashDuplicateFiles(_id: string, ids: string[]): Promise<T.DupCleanResult> {
  await wait(700);
  const sent: T.TrashOutcome[] = [], preserved: T.TrashOutcome[] = [];
  let freed = 0;
  const groups = (dupScan?.groups || []).map((g) => ({ ...g, files: (g.files || []).map((x) => {
    if (!ids.includes(x.id)) return x;
    if (x.rel.startsWith("Backup celular")) { preserved.push({ path: x.path, size: g.size, reason: "O arquivo mudou depois da busca; ele foi mantido." }); return x; }
    sent.push({ path: x.path, size: g.size, reason: "" }); freed += g.size;
    return { ...x, sent: true, selectable: false, reason: "Enviado à Lixeira." };
  }) }));
  if (dupScan) dupScan = { ...dupScan, groups };
  repoBin = { ...repoBin, items: repoBin.items + sent.length, used: repoBin.used + freed };
  return { opId: nid(), sent, preserved, freed, bin: { ...repoBin }, groups: structuredClone(groups) };
}

// ---------- Mapa visual ----------
export async function GetTreemap(id: string, path: string): Promise<T.TreeNode> {
  await wait(250);
  const lv = await GetLevel(id, path);
  const base = path.replace(/\\$/, "");
  const min = lv.size / 1500;
  const SUB = ["Dados", "Cache", "Instalados", "Antigos", "Backups", "Logs", "Modelos"];
  const build = (name: string, p: string, size: number, depth: number, seed: number): T.TreeNode => {
    const node: T.TreeNode = { name, path: p, size: Math.round(size), files: Math.max(1, Math.round(size / (4 * MB))), kind: "dir", count: 0, denied: false, protected: "", children: null };
    if (depth === 0 || size < min * 4) return node;
    const own = size * (0.04 + (seed % 5) * 0.03);
    let left = size - own;
    const kids: T.TreeNode[] = [];
    let small = 0, count = 0;
    SUB.slice(0, 3 + (seed % 5)).forEach((s, i, a) => {
      const part = i === a.length - 1 ? left : left * (0.38 + ((seed + i) % 4) * 0.08);
      left -= part;
      if (part >= min) kids.push(build(s, p + "\\" + s, part, depth - 1, seed * 7 + i + 1));
      else { small += part; count++; }
    });
    if (own >= min) kids.push({ name: "Arquivos soltos", path: p, size: Math.round(own), files: 12 + seed % 40, kind: "files", count: 0, denied: false, protected: "", children: null });
    else small += own;
    if (small > 0) kids.push({ name: "Itens pequenos", path: p, size: Math.round(small), files: 30, kind: "other", count, denied: false, protected: "", children: null });
    node.children = kids.sort((a, b) => b.size - a.size);
    node.size = kids.reduce((s, k) => s + k.size, 0);
    return node;
  };
  const kids: T.TreeNode[] = [];
  let small = 0, count = 0;
  (lv.children || []).forEach((c, i) => {
    if (c.size < min) { small += c.size; count++; return; }
    const n: T.TreeNode = c.hasSub ? build(c.name, c.path, c.size, 2, i + 3) : { name: c.name, path: c.path, size: c.size, files: c.files, kind: "dir", count: 0, denied: false, protected: "", children: null };
    n.denied = c.denied;
    n.protected = c.protected;
    if (c.denied) n.children = null;
    kids.push(n);
  });
  kids.push({ name: "Arquivos soltos", path: base, size: lv.ownSize, files: lv.ownFiles, kind: "files", count: 0, denied: false, protected: "", children: null });
  if (small > 0) kids.push({ name: "Itens pequenos", path: base, size: Math.round(small), files: 40, kind: "other", count, denied: false, protected: "", children: null });
  kids.sort((a, b) => b.size - a.size);
  return { name: path, path, size: kids.reduce((s, k) => s + k.size, 0), files: lv.files, kind: "dir", count: 0, denied: false, protected: lv.protected, children: kids };
}

// ---------- Pastas críticas e Auditoria do Windows Installer ----------
export async function GetProtectedDirs(): Promise<T.CriticalDir[]> {
  const d = (id: string, path: string, label: string, why: string, anyVolume = false): T.CriticalDir => ({ id, path, label, why, anyVolume });
  return [
    d("installer", "C:\\Windows\\Installer", "Cache do Windows Installer", "Guarda as cópias que o Windows usa para reparar, atualizar e desinstalar programas."),
    d("winsxs", "C:\\Windows\\WinSxS", "Repositório de componentes (WinSxS)", "É de onde o Windows instala atualizações e recursos. Só o próprio Windows sabe limpar."),
    d("system32", "C:\\Windows\\System32", "System32", "Arquivos principais do Windows."),
    d("syswow64", "C:\\Windows\\SysWOW64", "SysWOW64", "Arquivos do Windows para programas de 32 bits."),
    d("servicing", "C:\\Windows\\servicing", "Manutenção do Windows (servicing)", "Usada pelas atualizações do Windows."),
    d("driverstore", "C:\\Windows\\System32\\DriverStore", "Repositório de drivers (DriverStore)", "Guarda os drivers instalados e os de reserva."),
    d("packagecache", "C:\\ProgramData\\Package Cache", "Package Cache", "Instaladores guardados para reparar e desinstalar programas (Visual Studio, .NET e outros)."),
    d("svi", "C:\\System Volume Information", "System Volume Information", "Pontos de restauração e dados do sistema de arquivos.", true),
    d("recovery", "C:\\Recovery", "Recuperação do Windows (Recovery)", "Ambiente de recuperação do Windows."),
  ];
}

let msiScan: T.MsiAuditResult | null = null;
let msiStop = false;
function makeMsiAudit(id: string, cancelled: boolean): T.MsiAuditResult {
  const dir = "C:\\Windows\\Installer";
  const LABEL: Record<string, string> = { linked: "Vinculado", protected: "Protegido", orphan: "Possível órfão", unknown: "Indeterminado", conflict: "Inconsistente", missing: "Referência ausente" };
  const ref = (code: string, name: string, publisher: string, version: string, patch = "", state = ""): T.MsiRef => ({ code, name, publisher, version, context: "machine", userSid: "", patch, state });
  const acrobat = "{AC76BA86-1033-FF00-7760-BC15014EA700}", vc = "{5AF95FD8-A22E-458F-ACEE-C61BD787178E}", node = "{E1D5F1A0-8D3B-4E5B-9C39-0D3D0C1C2A11}", zoom = "{0B76DE11-5937-4491-A66A-617E42170AFF}";
  const lic = "{90160000-008F-0000-1000-0000000FF1CE}", ext = "{90160000-008C-0000-0000-0000000FF1CE}", old = "{7C9E6679-7425-40DE-944B-E07FC1F90AE7}";
  const P = {
    acrobat: ref(acrobat, "Adobe Acrobat (64-bit)", "Adobe", "26.001.20203"),
    vc: ref(vc, "Microsoft Visual C++ 2022 X64 Minimum Runtime", "Microsoft Corporation", "14.44.35211"),
    node: ref(node, "Node.js", "Node.js Foundation", "24.11.0"),
    zoom: ref(zoom, "Zoom Workplace (64-bit)", "Zoom", "6.6.11"),
    lic: ref(lic, "Office 16 Click-to-Run Licensing Component", "Microsoft Corporation", "16.0.19328"),
    ext: ref(ext, "Office 16 Click-to-Run Extensibility Component", "Microsoft Corporation", "16.0.19328"),
    old: ref(old, "Driver de impressora (antigo)", "Fabricante de exemplo", "3.2.0"),
  };
  const api = (r: T.MsiRef) => "Lista oficial de programas do Windows Installer: " + r.name + " usa este arquivo como cópia local (LocalPackage).";
  const reg = (r: T.MsiRef) => "Registro do Windows (UserData): a mesma ligação aparece para " + r.name + ".";
  const make = (cls: string, name: string, kind: string, size: number, days: number, products: T.MsiRef[], evidence: string[], reason: string, files = 1): T.MsiEntry => {
    const isDir = kind === "dir" || kind === "guiddir" || kind === "patchcache";
    const m = /\.[a-z0-9]+$/i.exec(name);
    const p = products[0];
    return { id: nid(), class: cls, label: LABEL[cls], name, ext: isDir ? "(pasta)" : m ? m[0].toLowerCase() : "(sem extensão)", kind, path: dir + "\\" + name, isDir, size: Math.round(size), files, modTime: cls === "missing" ? 0 : now - days * DAY,
      product: p ? p.name : "", publisher: p ? p.publisher : "", version: p ? p.version : "", products, evidence, reason, unread: false };
  };
  const linked = (name: string, kind: string, size: number, days: number, r: T.MsiRef) => make("linked", name, kind, size, days, [r], [api(r), reg(r)], "O Windows Installer registra este arquivo para " + r.name + ". Ele é usado para reparar, atualizar e desinstalar esse programa.");
  const patch = ref(acrobat, P.acrobat.name, P.acrobat.publisher, P.acrobat.version, "{AC76BA86-1033-FF00-7760-BC15014EA701}", "applied");
  const oldPatch = ref(acrobat, P.acrobat.name, P.acrobat.publisher, P.acrobat.version, "{AC76BA86-1033-FF00-7760-BC15014EA6F9}", "superseded");
  const orphanWhy = cancelled
    ? "Nenhuma referência foi encontrada, mas a análise foi interrompida antes do fim. Sem o inventário completo não dá para dizer que o item está sem uso."
    : "As fontes consultadas foram lidas por completo e nenhuma registra este item. Isso é só um indício: não quer dizer que seja seguro apagar.";
  const orphan = cancelled ? "unknown" : "orphan";
  const entries: T.MsiEntry[] = [
    make("linked", "4f5e6d.msp", "msp", 980 * MB, 12, [patch], ["Lista oficial de atualizações: o patch " + patch.patch + " de " + patch.name + " usa este arquivo.", "Registro do Windows (UserData): a mesma ligação aparece."], "O Windows Installer registra esta atualização para " + patch.name + ". Ela é necessária para reparar ou remover o programa."),
    linked("1a2b3c.msi", "msi", 412 * MB, 40, P.acrobat),
    linked("7a8b9c.msi", "msi", 148 * MB, 200, P.vc),
    linked("2d3e4f.msi", "msi", 96 * MB, 25, P.node),
    linked("5b6c7d.msi", "msi", 64 * MB, 9, P.zoom),
    make("linked", "8e9f0a.msi", "msi", 38 * MB, 70, [P.lic, P.ext], [api(P.lic), api(P.ext), "O mesmo arquivo serve a 2 programas."], "O Windows Installer registra este arquivo para 2 programas: " + P.lic.name + " e " + P.ext.name + "."),
    make("linked", "3c4d5e.mst", "mst", 24 * 1024, 9, [P.zoom], ["Lista oficial de programas: " + P.zoom.name + " registra esta transformação (Transforms)."], "Arquivo de ajustes da instalação de " + P.zoom.name + "."),
    make("linked", lic, "guiddir", 2.1 * MB, 70, [P.lic], ["O nome da pasta é o código de produto de " + P.lic.name + ", que está no inventário."], "Pasta com ícones e dados de " + P.lic.name + ".", 14),
    make("protected", "$PatchCache$", "patchcache", 600 * MB, 12, [], ["Pasta da estrutura do Windows Installer: guarda os arquivos originais que as atualizações substituíram."], "Faz parte da estrutura do próprio Windows Installer. Sem ela, desinstalar uma atualização pode pedir o disco de instalação.", 212),
    make(orphan, "9a8b7c.msi", "msi", 58 * MB, 610, [], [], orphanWhy),
    make(orphan, "{6F320B93-EE3C-4826-85E0-ADF79F8D4C61}", "guiddir", 1.2 * MB, 820, [], [], orphanWhy, 6),
    make("unknown", "MSI1F2A.tmp", "dir", 12 * 1024, 3, [], [], "Pasta temporária do Windows Installer. O inventário não registra pastas assim, então não dá para concluir nada sobre ela.", 2),
    make("unknown", "wix{5AF95FD8-A22E-458F-ACEE-C61BD787178E}.SchedServiceConfig.rmi", "file", 2 * 1024, 200, [], [], "Não é um arquivo de instalação (.msi, .msp ou .mst). O inventário do Windows Installer não registra este tipo de arquivo."),
    make("conflict", "6d7e8f.msi", "msi", 12 * MB, 300, [P.old], [reg(P.old), "A lista oficial de programas do Windows Installer não conhece esse produto."], "O Registro liga este arquivo a " + P.old.name + ", mas a lista oficial de programas não confirma. As fontes discordam."),
    make("missing", "b1c2d3.msp", "msp", 0, 0, [oldPatch], ["Lista oficial de atualizações: o patch " + oldPatch.patch + " aponta para este arquivo, que não existe no disco."], "O Windows Installer registra este arquivo para " + oldPatch.name + ", mas ele não existe no disco. O patch já foi substituído por um mais novo; é comum o arquivo antigo ser removido, e isso normalmente não causa problema."),
    make("missing", "e4f5a6.msi", "msi", 0, 0, [P.old], [reg(P.old) + " O arquivo não existe no disco."], "O Windows Installer registra este arquivo para " + P.old.name + ", mas ele não existe no disco. Reparar, atualizar ou desinstalar esse programa pode falhar."),
  ];
  const totals: T.MsiTotals = { bytes: 0, files: 0, items: 0, linkedBytes: 0, orphanBytes: 0, unknownBytes: 0, protectedBytes: 0, conflictBytes: 0, missing: 0, cleanableBytes: 0 };
  const byClass = new Map<string, T.MsiStat>(), byExt = new Map<string, T.MsiStat>(), uses = new Map<string, T.MsiProductUse>();
  for (const e of entries) {
    const c = byClass.get(e.class) || { key: e.class, label: e.label, bytes: 0, count: 0 };
    c.count++; byClass.set(e.class, c);
    if (e.class === "missing") { totals.missing++; continue; }
    c.bytes += e.size; totals.bytes += e.size; totals.files += e.files; totals.items++;
    if (e.class === "linked") totals.linkedBytes += e.size;
    else if (e.class === "orphan") totals.orphanBytes += e.size;
    else if (e.class === "unknown") totals.unknownBytes += e.size;
    else if (e.class === "protected") totals.protectedBytes += e.size;
    else if (e.class === "conflict") totals.conflictBytes += e.size;
    const x = byExt.get(e.ext) || { key: e.ext, label: e.ext, bytes: 0, count: 0 };
    x.bytes += e.size; x.count++; byExt.set(e.ext, x);
    const refs = e.products || [];
    for (const r of refs) {
      const u = uses.get(r.name) || { name: r.name, publisher: r.publisher, bytes: 0, files: 0 };
      u.bytes += Math.round(e.size / refs.length); u.files++; uses.set(r.name, u);
    }
  }
  const order = ["linked", "protected", "orphan", "unknown", "conflict", "missing"];
  const src = (sid: string, name: string, count: number, allUsers: boolean, notes: string[] = []): T.MsiSourceStatus => ({ id: sid, name, ok: true, partial: cancelled, error: cancelled ? "A leitura foi interrompida." : "", count, notes, allUsers });
  const sources = [
    src("api-products", "Lista oficial de programas (Windows Installer)", 109, false, ["Sem administrador, os programas instalados só para outros usuários não aparecem nesta fonte; o Registro cobre esses casos."]),
    src("api-patches", "Lista oficial de atualizações (Windows Installer)", 40, false),
    src("registry", "Registro do Windows (HKLM, somente leitura)", 148, true),
  ];
  return {
    scanId: id, dir, entries, totals,
    byClass: order.map((k) => byClass.get(k)).filter((x): x is T.MsiStat => !!x),
    byExt: [...byExt.values()].sort((a, b) => b.bytes - a.bytes),
    topFiles: entries.filter((e) => !e.isDir && e.class !== "missing").sort((a, b) => b.size - a.size).slice(0, 10),
    products: [...uses.values()].sort((a, b) => b.bytes - a.bytes),
    sources,
    coverage: { level: cancelled ? "partial" : "complete", ok: cancelled ? 0 : 3, total: 3, conclusive: !cancelled, notes: cancelled ? ["A análise foi cancelada antes de ler todas as fontes."] : [] },
    limits: [
      "O Raio-X roda sem administrador. Instalações feitas só para outros usuários do computador são lidas pelo Registro, mas não pela lista oficial.",
      "A análise olha o primeiro nível da pasta; as subpastas entram somadas (tamanho e quantidade de arquivos).",
      "O conteúdo dos pacotes não é aberto: a ligação vem só do inventário do Windows.",
    ],
    elevated: false, partial: cancelled, cancelled, error: "", unread: 0, records: 297, durationMs: 1500, finishedAt: Date.now(),
  };
}
export async function StartMsiAudit(): Promise<T.MsiProgress> {
  const id = nid();
  msiStop = false;
  (async () => {
    const steps: [string, string, number, number, number][] = [
      ["inventory", "Programas instalados para todos os usuários", 109, 0, 0],
      ["inventory", "Atualizações registradas", 297, 0, 0],
      ["scan", "C:\\Windows\\Installer\\$PatchCache$", 297, 760, 1.4 * GB],
      ["classify", "Comparando os arquivos com o inventário", 297, 1474, 2.4 * GB],
    ];
    for (const [phase, current, records, files, bytes] of steps) {
      if (msiStop) break;
      emit("msi:progress", { scanId: id, phase, current, records, files, bytes, running: true, cancelled: false });
      await wait(450);
    }
    msiScan = makeMsiAudit(id, msiStop);
    emit("msi:done", id);
  })();
  return { scanId: id, phase: "inventory", current: "", records: 0, files: 0, bytes: 0, running: true, cancelled: false };
}
export async function CancelMsiAudit() { msiStop = true; }
export async function GetMsiAuditResult(_id: string): Promise<T.MsiAuditResult> { return structuredClone(msiScan!); }
export async function ExportMsiAudit(_id: string, format: string): Promise<string> {
  await wait(200);
  return "C:\\Users\\voce\\Documents\\auditoria-windows-installer-2026-12-02." + format;
}
