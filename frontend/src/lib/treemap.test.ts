import { describe, expect, it } from "vitest";
import type { TreeNode } from "../api";
import { LAYOUT, layoutTree, squarify, type Rect } from "./treemap";

const area = (r: Rect) => r.w * r.h;
const overlap = (a: Rect, b: Rect) =>
  Math.max(0, Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x)) * Math.max(0, Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y));
const inside = (r: Rect, box: Rect, eps = 1e-6) =>
  r.x >= box.x - eps && r.y >= box.y - eps && r.x + r.w <= box.x + box.w + eps && r.y + r.h <= box.y + box.h + eps;

const node = (name: string, size: number, children: TreeNode[] | null = null, kind = "dir"): TreeNode =>
  ({ name, path: "C:\\" + name, size, files: 1, kind, count: 0, denied: false, protected: "", children });

describe("squarify", () => {
  const box = { x: 10, y: 20, w: 600, h: 400 };
  const sizes = [500, 300, 120, 50, 20, 6, 3, 1];
  const rects = squarify(sizes, box);
  const total = sizes.reduce((a, b) => a + b, 0);

  it("dá a cada bloco a área proporcional ao tamanho", () => {
    rects.forEach((r, i) => expect(area(r)).toBeCloseTo((sizes[i] / total) * area(box), 4));
  });

  it("fica dentro da caixa, sem sobrepor e sem deixar buraco", () => {
    rects.forEach((r) => expect(inside(r, box)).toBe(true));
    for (let i = 0; i < rects.length; i++) for (let j = i + 1; j < rects.length; j++) expect(overlap(rects[i], rects[j])).toBeLessThan(1e-6);
    expect(rects.reduce((a, r) => a + area(r), 0)).toBeCloseTo(area(box), 4);
  });

  it("deixa os blocos grandes perto de quadrados", () => {
    // tamanhos iguais numa caixa quadrada viram uma grade regular
    const grid = squarify([1, 1, 1, 1], { x: 0, y: 0, w: 100, h: 100 });
    grid.forEach((r) => { expect(r.w).toBeCloseTo(50, 6); expect(r.h).toBeCloseTo(50, 6); });
    // e os três maiores do caso desigual não viram tiras
    rects.slice(0, 3).forEach((r) => expect(Math.max(r.w / r.h, r.h / r.w)).toBeLessThan(3));
  });

  it("aguenta entrada vazia, zeros e caixa sem área", () => {
    expect(squarify([], box)).toEqual([]);
    expect(squarify([0, 0], box).every((r) => area(r) === 0)).toBe(true);
    expect(squarify([5, 3], { x: 0, y: 0, w: 0, h: 100 }).every((r) => area(r) === 0)).toBe(true);
    const z = squarify([10, 0, 5], box);
    expect(area(z[1])).toBe(0);
    expect(area(z[0]) + area(z[2])).toBeCloseTo(area(box), 4);
  });
});

describe("layoutTree", () => {
  const root = node("raiz", 1000, [
    node("grande", 700, [node("a", 400), node("b", 200), node("soltos", 100, null, "files")]),
    node("media", 295, [node("c", 295)]),
    node("pequena", 4.9, [node("d", 4.9)]),
    node("vazia", 0),
    node("migalha", 0.01),
  ]);
  const boxes = layoutTree(root, 800, 500);
  const by = (name: string) => boxes.find((b) => b.node.name === name);

  it("abre a pasta que tem espaço e põe os filhos dentro dela, abaixo da faixa do nome", () => {
    const g = by("grande")!;
    expect(g.open).toBe(true);
    expect(g.depth).toBe(1);
    for (const n of ["a", "b", "soltos"]) {
      const c = by(n)!;
      expect(c.depth).toBe(2);
      expect(c.id.startsWith(g.id + ".")).toBe(true);
      expect(inside(c, { x: g.x + LAYOUT.pad, y: g.y + LAYOUT.header, w: g.w - 2 * LAYOUT.pad, h: g.h - LAYOUT.header - LAYOUT.pad })).toBe(true);
    }
    expect(boxes.indexOf(g)).toBeLessThan(boxes.indexOf(by("a")!));
  });

  it("informa a fatia de cada bloco dentro do pai", () => {
    expect(by("grande")!.share).toBeCloseTo(0.7, 6);
    expect(by("a")!.share).toBeCloseTo(400 / 700, 6);
  });

  it("não abre pasta estreita demais e não desenha o que não dá para ver", () => {
    const p = by("pequena")!;
    expect(p.open).toBe(false);
    expect(by("d")).toBeUndefined();
    expect(by("vazia")).toBeUndefined();
    expect(by("migalha")).toBeUndefined();
  });

  it("devolve vazio sem área ou sem filhos", () => {
    expect(layoutTree(root, 0, 500)).toEqual([]);
    expect(layoutTree(node("folha", 10), 800, 500)).toEqual([]);
  });
});
