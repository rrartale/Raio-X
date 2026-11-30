import { AgCharts } from "ag-charts-react";
import { BarSeriesModule, CategoryAxisModule, LegendModule, ModuleRegistry, NumberAxisModule, type AgChartOptions } from "ag-charts-community";
import { useMemo } from "react";
import { useViz } from "../lib/ui";
import { fmtBytes } from "../lib/format";

// Registrado aqui, e não no main.tsx, para o AG Charts só carregar com as telas que têm gráfico.
ModuleRegistry.registerModules([BarSeriesModule, CategoryAxisModule, NumberAxisModule, LegendModule]);

export interface BarDatum { label: string; value: number; value2?: number; title?: string; sub?: string; key?: string }

const clip = (s: string, n = 22) => (s.length > n ? s.slice(0, n - 1) + "…" : s);

/**
 * Barras horizontais de tamanhos (bytes). Uma série: sem legenda (o título do
 * cartão nomeia a medida). Com `second`, vira barra empilhada de duas séries
 * com legenda.
 */
export function SizeBars({ data, height, onClick, first = "Tamanho", second }: {
  data: BarDatum[]; height?: number; onClick?: (d: BarDatum) => void; first?: string; second?: string;
}) {
  const { chartTheme, viz } = useViz();
  const options = useMemo<AgChartOptions>(() => {
    const tip = (key: "value" | "value2", name: string) => ({
      renderer: ({ datum }: { datum: BarDatum }) => ({
        heading: datum.title || datum.label,
        data: [{ label: name, value: fmtBytes(datum[key] || 0) }, ...(datum.sub ? [{ label: "Detalhe", value: datum.sub }] : [])],
      }),
    });
    const listeners = onClick ? { seriesNodeClick: (e: { datum: BarDatum }) => onClick(e.datum) } : undefined;
    const series: unknown[] = [
      { type: "bar", direction: "horizontal", xKey: "label", yKey: "value", yName: first, fill: viz.series1, stacked: !!second, cornerRadius: second ? 0 : 4, tooltip: tip("value", first), listeners },
    ];
    if (second) series.push({ type: "bar", direction: "horizontal", xKey: "label", yKey: "value2", yName: second, fill: viz.neutral, stacked: true, cornerRadius: 4, tooltip: tip("value2", second), listeners });
    return {
      theme: chartTheme,
      height: height ?? Math.max(160, data.length * 32 + (second ? 70 : 40)),
      data,
      series,
      axes: {
        x: { type: "category", position: "left", label: { color: viz.text, formatter: ({ value }: { value: string }) => clip(String(value)) }, line: { enabled: false } },
        y: { type: "number", position: "bottom", label: { color: viz.muted, formatter: ({ value }: { value: number }) => fmtBytes(value) }, gridLine: { style: [{ stroke: viz.grid }] }, line: { enabled: false } },
      },
      legend: { enabled: !!second, position: "bottom" },
    } as AgChartOptions;
  }, [data, height, onClick, first, second, chartTheme, viz]);
  return <AgCharts options={options} style={onClick ? { cursor: "pointer" } : undefined} />;
}

export interface MonthDatum { month: string; installed: number; updated: number }

/** Colunas agrupadas: programas instalados e atualizados por mês. */
export function MonthColumns({ data, height = 240 }: { data: MonthDatum[]; height?: number }) {
  const { chartTheme, viz } = useViz();
  const options = useMemo<AgChartOptions>(() => ({
    theme: chartTheme,
    height,
    data,
    series: [
      { type: "bar", xKey: "month", yKey: "installed", yName: "Instalados", fill: viz.series1, cornerRadius: 4 },
      { type: "bar", xKey: "month", yKey: "updated", yName: "Atualizados", fill: viz.series2, cornerRadius: 4 },
    ],
    axes: {
      x: { type: "category", position: "bottom", label: { color: viz.muted }, line: { enabled: false } },
      y: { type: "number", position: "left", label: { color: viz.muted, formatter: ({ value }: { value: number }) => (Number.isInteger(value) ? String(value) : "") }, gridLine: { style: [{ stroke: viz.grid }] }, line: { enabled: false } },
    },
    legend: { enabled: true, position: "bottom" },
  }) as AgChartOptions, [data, height, chartTheme, viz]);
  return <AgCharts options={options} />;
}
