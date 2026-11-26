// Backend real: métodos gerados por `wails3 generate bindings` e eventos do runtime v3.
import { Events } from "@wailsio/runtime";
export * from "../../bindings/raiox/app";

export const isMock = false;

/** Assina um evento emitido pelo Go; devolve a função que cancela a assinatura. */
export function onEvent<T>(name: string, cb: (data: T) => void): () => void {
  return Events.On(name, (ev: { data: unknown }) => cb(ev.data as T));
}
