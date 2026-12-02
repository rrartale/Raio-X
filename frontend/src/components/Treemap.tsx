import { memo, useEffect, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import { LockOutlined } from "@ant-design/icons";
import type { TreeNode } from "../api";
import { fmtBytes, fmtPct, plural } from "../lib/format";
import { layoutTree, type Box } from "../lib/treemap";
import { useViz } from "../lib/ui";
import "./treemap.css";

const GAP = 1; // cada bloco recua 1 px de cada lado: 2 px de respiro entre vizinhos

const canOpen = (n: TreeNode) => n.kind === "dir" && !!n.path;

function title(n: TreeNode): string {
  if (n.kind === "files") return "Arquivos soltos";
  if (n.kind === "other") return n.count > 0 ? plural(n.count, "pasta pequena", "pastas pequenas") : "Arquivos pequenos";
  return n.name;
}

function describe(b: Box): string {
  const n = b.node;
  return `${n.kind === "dir" ? "Pasta " : ""}${title(n)}, ${fmtBytes(n.size)}, ${fmtPct(b.share * 100)} da pasta que a contém${n.protected ? ", pasta crítica do Windows (protegida)" : ""}`;
}

/** Os blocos. Separado e memorizado: mexer o mouse só redesenha a etiqueta. */
const Boxes = memo(function Boxes({ boxes }: { boxes: Box[] }) {
  return (
    <>
      {boxes.map((b, i) => {
        const n = b.node;
        const w = b.w - 2 * GAP, h = b.h - 2 * GAP;
        const style: CSSProperties = { left: b.x + GAP, top: b.y + GAP, width: w, height: h };
        const cls = `tm-box tm-${n.kind} ${b.open ? "tm-open" : "tm-leaf"}${n.denied ? " tm-denied" : ""}${canOpen(n) ? " tm-click" : ""}`;
        // só o primeiro nível entra na ordem do Tab; o resto é alcançado entrando na pasta
        const focus = b.depth === 1 && canOpen(n) ? { tabIndex: 0, role: "button", "aria-label": describe(b) + ". Enter abre a pasta." } : {};
        let label: ReactNode = null;
        if (b.open) {
          label = w >= 60 && <div className="tm-head"><span className="tm-name">{n.protected && <LockOutlined />} {title(n)}</span>{w >= 150 && <span className="tm-size">{fmtBytes(n.size)}</span>}</div>;
        } else if (w >= 54 && h >= 20) {
          label = (
            <div className="tm-label">
              <div className="tm-name">{(n.denied || n.protected) && <LockOutlined />} {title(n)}</div>
              {h >= 36 && <div className="tm-size">{fmtBytes(n.size)}</div>}
            </div>
          );
        }
        return <div key={b.id} data-i={i} className={cls} style={style} {...focus}>{label}</div>;
      })}
    </>
  );
});

interface Hover { box: Box; x: number; y: number }

/**
 * Mapa visual: cada bloco é uma pasta e a área é o espaço que ela ocupa.
 * Pastas grandes aparecem abertas, com as de dentro. Clicar numa pasta chama
 * `onOpen` com o caminho dela.
 */
export function Treemap({ root, height = 520, onOpen }: { root: TreeNode; height?: number; onOpen: (path: string) => void }) {
  const { viz } = useViz();
  const wrap = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  const [hover, setHover] = useState<Hover | null>(null);

  useEffect(() => {
    const el = wrap.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setWidth(Math.floor(el.clientWidth)));
    ro.observe(el);
    setWidth(Math.floor(el.clientWidth));
    return () => ro.disconnect();
  }, []);

  const boxes = useMemo(() => layoutTree(root, width, height), [root, width, height]);
  useEffect(() => setHover(null), [boxes]);

  const boxAt = (t: EventTarget | null): Box | null => {
    const el = (t as HTMLElement | null)?.closest?.("[data-i]") as HTMLElement | null;
    return el ? boxes[Number(el.dataset.i)] ?? null : null;
  };
  const onMove = (e: PointerEvent<HTMLDivElement>) => {
    const box = boxAt(e.target);
    if (!box) { setHover(null); return; }
    const r = e.currentTarget.getBoundingClientRect();
    setHover({ box, x: e.clientX - r.left, y: e.clientY - r.top });
  };
  const open = (b: Box | null) => { if (b && canOpen(b.node)) onOpen(b.node.path); };
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault();
    open(boxAt(e.target));
  };

  const colors = { "--tm-dir": viz.series1, "--tm-files": viz.series2, "--tm-other": viz.neutral } as CSSProperties;
  const kinds = new Set(boxes.map((b) => b.node.kind));
  const n = hover?.box.node;
  // a etiqueta fica do lado do ponteiro que tem espaço
  const tipStyle: CSSProperties | undefined = !hover ? undefined : {
    ...(hover.x > width / 2 ? { right: width - hover.x + 14 } : { left: hover.x + 14 }),
    ...(hover.y > height / 2 ? { bottom: height - hover.y + 14 } : { top: hover.y + 14 }),
  };

  return (
    <div>
      <div ref={wrap} className="tm" style={{ ...colors, height }} onPointerMove={onMove} onPointerLeave={() => setHover(null)}
        onClick={(e) => open(boxAt(e.target))} onKeyDown={onKey}
        role="group" aria-label="Mapa do espaço ocupado: cada bloco é uma pasta e a área é o tamanho dela">
        <Boxes boxes={boxes} />
        {hover && n && (
          <div className="tm-tip" style={tipStyle} role="presentation">
            <div className="tm-tip-value">{fmtBytes(n.size)}</div>
            <div className="tm-tip-name">{title(n)}</div>
            <div className="tm-tip-path mono">{n.path}</div>
            <div className="tm-tip-sub">
              {fmtPct(hover.box.share * 100)} {hover.box.depth === 1 ? "desta pasta" : "da pasta que a contém"} · {plural(n.files, "arquivo", "arquivos")}
              {n.denied && " · sem permissão de leitura"}
            </div>
            {n.protected && <div className="tm-tip-sub"><LockOutlined /> Pasta crítica do Windows ({n.protected}): o Raio-X nunca apaga nada aqui.</div>}
            {n.kind === "files" && <div className="tm-tip-sub">Arquivos que estão direto nesta pasta, fora de subpastas.</div>}
            {n.kind === "other" && <div className="tm-tip-sub">Itens pequenos demais para ter um bloco cada um.</div>}
            {canOpen(n) && <div className="tm-tip-hint">Clique para entrar nesta pasta</div>}
          </div>
        )}
      </div>
      <div className="tm-legend" style={colors}>
        <span><i className="tm-key tm-dir" /> Pasta</span>
        {kinds.has("files") && <span><i className="tm-key tm-files" /> Arquivos soltos (fora de subpastas)</span>}
        {kinds.has("other") && <span><i className="tm-key tm-other" /> Itens pequenos somados</span>}
      </div>
    </div>
  );
}
