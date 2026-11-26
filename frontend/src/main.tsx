import { StrictMode, useCallback, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { App as AntApp, ConfigProvider, theme } from "antd";
import ptBR from "antd/locale/pt_BR";
import dayjs from "dayjs";
import "dayjs/locale/pt-br";
import { AllCommunityModule as GridModules, ModuleRegistry as GridRegistry } from "ag-grid-community";
import { AllCommunityModule as ChartModules, ModuleRegistry as ChartRegistry } from "ag-charts-community";
import { Shell } from "./Shell";
import { FONT, VizThemeProvider } from "./lib/ui";
import "./styles.css";

GridRegistry.registerModules([GridModules]);
ChartRegistry.registerModules([ChartModules]);
dayjs.locale("pt-br");

function initialDark(): boolean {
  const saved = localStorage.getItem("raiox.theme");
  if (saved === "dark" || saved === "light") return saved === "dark";
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
}

function Root() {
  const [dark, setDarkState] = useState(initialDark);
  const setDark = useCallback((v: boolean) => { setDarkState(v); localStorage.setItem("raiox.theme", v ? "dark" : "light"); }, []);
  useEffect(() => { document.documentElement.dataset.theme = dark ? "dark" : "light"; }, [dark]);
  return (
    <ConfigProvider
      locale={ptBR}
      theme={{
        algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
          colorPrimary: dark ? "#3987e5" : "#2a78d6",
          colorBgLayout: dark ? "#121316" : "#f4f5f8",
          colorBgContainer: dark ? "#1b1c20" : "#ffffff",
          fontFamily: FONT,
          borderRadius: 8,
          borderRadiusLG: 12,
        },
        components: {
          Layout: { siderBg: dark ? "#16171b" : "#ffffff", headerBg: "transparent" },
          Menu: { itemBorderRadius: 8, itemHeight: 42, itemMarginInline: 10 },
          Card: { headerFontSize: 16 },
        },
      }}>
      <AntApp>
        <VizThemeProvider dark={dark} setDark={setDark}>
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
