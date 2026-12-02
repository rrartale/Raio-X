// Backend Tauri (Rust), em migração tela por tela a partir do Wails/Go.
// Os métodos já portados chamam os comandos de src-tauri/src/lib.rs; todo o
// resto continua vindo dos dados simulados de mock.ts.
import { invoke } from "@tauri-apps/api/core";
import type * as T from "./types";

export * from "./mock";

// Tela Unidades
export async function GetDrives(): Promise<T.Drive[]> {
  return invoke<T.Drive[]>("get_drives");
}
export async function OpenFolder(path: string): Promise<void> {
  await invoke("open_folder", { path });
}
