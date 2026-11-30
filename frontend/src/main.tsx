import { StrictMode, useCallback, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { App as AntApp, ConfigProvider, theme } from "antd";
import ptBR from "antd/locale/pt_BR";
import dayjs from "dayjs";
import "dayjs/locale/pt-br";
import { Shell } from "./Shell";
import { FONT, VizThemeProvider, type ThemeMode } from "./lib/ui";
import "./styles.css";

// Os módulos do AG Grid e do AG Charts são registrados em components/Grid.tsx
// e components/Charts.tsx: só carregam com as telas que os usam.
dayjs.locale("pt-br");

// Três temas: claro, cinza (escuro suave, como o Windows clássico) e escuro.
const SURFACES: Record<ThemeMode, { layout: string; container: string; sider: string; primary: string }> = {
  light: { layout: "#f4f5f8", container: "#ffffff", sider: "#ffffff", primary: "#2a78d6" },
  gray: { layout: "#2b2c30", container: "#36373c", sider: "#303135", primary: "#4a93ea" },
  dark: { layout: "#121316", container: "#1b1c20", sider: "#16171b", primary: "#3987e5" },
};

function initialMode(): ThemeMode {
  const saved = localStorage.getItem("raiox.theme");
  if (saved === "dark" || saved === "light" || saved === "gray") return saved;
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function Root() {
  const [mode, setModeState] = useState(initialMode);
  const setMode = useCallback((m: ThemeMode) => { setModeState(m); localStorage.setItem("raiox.theme", m); }, []);
  useEffect(() => { document.documentElement.dataset.theme = mode; }, [mode]);
  const dark = mode !== "light";
  const c = SURFACES[mode];
  return (
    <ConfigProvider
      locale={ptBR}
      theme={{
        algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
          colorPrimary: c.primary,
          colorBgLayout: c.layout,
          colorBgContainer: c.container,
          ...(mode === "gray" ? { colorBgElevated: "#3d3e44" } : {}),
          fontFamily: FONT,
          borderRadius: 8,
          borderRadiusLG: 12,
        },
        components: {
          Layout: { siderBg: c.sider, headerBg: "transparent" },
          Menu: { itemBorderRadius: 8, itemHeight: 42, itemMarginInline: 10 },
          Card: { headerFontSize: 16 },
        },
      }}>
      <AntApp>
        <VizThemeProvider mode={mode} setMode={setMode}>
          <Shell />
        </VizThemeProvider>
      </AntApp>
    </ConfigProvider>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
