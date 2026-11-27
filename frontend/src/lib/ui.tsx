import { createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";
import { App as AntApp, Button, Modal, Progress, Space, Spin, theme as antTheme, Typography } from "antd";
import { StopOutlined } from "@ant-design/icons";
import { colorSchemeDark, colorSchemeLight, themeQuartz, type Theme } from "ag-grid-community";
import type { AgChartTheme } from "ag-charts-community";
import { VIZ_DARK, VIZ_LIGHT, type VizPalette } from "./palette";
import { errMsg } from "./format";

export const FONT = "'Segoe UI Variable Text', 'Segoe UI', system-ui, -apple-system, sans-serif";
export const MONO = "'Cascadia Mono', Consolas, 'Courier New', monospace";

export type ThemeMode = "light" | "gray" | "dark";
interface ThemeCtx { mode: ThemeMode; dark: boolean; setMode: (m: ThemeMode) => void; viz: VizPalette; gridTheme: Theme; chartTheme: AgChartTheme }
const Ctx = createContext<ThemeCtx | null>(null);

/** Gera os temas do AG Grid e AG Charts a partir dos tokens do Ant Design. */
export function VizThemeProvider({ mode, setMode, children }: { mode: ThemeMode; setMode: (m: ThemeMode) => void; children: ReactNode }) {
  const { token } = antTheme.useToken();
  const dark = mode !== "light";
  const value = useMemo<ThemeCtx>(() => {
    const viz = dark ? VIZ_DARK : VIZ_LIGHT;
    const gridTheme = themeQuartz.withPart(dark ? colorSchemeDark : colorSchemeLight).withParams({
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
    });
    const chartTheme: AgChartTheme = {
      baseTheme: dark ? "ag-default-dark" : "ag-default",
      params: { fontFamily: FONT, fontSize: 12, backgroundColor: "transparent", foregroundColor: viz.text },
      overrides: {
        common: {
          background: { visible: false },
          padding: { top: 14, right: 16, bottom: 4, left: 12 },
          legend: { item: { label: { color: viz.muted } } },
        },
      },
    };
    return { mode, dark, setMode, viz, gridTheme, chartTheme };
  }, [mode, dark, setMode, token]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useViz() {
  const c = useContext(Ctx);
  if (!c) throw new Error("VizThemeProvider ausente");
  return c;
}

interface BusyState { title: string; body: ReactNode; percent?: number; onCancel?: () => void }

/** Notificações, confirmações e janela de "trabalhando…" no padrão do app. */
export function useUi() {
  const { message, modal } = AntApp.useApp();
  const toast = useCallback((msg: string, type: "ok" | "error" | "info" = "info") => {
    if (type === "ok") message.success(msg, 4.5);
    else if (type === "error") message.error(msg, 9);
    else message.info(msg, 4.5);
  }, [message]);
  const showError = useCallback((title: string, e: unknown) => {
    modal.error({ title, content: errMsg(e), okText: "Entendi", width: 520 });
  }, [modal]);
  const confirm = useCallback((o: { title: ReactNode; content: ReactNode; okText: string; danger?: boolean; width?: number; icon?: ReactNode; requireCheck?: ReactNode }) =>
    new Promise<boolean>((resolve) => {
      let checked = false;
      const inst = modal.confirm({
        title: o.title,
        icon: o.icon,
        width: o.width ?? 620,
        okText: o.okText,
        cancelText: "Cancelar",
        okButtonProps: { danger: o.danger, disabled: !!o.requireCheck },
        content: o.requireCheck ? (
          <>
            {o.content}
            <label style={{ display: "flex", gap: 8, marginTop: 12, cursor: "pointer" }}>
              <input type="checkbox" onChange={(e) => { checked = e.target.checked; inst.update({ okButtonProps: { danger: o.danger, disabled: !checked } }); }} />
              <span>{o.requireCheck}</span>
            </label>
          </>
        ) : o.content,
        onOk: () => resolve(true),
        onCancel: () => resolve(false),
      });
    }), [modal]);
  const info = useCallback((o: { title: ReactNode; content: ReactNode; width?: number; extra?: ReactNode }) =>
    new Promise<void>((resolve) => {
      modal.success({ title: o.title, content: o.content, width: o.width ?? 680, okText: "Fechar", footer: o.extra ? (_, { OkBtn }) => <Space>{o.extra}<OkBtn /></Space> : undefined, onOk: () => resolve(), onCancel: () => resolve() });
    }), [modal]);
  return { toast, showError, confirm, info, message, modal };
}

/** Janela modal de progresso com botão de cancelar opcional. */
export function useBusy() {
  const [st, setSt] = useState<BusyState | null>(null);
  const ref = useRef<BusyState | null>(null);
  const open = useCallback((title: string, body: ReactNode, onCancel?: () => void) => { ref.current = { title, body, onCancel }; setSt(ref.current); }, []);
  const update = useCallback((body: ReactNode, percent?: number) => { if (ref.current) { ref.current = { ...ref.current, body, percent }; setSt(ref.current); } }, []);
  const close = useCallback(() => { ref.current = null; setSt(null); }, []);
  const node = (
    <Modal open={!!st} title={st?.title} closable={false} mask={{ closable: false }} keyboard={false} centered width={540}
      footer={st?.onCancel ? <Button icon={<StopOutlined />} onClick={st.onCancel}>Cancelar</Button> : null}>
      <div style={{ display: "flex", gap: 16, alignItems: "flex-start", padding: "8px 0" }}>
        <Spin />
        <div style={{ flex: 1, minWidth: 0 }}>
          <Typography.Text>{st?.body}</Typography.Text>
          {st?.percent !== undefined && <Progress percent={Math.round(st.percent)} size="small" style={{ marginTop: 8 }} />}
        </div>
      </div>
    </Modal>
  );
  return { open, update, close, node };
}
