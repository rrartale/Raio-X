import { useMemo, useState } from "react";
import { AgGridReact, type AgGridReactProps } from "ag-grid-react";
import { AG_GRID_LOCALE_BR } from "@ag-grid-community/locale";
import {
  ClientSideRowModelApiModule, ClientSideRowModelModule, CellStyleModule, ColumnApiModule, ExternalFilterModule, LocaleModule, ModuleRegistry,
  RenderApiModule, RowApiModule, RowAutoHeightModule, RowSelectionModule, RowStyleModule, TextEditorModule, TooltipModule, ValidationModule,
  colorSchemeDark, colorSchemeLight, themeQuartz, type ColumnState, type GridApi,
} from "ag-grid-community";
import { Button, Checkbox, Popover, theme as antTheme, Tooltip } from "antd";
import { InsertRowRightOutlined, UndoOutlined } from "@ant-design/icons";
import { FONT, useViz } from "../lib/ui";

// Só os módulos usados (o pacote "AllCommunityModule" quase dobra o tamanho da interface).
// Registrados aqui, e não no main.tsx, para o AG Grid só carregar com as telas
// que têm tabela. Na prévia (npm run mock) o ValidationModule avisa no console
// se faltar algum.
ModuleRegistry.registerModules([
  ClientSideRowModelModule, ClientSideRowModelApiModule, RowSelectionModule, RowApiModule, RenderApiModule, ColumnApiModule,
  TooltipModule, CellStyleModule, RowStyleModule, RowAutoHeightModule, TextEditorModule, ExternalFilterModule, LocaleModule,
  ...(import.meta.env.MODE === "mock" ? [ValidationModule] : []),
]);

/** Tema das tabelas a partir dos tokens do Ant Design. */
function useGridTheme() {
  const { dark } = useViz();
  const { token } = antTheme.useToken();
  return useMemo(() => themeQuartz.withPart(dark ? colorSchemeDark : colorSchemeLight).withParams({
    fontFamily: FONT,
    fontSize: 13,
    backgroundColor: token.colorBgContainer,
    foregroundColor: token.colorText,
    headerBackgroundColor: token.colorFillQuaternary,
    headerFontWeight: 600,
    accentColor: token.colorPrimary,
    borderColor: token.colorBorderSecondary,
    rowHoverColor: token.colorFillTertiary,
    selectedRowBackgroundColor: token.colorPrimaryBg,
    wrapperBorderRadius: token.borderRadiusLG,
    rowHeight: 44,
    headerHeight: 40,
    spacing: 6,
  }), [dark, token]);
}

const colsKey = (k: string) => "raiox.cols." + k;

// Guarda ordem, largura e colunas visíveis (a ordenação não: cada visita
// começa pela ordenação padrão da tela).
function saveCols<T>(api: GridApi<T>, key: string) {
  const st = api.getColumnState().map(({ colId, width, hide, flex, pinned }) => ({ colId, width, hide, flex, pinned }));
  try { localStorage.setItem(colsKey(key), JSON.stringify(st)); } catch { /* sem espaço: ignora */ }
}

function loadCols(key: string): ColumnState[] | null {
  try {
    const v = JSON.parse(localStorage.getItem(colsKey(key)) || "null");
    return Array.isArray(v) ? v : null;
  } catch { return null; }
}

/** Tabela AG Grid com tema do app, textos em pt-BR e altura fixa (rolagem virtual).
 *  Com stateKey, lembra a ordem, a largura e as colunas escolhidas. */
export function Grid<T>({ height = 520, onApi, stateKey, ...props }: AgGridReactProps<T> & { height?: number | string; onApi?: (api: GridApi<T>) => void; stateKey?: string }) {
  const gridTheme = useGridTheme();
  return (
    <div style={{ height, width: "100%" }}>
      <AgGridReact<T>
        theme={gridTheme}
        localeText={AG_GRID_LOCALE_BR}
        suppressCellFocus
        enableCellTextSelection
        tooltipShowDelay={400}
        overlayNoRowsTemplate={'<span style="opacity:.7">Nenhum item corresponde aos filtros.</span>'}
        onGridReady={(e) => {
          if (stateKey) {
            const saved = loadCols(stateKey);
            if (saved) e.api.applyColumnState({ state: saved, applyOrder: true });
          }
          onApi?.(e.api);
        }}
        onColumnMoved={(e) => { if (stateKey && e.finished && e.source.startsWith("ui")) saveCols(e.api, stateKey); }}
        onColumnResized={(e) => { if (stateKey && e.finished && e.source.startsWith("ui")) saveCols(e.api, stateKey); }}
        {...props}
        defaultColDef={{ sortable: true, resizable: true, suppressHeaderMenuButton: true, ...props.defaultColDef }}
      />
    </div>
  );
}

/** Botão para escolher as colunas visíveis de uma Grid com stateKey. */
export function ColumnPicker<T>({ api, stateKey }: { api: () => GridApi<T> | null | undefined; stateKey: string }) {
  const [open, setOpen] = useState(false);
  const [, setTick] = useState(0);
  const a = open ? api() : null;
  const cols = (a?.getColumns() || []).filter((c) => c.getColDef().headerName);
  const visible = cols.filter((c) => c.isVisible()).length;
  const content = (
    <div style={{ display: "flex", flexDirection: "column", gap: 6, minWidth: 200 }}>
      {cols.map((c) => (
        <Checkbox key={c.getColId()} checked={c.isVisible()} disabled={c.isVisible() && visible <= 1}
          onChange={(e) => { a!.setColumnsVisible([c], e.target.checked); saveCols(a!, stateKey); setTick((t) => t + 1); }}>
          {c.getColDef().headerName}
        </Checkbox>
      ))}
      <Button size="small" type="link" icon={<UndoOutlined />} style={{ alignSelf: "flex-start", padding: 0, marginTop: 4 }}
        onClick={() => { a?.resetColumnState(); try { localStorage.removeItem(colsKey(stateKey)); } catch { /* ignora */ } setTick((t) => t + 1); }}>
        Restaurar colunas, ordem e larguras
      </Button>
    </div>
  );
  return (
    <Popover trigger="click" placement="bottomRight" open={open} onOpenChange={setOpen} title="Colunas" content={content}>
      <Tooltip title={open ? undefined : "Escolher colunas (arraste os títulos para mudar a ordem)"}>
        <Button icon={<InsertRowRightOutlined />}>Colunas</Button>
      </Tooltip>
    </Popover>
  );
}
