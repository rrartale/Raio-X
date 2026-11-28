import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Empty, Flex, Progress, Table, Tag, Typography } from "antd";
import { HistoryOutlined, InfoCircleOutlined, ReloadOutlined, SafetyCertificateOutlined, SettingOutlined } from "@ant-design/icons";
import { api, type RestorePoint, type RestoreSpace, type RestoreStatus } from "../api";
import { Section } from "../components/common";
import { fmtBytes, fmtDate, fmtPct, pct, plural, relDays } from "../lib/format";
import { useBusy, useUi } from "../lib/ui";

const { Text } = Typography;

/** Pontos de restauração: quanto ocupam e onde diminuir o limite. Só mede. */
export function RestorePointsSection() {
  const { showError, toast } = useUi();
  const busy = useBusy();
  const [space, setSpace] = useState<RestoreSpace | null>(null);
  const [status, setStatus] = useState<RestoreStatus | null>(null);

  useEffect(() => {
    api.GetRestoreSpace().then((r) => setSpace(r ?? null)).catch(() => {});
    api.GetRestoreStatus().then(setStatus).catch(() => {});
  }, []);

  const measure = useCallback(async () => {
    busy.open("Aguardando a permissão do Windows", "Aceite o aviso do Windows para medir os pontos de restauração (só leitura)…");
    try {
      const r = await api.MeasureRestoreSpace();
      setSpace(r);
      toast("Pontos de restauração medidos: " + fmtBytes(r.used) + ".", "ok");
    } catch (e) { showError("Não foi possível medir", e); } finally { busy.close(); }
  }, [busy, showError, toast]);

  const openProtection = () => api.RunWindowsTool("protection").catch((e) => showError("Não foi possível abrir a Proteção do Sistema", e));

  const volumes = space?.volumes || [];
  const points = space?.points || [];
  return (
    <Section title="Pontos de restauração"
      sub="Cópias que o Windows guarda para voltar o sistema a um momento anterior. Não são lixo: o Raio-X só mede e mostra onde diminuir o espaço reservado para eles."
      extra={<Flex gap={8} wrap>
        <Button size="small" icon={space ? <ReloadOutlined /> : <SafetyCertificateOutlined />} onClick={measure}>{space ? "Medir de novo" : "Medir (pede administrador)"}</Button>
        <Button size="small" icon={<SettingOutlined />} onClick={openProtection}>Abrir Proteção do Sistema</Button>
      </Flex>}>
      {status && <div className="small" style={{ marginBottom: 12 }}>Proteção do Sistema: {status.enabled ? <Tag color="success">ligada</Tag> : <Tag>desligada</Tag>}</div>}

      {!space ? (
        <Alert type="info" showIcon icon={<InfoCircleOutlined />}
          title="O Windows só mostra esse espaço para administradores"
          description="Clique em Medir: o Windows mostra o aviso de permissão e o Raio-X só lê os números (nada é apagado). O resultado fica guardado, então não precisa pedir de novo toda vez." />
      ) : (
        <>
          {space.note && <Alert type="warning" showIcon style={{ marginBottom: 12 }} title={space.note} />}
          {volumes.length === 0 ? (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="Nenhuma unidade tem espaço reservado para pontos de restauração." />
          ) : (
            <div className="consumer-grid">
              {volumes.map((v) => {
                const limit = v.max < 0 ? "sem limite" : fmtBytes(v.max) + (v.capacity > 0 ? " (" + fmtPct(pct(v.max, v.capacity), 0) + " da unidade)" : "");
                return (
                  <div key={v.volume} className="consumer">
                    <Flex justify="space-between" gap={8} align="baseline" wrap>
                      <b><HistoryOutlined /> {v.volume}{v.label && <span className="muted"> · {v.label}</span>}</b>
                      <span className="kpi-value" style={{ fontSize: 20 }}>{fmtBytes(v.used)}</span>
                    </Flex>
                    {v.max > 0 && <Progress percent={Math.min(100, Math.round(pct(v.used, v.max)))} size="small" showInfo={false} />}
                    <div className="small">Ocupado pelas cópias · limite: <b>{limit}</b></div>
                    <div className="small muted">{plural(v.copies, "cópia de sombra", "cópias de sombra")}{v.allocated > v.used && " · " + fmtBytes(v.allocated) + " reservados"}</div>
                  </div>
                );
              })}
            </div>
          )}

          <Typography.Title level={5} style={{ marginTop: 16 }}>{points.length ? plural(points.length, "ponto de restauração", "pontos de restauração") : "Nenhum ponto de restauração"}</Typography.Title>
          {points.length > 0 && (
            <Table<RestorePoint> size="small" rowKey="seq" pagination={points.length > 8 ? { pageSize: 8, size: "small" } : false} dataSource={points}
              columns={[
                { title: "Criado", dataIndex: "created", width: 240, render: (ms: number) => ms ? <span>{fmtDate(ms, true)} <span className="muted">· {relDays(ms)}</span></span> : "—" },
                { title: "Descrição", dataIndex: "description" },
                { title: "Tipo", dataIndex: "kind", width: 200, render: (k: string) => <Tag>{k}</Tag> },
              ]} />
          )}

          <Alert type="info" showIcon style={{ marginTop: 12 }} title="Como liberar espaço"
            description={<>Em <b>Proteção do Sistema</b>, escolha a unidade, clique em <b>Configurar</b> e diminua o <b>Uso máximo</b>. O Windows apaga os pontos mais antigos até caber no novo limite. O botão <b>Excluir</b> de lá apaga todos os pontos: use só se não precisar mais voltar o sistema.</>} />
          <Text type="secondary" className="small" style={{ display: "block", marginTop: 8 }}>Medido em {fmtDate(space.measured, true)}.</Text>
        </>
      )}
      {busy.node}
    </Section>
  );
}
