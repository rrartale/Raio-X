// Ponto único de acesso ao backend. O alias @backend aponta para o Wails (build
// normal) ou para dados simulados (npm run mock).
export * as api from "@backend";
export { onEvent, isMock } from "@backend";
export * from "./types";
