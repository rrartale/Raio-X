import { Button, Drawer, Tooltip, Typography } from "antd";
import { BulbOutlined, OrderedListOutlined, QuestionCircleOutlined, ReadOutlined, SafetyCertificateOutlined } from "@ant-design/icons";
import { useState, type ReactNode } from "react";
import { HELP } from "../lib/help";
import type { ViewKey } from "../Shell";
import "./help.css";

const { Paragraph, Title } = Typography;

function Block({ icon, title, children }: { icon: ReactNode; title: string; children: ReactNode }) {
  return (
    <section className="help-block">
      <Title level={5} className="help-title">{icon} {title}</Title>
      {children}
    </section>
  );
}

/** Botão "Ajuda" (também aberto pelo F1) com o painel da tela. */
export function HelpButton({ view, title }: { view: ViewKey; title: string }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Tooltip title="Como esta tela funciona (F1)">
        <Button icon={<QuestionCircleOutlined />} data-hotkey="help" onClick={() => setOpen(true)}>Ajuda</Button>
      </Tooltip>
      <HelpDrawer view={view} title={title} open={open} onClose={() => setOpen(false)} />
    </>
  );
}

/** Painel lateral com a ajuda detalhada de uma tela. */
export function HelpDrawer({ view, title, open, onClose }: { view: ViewKey; title: string; open: boolean; onClose: () => void }) {
  const h = HELP[view];
  return (
    <Drawer open={open} onClose={onClose} size={520} title={"Ajuda — " + title} className="help-drawer" destroyOnHidden>
      <Paragraph className="help-intro">{h.intro}</Paragraph>

      <Block icon={<OrderedListOutlined />} title="Como usar">
        <ol className="help-list">{h.steps.map((s, i) => <li key={i}>{s}</li>)}</ol>
      </Block>

      {h.terms && h.terms.length > 0 && (
        <Block icon={<ReadOutlined />} title="O que significa cada coisa">
          <dl className="help-terms">
            {h.terms.map(([t, d]) => (
              <div key={t}><dt>{t}</dt><dd>{d}</dd></div>
            ))}
          </dl>
        </Block>
      )}

      <Block icon={<SafetyCertificateOutlined />} title="Segurança: o que muda no seu computador">
        <ul className="help-list">{h.safety.map((s, i) => <li key={i}>{s}</li>)}</ul>
      </Block>

      {h.tips && h.tips.length > 0 && (
        <Block icon={<BulbOutlined />} title="Dicas">
          <ul className="help-list">{h.tips.map((s, i) => <li key={i}>{s}</li>)}</ul>
        </Block>
      )}

      <Paragraph type="secondary" className="small" style={{ marginTop: 24 }}>Atalho: F1 abre esta ajuda em qualquer tela.</Paragraph>
    </Drawer>
  );
}
