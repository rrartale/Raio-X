export type * from "../../bindings/raiox/internal/core/models";
export type { AboutInfo, AppInfo, CheckResult } from "../../bindings/raiox/models";

export interface ScanProgress { scanId: string; current: string; files: number; dirs: number; bytes: number; denied: number; elapsedMs: number; running: boolean; cancelled: boolean; partial: boolean; error: string }
export interface ProjectProgress { scanId: string; phase: string; current: string; dirs: number; found: number; sized: number; bytes: number; running: boolean; cancelled: boolean }
export interface DupProgress { planId: string; file: string; done: number; total: number; bytes: number; bytesAll: number; finished: boolean; cancelled: boolean }
export interface ClaudeProgress { planId: string; batch: number; batches: number; files: number; message: string; done: boolean }
