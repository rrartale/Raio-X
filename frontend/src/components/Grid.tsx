import { AgGridReact, type AgGridReactProps } from "ag-grid-react";
import { AG_GRID_LOCALE_BR } from "@ag-grid-community/locale";
import type { GridApi } from "ag-grid-community";
import { useViz } from "../lib/ui";

/** Tabela AG Grid com tema do app, textos em pt-BR e altura fixa (rolagem virtual). */
export function Grid<T>({ height = 520, onApi, ...props }: AgGridReactProps<T> & { height?: number | string; onApi?: (api: GridApi<T>) => void }) {
  const { gridTheme } = useViz();
  return (
    <div style={{ height, width: "100%" }}>
      <AgGridReact<T>
        theme={gridTheme}
        localeText={AG_GRID_LOCALE_BR}
        suppressCellFocus
        enableCellTextSelection
        tooltipShowDelay={400}
        overlayNoRowsTemplate={'<span style="opacity:.7">Nenhum item corresponde aos filtros.</span>'}
        onGridReady={(e) => onApi?.(e.api)}
        {...props}
        defaultColDef={{ sortable: true, resizable: true, suppressHeaderMenuButton: true, ...props.defaultColDef }}
      />
    </div>
  );
}
