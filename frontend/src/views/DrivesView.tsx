import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Card, Col, Flex, Progress, Row, Skeleton, Tag, Tooltip, Typography } from "antd";
import { ApiOutlined, CloudServerOutlined, ExportOutlined, HddOutlined, ReloadOutlined, SearchOutlined, UsbOutlined, WarningOutlined } from "@ant-design/icons";
import { api, type Drive } from "../api";
import { PageHeader, useNav } from "../Shell";
import { PathPicker, Section } from "../components/common";
import { STATUS } from "../lib/palette";
import { errMsg, fmtBytes } from "../lib/format";
import { useUi } from "../lib/ui";

function driveIcon(d: Drive) {
  if (d.kind === "Unidade de rede") return <CloudServerOutlined />;
  if (d.kind === "Unidade removível") return <UsbOutlined />;
  if (d.media === "SSD") return <ApiOutlined />;
  return <HddOutlined />;
}

export function DrivesView() {
  const { startScan, scanPath, setScanPath } = useNav();
  const { toast } = useUi();
  const [drives, setDrives] = useState<Drive[] | null>(null);
  const load = useCallback(async () => {
    setDrives(null);
    try { setDrives((await api.GetDrives()) || []); } catch (e) { setDrives([]); toast(errMsg(e), "error"); }
  }, [toast]);
  useEffect(() => { load(); }, [load]);

  return (
    <>
      <PageHeader view="drives" actions={<Button data-hotkey="refresh" icon={<ReloadOutlined />} onClick={load}>Atualizar</Button>} />
      <Section title="Analisar uma pasta específica" sub="Digite o caminho ou use o seletor do Windows. A análise é somente leitura.">
        <PathPicker value={scanPath} onChange={setScanPath} placeholder="D:\Projetos" actionLabel="Analisar" onAction={(p) => startScan(p)} />
      </Section>
      {!drives ? (
        <Row gutter={[16, 16]}>{[1, 2, 3].map((i) => <Col key={i} xs={24} lg={12} xxl={8}><Card><Skeleton active /></Card></Col>)}</Row>
      ) : (
        <Row gutter={[16, 16]}>
          {drives.map((d) => {
            const p = d.total > 0 ? (d.used / d.total) * 100 : 0;
            const level = p >= 90 ? "critical" : p >= 75 ? "warning" : "ok";
            return (
              <Col key={d.root} xs={24} lg={12} xxl={8}>
                <Card className="drive-card" style={{ height: "100%" }}>
                  <Flex gap={14} align="center">
                    <div className="drive-ico">{driveIcon(d)}</div>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <Typography.Text strong style={{ fontSize: 16 }}>{d.letter} — {d.label}</Typography.Text>
                      <Flex gap={6} wrap align="center" style={{ marginTop: 4 }}>
                        {d.media === "Tipo não identificado" ? <Tag>Tipo não identificado</Tag> : <Tag color="blue">{d.media}{d.bus ? " · " + d.bus : ""}</Tag>}
                        <Typography.Text type="secondary" style={{ fontSize: 12 }}>{d.kind}{d.fileSystem ? " · " + d.fileSystem : ""}</Typography.Text>
                      </Flex>
                    </div>
                  </Flex>
                  {d.ready ? (
                    <>
                      <div>
                        <Progress percent={Math.round(p * 10) / 10} showInfo={false} strokeColor={level === "critical" ? STATUS.critical : level === "warning" ? STATUS.warning : undefined} />
                        {level !== "ok" && (
                          <Typography.Text style={{ fontSize: 12 }} className="warn-text"><WarningOutlined /> {level === "critical" ? "Quase cheia" : "Ficando cheia"} — {Math.round(p)}% usado</Typography.Text>
                        )}
                      </div>
                      <Row gutter={12}>
                        <Col span={8}><div className="kpi-label">Capacidade</div><div className="kpi-value" style={{ fontSize: 17 }}>{fmtBytes(d.total)}</div></Col>
                        <Col span={8}><div className="kpi-label">Usado</div><div className="kpi-value" style={{ fontSize: 17 }}>{fmtBytes(d.used)} <span className="small muted">({Math.round(p)}%)</span></div></Col>
                        <Col span={8}><div className="kpi-label">Livre</div><div className="kpi-value" style={{ fontSize: 17 }}>{fmtBytes(d.free)}</div></Col>
                      </Row>
                      <Flex gap={8} justify="flex-end" style={{ marginTop: "auto" }}>
                        <Button icon={<ExportOutlined />} onClick={() => api.OpenFolder(d.root).catch((e) => toast(errMsg(e), "error"))}>Explorador</Button>
                        <Tooltip title="Analisa a unidade inteira sem alterar nada">
                          <Button type="primary" icon={<SearchOutlined />} onClick={() => startScan(d.root)}>Analisar (somente leitura)</Button>
                        </Tooltip>
                      </Flex>
                    </>
                  ) : (
                    <Alert type="warning" showIcon title={d.readyNote || "Unidade indisponível"} />
                  )}
                </Card>
              </Col>
            );
          })}
        </Row>
      )}
    </>
  );
}
