// Cálculo do mapa visual do disco: divide um retângulo em blocos com área
// proporcional ao tamanho de cada pasta, o mais perto possível de quadrados
// (algoritmo "squarified treemap", de Bruls, Huizing e van Wijk).
import type { TreeNode } from "../api";

export interface Rect { x: number; y: number; w: number; h: number }

/**
 * Divide `box` em um retângulo por tamanho, na mesma ordem. Espera os tamanhos
 * do maior para o menor. Tamanho zero ou negativo recebe retângulo vazio.
 */
export function squarify(sizes: number[], box: Rect): Rect[] {
  const out: Rect[] = sizes.map(() => ({ x: box.x, y: box.y, w: 0, h: 0 }));
  const total = sizes.reduce((a, b) => a + (b > 0 ? b : 0), 0);
  if (!(total > 0) || !(box.w > 0) || !(box.h > 0)) return out;
  const scale = (box.w * box.h) / total;
  let { x, y, w, h } = box;
  let i = 0;
  while (i < sizes.length) {
    if (!(sizes[i] > 0)) { i++; continue; }
    const short = Math.min(w, h);
    if (!(short > 1e-9)) break;
    // junta blocos na fileira enquanto eles ficam mais quadrados
    let sum = 0, min = Infinity, max = 0, best = Infinity, j = i;
    while (j < sizes.length && sizes[j] > 0) {
      const a = sizes[j] * scale;
      const s = sum + a, mn = Math.min(min, a), mx = Math.max(max, a);
      const worst = Math.max((short * short * mx) / (s * s), (s * s) / (short * short * mn));
      if (j > i && worst > best) break;
      sum = s; min = mn; max = mx; best = worst; j++;
    }
    const thick = sum / short;
    let off = 0;
    for (let k = i; k < j; k++) {
      const len = (sizes[k] * scale) / thick;
      out[k] = w >= h ? { x, y: y + off, w: thick, h: len } : { x: x + off, y, w: len, h: thick };
      off += len;
    }
    if (w >= h) { x += thick; w -= thick; } else { y += thick; h -= thick; }
    i = j;
  }
  return out;
}

export interface Box extends Rect {
  id: string;
  node: TreeNode;
  depth: number;
  /** Pasta desenhada aberta: faixa com o nome em cima e os blocos de dentro. */
  open: boolean;
  /** Fatia do pai imediato (0 a 1). */
  share: number;
}

export interface LayoutOpts {
  /** Altura da faixa com o nome de uma pasta aberta. */
  header: number;
  /** Margem interna de uma pasta aberta. */
  pad: number;
  /** Tamanho mínimo para uma pasta ser desenhada aberta. */
  openW: number;
  openH: number;
  /** Blocos menores que isto em algum lado não são desenhados. */
  minSide: number;
}

export const LAYOUT: LayoutOpts = { header: 20, pad: 3, openW: 90, openH: 60, minSide: 4 };

/**
 * Posiciona os blocos da árvore num retângulo de w × h. Devolve uma lista
 * plana, com a pasta sempre antes dos blocos de dentro dela.
 */
export function layoutTree(root: TreeNode, w: number, h: number, o: LayoutOpts = LAYOUT): Box[] {
  const out: Box[] = [];
  const place = (parent: TreeNode, area: Rect, depth: number, prefix: string) => {
    const kids = (parent.children || []).filter((n) => n.size > 0);
    const rects = squarify(kids.map((n) => n.size), area);
    kids.forEach((n, i) => {
      const r = rects[i];
      if (r.w < o.minSide || r.h < o.minSide) return;
      const id = prefix + i;
      const open = n.kind === "dir" && (n.children || []).length > 0 && r.w >= o.openW && r.h >= o.openH;
      out.push({ ...r, id, node: n, depth, open, share: parent.size > 0 ? n.size / parent.size : 0 });
      if (open) place(n, { x: r.x + o.pad, y: r.y + o.header, w: r.w - 2 * o.pad, h: r.h - o.header - o.pad }, depth + 1, id + ".");
    });
  };
  if (w > 0 && h > 0) place(root, { x: 0, y: 0, w, h }, 1, "");
  return out;
}
