// Exportação da lista de programas: CSV para o Excel em português (separador
// ";" e BOM UTF-8) e uma página HTML independente, com ordenação por coluna.
import type { InstalledApp } from "../api";

const MB = 1024 * 1024;
const d2 = (n: number) => String(n).padStart(2, "0");
const date = (ms: number) => { if (!ms) return ""; const d = new Date(ms); return `${d2(d.getDate())}/${d2(d.getMonth() + 1)}/${d.getFullYear()}`; };
const kind = (x: InstalledApp) => (x.kind === "store" ? "Microsoft Store" : "Programa");
const situation = (x: InstalledApp) => (x.orphan ? "Só o registro (pasta e desinstalador apagados)" : x.system ? "Componente do Windows" : x.locationMissing ? "Pasta de instalação não existe" : "");
const human = (b: number) => {
  if (!b) return "";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0, v = b;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return v.toLocaleString("pt-BR", { maximumFractionDigits: v < 10 && i ? 1 : 0 }) + " " + u[i];
};

const COLS: [string, (x: InstalledApp) => string | number][] = [
  ["Programa", (x) => x.name],
  ["Editor", (x) => x.publisher],
  ["Versão", (x) => x.version],
  ["Tipo", kind],
  ["Arquitetura", (x) => x.arch],
  ["Instalado para", (x) => x.scope],
  ["Instalado em", (x) => date(x.installed)],
  ["Atualizado em", (x) => date(x.updated)],
  ["Tamanho (MB)", (x) => (x.size ? Math.round((x.size / MB) * 10) / 10 : "")],
  ["Pasta de instalação", (x) => x.location],
  ["Situação", situation],
];

export function appsToCSV(apps: InstalledApp[]): string {
  const cell = (v: string | number) => {
    if (typeof v === "number") return v.toLocaleString("pt-BR", { useGrouping: false });
    return /[;"\r\n]/.test(v) || /^[=+\-@]/.test(v) ? `"${(/^[=+\-@]/.test(v) ? "'" : "") + v.replace(/"/g, '""')}"` : v;
  };
  const lines = [COLS.map(([h]) => h).join(";"), ...apps.map((x) => COLS.map(([, f]) => cell(f(x) ?? "")).join(";"))];
  return "﻿" + lines.join("\r\n") + "\r\n";
}

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);

export function appsToHTML(apps: InstalledApp[], filter: string): string {
  const now = new Date();
  const total = apps.reduce((s, x) => s + (x.size || 0), 0);
  const store = apps.filter((x) => x.kind === "store").length;
  const rows = apps.map((x) => `<tr>
<td data-v="${esc(x.name.toLowerCase())}"><b>${esc(x.name)}</b>${x.orphan ? ' <span class="tag warn">só o registro</span>' : ""}${x.system ? ' <span class="tag">Windows</span>' : ""}<div class="sub">${esc(x.publisher || "Editor não informado")}</div></td>
<td class="mono">${esc(x.version || "—")}</td>
<td><span class="tag${x.kind === "store" ? " blue" : ""}">${kind(x)}</span><div class="sub">${esc(x.arch || "")}</div></td>
<td data-v="${x.installed || 0}">${date(x.installed) || "—"}</td>
<td data-v="${x.updated || 0}">${date(x.updated) || "—"}</td>
<td data-v="${x.size || 0}" class="num">${human(x.size) || "—"}</td>
<td class="mono path">${esc(x.location || "")}</td>
</tr>`).join("\n");
  return `<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Programas instalados — ${date(now.getTime())}</title>
<style>
:root{color-scheme:light dark;--line:rgba(127,127,127,.22);--muted:rgba(127,127,127,1)}
body{font:14px/1.45 "Segoe UI",system-ui,sans-serif;margin:32px;}
h1{font-size:24px;margin:0 0 4px}.lead{color:var(--muted);margin:0 0 20px}
.kpis{display:flex;gap:28px;flex-wrap:wrap;margin:0 0 20px}.kpis div{font-size:12px;color:var(--muted)}.kpis b{display:block;font-size:20px;color:CanvasText}
table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:8px 10px;border-bottom:1px solid var(--line);vertical-align:top}
th{position:sticky;top:0;background:Canvas;cursor:pointer;user-select:none;font-weight:600;white-space:nowrap}th:hover{text-decoration:underline}
th.asc::after{content:" ▲";font-size:10px}th.desc::after{content:" ▼";font-size:10px}
tr:hover td{background:rgba(127,127,127,.07)}.sub{font-size:12px;color:var(--muted)}.num{text-align:right;white-space:nowrap}
.mono{font-family:"Cascadia Mono",Consolas,monospace;font-size:12px}.path{word-break:break-all;max-width:420px}
.tag{display:inline-block;font-size:11px;padding:1px 7px;border-radius:6px;background:rgba(127,127,127,.16)}.tag.blue{background:rgba(42,120,214,.18)}.tag.warn{background:rgba(250,173,20,.25)}
footer{margin-top:24px;font-size:12px;color:var(--muted)}
@media print{th{position:static}body{margin:12px}}
</style></head><body>
<h1>Programas instalados</h1>
<p class="lead">Gerado pelo Raio-X do Disco em ${date(now.getTime())} às ${d2(now.getHours())}:${d2(now.getMinutes())}${filter ? " · " + esc(filter) : ""}</p>
<div class="kpis"><div><b>${apps.length.toLocaleString("pt-BR")}</b>itens</div><div><b>${(apps.length - store).toLocaleString("pt-BR")}</b>programas</div><div><b>${store.toLocaleString("pt-BR")}</b>apps da Store</div><div><b>${human(total) || "—"}</b>espaço conhecido</div></div>
<table><thead><tr><th data-t="s">Programa</th><th data-t="s">Versão</th><th data-t="s">Tipo</th><th data-t="n" class="desc">Instalado em</th><th data-t="n">Atualizado em</th><th data-t="n">Tamanho</th><th data-t="s">Pasta de instalação</th></tr></thead>
<tbody>
${rows}
</tbody></table>
<footer>Clique no título de uma coluna para ordenar. Datas e tamanhos como informados pelo Windows e pelos instaladores.</footer>
<script>
document.querySelectorAll("th").forEach(function(th,i){th.addEventListener("click",function(){
var tb=document.querySelector("tbody"),rows=[].slice.call(tb.rows),num=th.dataset.t==="n",asc=!th.classList.contains("asc");
document.querySelectorAll("th").forEach(function(h){h.classList.remove("asc","desc")});th.classList.add(asc?"asc":"desc");
var v=function(r){var c=r.cells[i];var d=c.dataset.v!==undefined?c.dataset.v:c.textContent.trim().toLowerCase();return num?Number(d):d};
rows.sort(function(a,b){var x=v(a),y=v(b);return (x<y?-1:x>y?1:0)*(asc?1:-1)});rows.forEach(function(r){tb.appendChild(r)});
})});
</script>
</body></html>
`;
}
