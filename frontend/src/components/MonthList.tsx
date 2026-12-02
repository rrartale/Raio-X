import { useState } from "react";
import { plural } from "../lib/format";
import type { MonthApps } from "../lib/months";
import "./monthlist.css";

const SHOWN = 6; // nomes à vista por linha, antes do "e mais N"

function Names({ label, names, open, onPick }: { label: string; names: string[]; open: boolean; onPick: (name: string) => void }) {
  if (!names.length) return null;
  const shown = open ? names : names.slice(0, SHOWN);
  const rest = names.length - shown.length;
  return (
    <div className="ml-names">
      <span className="ml-kind">{label}</span>{" "}
      {shown.map((n, i) => (
        <span key={n + i}>
          <a title={"Achar “" + n + "” na lista de programas"} onClick={() => onPick(n)}>{n}</a>{i < shown.length - 1 ? ", " : ""}
        </span>
      ))}
      {rest > 0 && <span className="ml-rest"> e mais {rest}</span>}
    </div>
  );
}

/**
 * O que entrou e o que foi atualizado em cada mês, com os nomes. Clicar num
 * nome chama `onPick`, para a tela achar o programa na lista.
 */
export function MonthList({ months, onPick }: { months: MonthApps[]; onPick: (name: string) => void }) {
  const [open, setOpen] = useState<Set<string>>(() => new Set());
  const toggle = (key: string) => setOpen((s) => { const n = new Set(s); if (n.has(key)) n.delete(key); else n.add(key); return n; });
  return (
    <div className="ml">
      {months.map((m) => {
        const empty = !m.installed.length && !m.updated.length;
        const more = m.installed.length > SHOWN || m.updated.length > SHOWN;
        const isOpen = open.has(m.key);
        return (
          <div key={m.key} className={"ml-row" + (empty ? " ml-empty" : "")}>
            <div className="ml-month">{m.label}</div>
            <div className="ml-body">
              <div className="ml-count">
                {empty ? "Nada instalado nem atualizado" : (
                  <>
                    <span className={m.installed.length ? "ml-new" : undefined}>{plural(m.installed.length, "novo", "novos")}</span> · {plural(m.updated.length, "atualizado", "atualizados")}
                    {more && <a className="ml-toggle" onClick={() => toggle(m.key)}>{isOpen ? "mostrar menos" : "ver todos"}</a>}
                  </>
                )}
              </div>
              <Names label="Novos:" names={m.installed} open={isOpen} onPick={onPick} />
              <Names label="Atualizados:" names={m.updated} open={isOpen} onPick={onPick} />
            </div>
          </div>
        );
      })}
    </div>
  );
}
