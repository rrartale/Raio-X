export type * from "../../bindings/raiox/internal/core/models";
export type { AboutInfo, AppInfo, CheckResult } from "../../bindings/raiox/models";

export interface ScanProgress { scanId: string; current: string; files: number; dirs: number; bytes: number; denied: number; elapsedMs: number; running: boolean; cancelled: boolean; partial: boolean; error: string }
export interface ProjectProgress { scanId: string; phase: string; current: string; dirs: number; found: number; sized: number; bytes: number; running: boolean; cancelled: boolean }
export interface DupProgress { planId: string; file: string; done: number; total: number; bytes: number; bytesAll: number; finished: boolean; cancelled: boolean }
export interface DupFindProgress { phase: "list" | "edge" | "full"; files: number; done: number; total: number; bytes: number; file: string }
export interface ClaudeProgress { planId: string; batch: number; batches: number; files: number; message: string; done: boolean }

// Sobras de repositório: chegam por evento (repo:progress / repo:done), por isso
// não aparecem nos bindings gerados.
export type RepoRec = "delete" | "rebuild" | "decide" | "keep";
export type RepoSection = "worktree" | "ignored" | "inside" | "local" | "temp" | "external";
export interface RepoItem {
  id: string; path: string; rel: string; section: RepoSection; kind: string; kindLabel: string; isDir: boolean;
  size: number; files: number; readOnly: number; cloudOnly: number; lastMod: number;
  rec: RepoRec; reason: string; badges: string[] | null; links: string[] | null; branch: string;
  selectable: boolean; sent: boolean; partial: boolean;
}
export interface RepoTotals { delete: number; rebuild: number; decide: number; keep: number }
export interface RepoAuditResult {
  scanId: string; root: string; branch: string; gitFound: boolean; gitNote: string; refs: string[] | null;
  items: RepoItem[] | null; totals: RepoTotals; prunable: number;
  bin: import("../../bindings/raiox/internal/core/models").RecycleBinInfo;
  warnings: string[] | null; partial: boolean; workOk: boolean; workReason: string; durationMs: number;
}
export interface RepoProgress { scanId: string; phase: string; current: string; items: number; measured: number; bytes: number; running: boolean; cancelled: boolean }
