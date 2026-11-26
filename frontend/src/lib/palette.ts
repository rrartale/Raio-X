// Paleta dos gráficos (validada para daltonismo nos dois temas). As cores de
// série seguem a entidade, nunca a posição no ranking.
export interface VizPalette { series1: string; series2: string; neutral: string; text: string; muted: string; grid: string }

export const VIZ_LIGHT: VizPalette = {
  series1: "#2a78d6", series2: "#eb6834", neutral: "#b4b2aa", text: "#0b0b0b", muted: "#52514e", grid: "#e6e5e0",
};
export const VIZ_DARK: VizPalette = {
  series1: "#3987e5", series2: "#d95926", neutral: "#5c5b56", text: "#f0efec", muted: "#c3c2b7", grid: "#2d2d2b",
};

// Cores de estado: sempre acompanhadas de ícone e rótulo.
export const STATUS = { good: "#0ca30c", warning: "#fab219", serious: "#ec835a", critical: "#d03b3b" };
