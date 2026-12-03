import { type ReactNode, useEffect, useState } from "react";
import { Button, Card, Empty, Flex, Input, Space, Statistic, Tooltip, Typography } from "antd";
import { CopyOutlined, ExportOutlined, FolderOpenOutlined, KeyOutlined, PlayCircleOutlined } from "@ant-design/icons";
import { api } from "../api";
import { useUi, MONO } from "../lib/ui";
import { errMsg } from "../lib/format";

const { Text } = Typography;

/** Cartão com título, subtítulo e ações à direita. */
export function Section({ title, sub, extra, children, style }: { title?: ReactNode; sub?: ReactNode; extra?: ReactNode; children?: ReactNode; style?: React.CSSProperties }) {
  return (
    <Card style={{ marginBottom: 16, ...style }}
      title={title ? (
        <div style={{ padding: "12px 0", whiteSpace: "normal" }}>
          <div style={{ fontSize: 16, fontWeight: 600 }}>{title}</div>
          {sub && <Text type="secondary" style={{ fontSize: 13, fontWeight: 400 }}>{sub}</Text>}
        </div>
      ) : undefined}
      extra={extra}>
      {children}
    </Card>
  );
}

/** tone: o bloco pede atenção (warn), indica problema (danger) ou confirma que está tudo certo (ok). */
export interface KpiItem { label: ReactNode; value: ReactNode; sub?: ReactNode; big?: boolean; icon?: ReactNode; tone?: "warn" | "danger" | "ok" }

/** Indicadores em blocos: número em destaque, rótulo e, se houver, ícone na
 *  cor do grupo da tela. Só o bloco com `tone` fica colorido. `card` = linha
 *  de resumo da tela (com espaço embaixo); sem ele, fica dentro de um cartão. */
export function Kpis({ items, card = true }: { items: KpiItem[]; card?: boolean }) {
  return (
    <div className={"kpi-grid" + (card ? " page" : "")}>
      {items.map((k, i) => (
        <div key={i} className={"kpi-block" + (k.big ? " big" : "") + (k.tone ? " " + k.tone : "")}>
          {k.icon && <span className="kpi-ico">{k.icon}</span>}
          <div style={{ minWidth: 0, flex: 1 }}>
            <div className="kpi-label">{k.label}</div>
            <div className={k.big ? "kpi-value big" : "kpi-value"}>{k.value}</div>
            {k.sub && <Text type="secondary" style={{ fontSize: 12 }}>{k.sub}</Text>}
          </div>
        </div>
      ))}
    </div>
  );
}

export function EmptyState({ text, icon }: { text: ReactNode; icon?: ReactNode }) {
  return <Empty image={icon ?? Empty.PRESENTED_IMAGE_SIMPLE} description={<Text type="secondary">{text}</Text>} style={{ padding: "28px 0" }} />;
}

export function Mono({ children }: { children: ReactNode }) {
  return <span className="mono">{children}</span>;
}

/** Copiar caminho + abrir no Explorador. */
export function PathActions({ path, kind = "dir" }: { path: string; kind?: "dir" | "file" | "reg" | "copy" }) {
  const { toast } = useUi();
  const run = (f: () => Promise<unknown>) => f().catch((e) => toast(errMsg(e), "error"));
  return (
    <Space size={2}>
      <Tooltip title={kind === "reg" ? "Copiar caminho da chave" : kind === "copy" ? "Copiar caminho da pasta" : "Copiar caminho"}>
        <Button type="text" size="small" aria-label={kind === "reg" ? "Copiar caminho da chave" : kind === "copy" ? "Copiar caminho da pasta" : "Copiar caminho"} icon={<CopyOutlined />} onClick={() => run(async () => { await api.CopyText(path); toast("Caminho copiado: " + path, "ok"); })} />
      </Tooltip>
      {kind === "reg" && (
        <Tooltip title="Abrir no Editor do Registro (ele pede administrador; só abre, não altera)">
          <Button type="text" size="small" aria-label="Abrir no Editor do Registro" icon={<KeyOutlined />} onClick={() => run(() => api.OpenRegistryKey(path))} />
        </Tooltip>
      )}
      {kind !== "reg" && kind !== "copy" && (
        <Tooltip title={kind === "file" ? "Abrir local no Explorador" : "Abrir no Explorador"}>
          <Button type="text" size="small" aria-label={kind === "file" ? "Abrir local no Explorador" : "Abrir no Explorador"} icon={<ExportOutlined />} onClick={() => run(() => (kind === "file" ? api.RevealInExplorer(path) : api.OpenFolder(path)))} />
        </Tooltip>
      )}
    </Space>
  );
}

/** Campo de caminho + seletor do Windows + botão de ação. */
export function PathPicker({ value, onChange, placeholder, actionLabel, onAction, extra, disabled }: {
  value: string; onChange: (v: string) => void; placeholder: string; actionLabel: string; onAction: (v: string) => void; extra?: ReactNode; disabled?: boolean;
}) {
  const { toast } = useUi();
  const [local, setLocal] = useState(value);
  useEffect(() => setLocal(value), [value]);
  const set = (v: string) => { setLocal(v); onChange(v); };
  return (
    <Flex gap={8} wrap>
      <Input size="large" style={{ flex: "1 1 360px", fontFamily: MONO, fontSize: 13 }} value={local} placeholder={placeholder} spellCheck={false}
        onChange={(e) => set(e.target.value)} onPressEnter={() => onAction(local)} allowClear />
      <Button size="large" icon={<FolderOpenOutlined />} onClick={async () => {
        try { const r = await api.PickFolder("Escolha uma pasta"); if (r) set(r); } catch (e) { toast(errMsg(e), "error"); }
      }}>Escolher pasta…</Button>
      <Button size="large" type="primary" icon={<PlayCircleOutlined />} disabled={disabled} onClick={() => onAction(local)}>{actionLabel}</Button>
      {extra}
    </Flex>
  );
}

/** Barra de ação fixa no rodapé da área de conteúdo. */
export function ActionBar({ children, note }: { children: ReactNode; note: ReactNode }) {
  return (
    <div className="actionbar">
      <div className="actionbar-note">{note}</div>
      {children}
    </div>
  );
}

/** Rótulo pequeno com ícone (selos de estado sempre levam ícone + texto). */
export { Text };
export { Statistic };
