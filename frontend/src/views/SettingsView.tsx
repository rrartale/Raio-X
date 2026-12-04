import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Card, Flex, Input, Select, Switch, Tag, Typography } from "antd";
import { CheckCircleOutlined, DeleteOutlined, KeyOutlined, LockOutlined, RocketOutlined, SafetyOutlined, StarOutlined } from "@ant-design/icons";
import { api, type AppInfo, type ClaudeStatus, type CriticalDir } from "../api";
import { PageHeader } from "../Shell";
import { PathActions, Section } from "../components/common";
import { errMsg } from "../lib/format";
import { getPreload, getUpdateCheck, setPreload, setUpdateCheck } from "../lib/prefs";
import { useUi } from "../lib/ui";

const MODELS = ["claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5"];

const PROTECTIONS = [
  "Todas as leituras e alterações usam somente as permissões da sua sessão do Windows. Pastas com acesso negado são explicadas e a operação sobre elas é encerrada.",
  "A raiz do disco é aceita apenas para diagnóstico. Para mover ou enviar à Lixeira é preciso escolher uma pasta de trabalho específica; a raiz do disco, a pasta do Windows (e subpastas), a pasta de perfil inteira, Arquivos de Programas e ProgramData são recusadas.",
  "Modificações ficam restritas à pasta de trabalho; origem e destino são validados no backend na prévia e novamente imediatamente antes de executar.",
  "Links simbólicos, junctions e pontos de montagem são ignorados na varredura e bloqueados como destino.",
  "Itens alterados, removidos ou substituídos depois da prévia são preservados e a divergência é informada.",
  "O envio à Lixeira usa a API nativa do Shell do Windows. Se o volume não oferecer Lixeira (rede, unidade removível, Lixeira desativada ou item maior que a capacidade), o item é preservado e o motivo é mostrado.",
  "Na limpeza de projetos, código-fonte e arquivos versionados no Git são preservados.",
  "Na busca de sobras, só itens do seu perfil (pastas, atalhos e chaves em HKCU\\Software) podem ser removidos; chaves do registro são exportadas para .reg antes de apagar.",
  "Hashes só são calculados quando você pede a verificação de duplicados.",
];

export function SettingsView({ active }: { active: boolean }) {
  const { toast } = useUi();
  const [claude, setClaude] = useState<ClaudeStatus | null>(null);
  const [info, setInfo] = useState<AppInfo | null>(null);
  const [critical, setCritical] = useState<CriticalDir[]>([]);
  const [key, setKey] = useState("");
  const [model, setModel] = useState(MODELS[0]);
  const [preload, setPre] = useState(getPreload);
  const [updates, setUpdates] = useState(getUpdateCheck);

  const load = useCallback(async () => {
    try { const c = await api.GetClaudeStatus(); setClaude(c); if (c.model) setModel(c.model); } catch { setClaude(null); }
    try { setInfo(await api.GetAppInfo()); } catch { /* sem backend */ }
    try { setCritical((await api.GetProtectedDirs()) || []); } catch { /* sem backend */ }
  }, []);
  useEffect(() => { if (active) load(); }, [active, load]);

  const models = claude?.model && !MODELS.includes(claude.model) ? [...MODELS, claude.model] : MODELS;
  const save = async () => {
    const k = key.trim();
    if (!k && !claude?.configured) { toast("Cole a chave de API da Anthropic.", "error"); return; }
    try { setClaude(await api.SaveClaudeSettings(k, model)); setKey(""); toast("Integração com o Claude salva.", "ok"); } catch (e) { toast(errMsg(e), "error"); }
  };
  const remove = async () => {
    try { setClaude(await api.RemoveClaudeKey()); toast("Chave removida deste computador.", "ok"); } catch (e) { toast(errMsg(e), "error"); }
  };

  return (
    <>
      <PageHeader view="settings" />
      <Section title={<span><StarOutlined /> Integração com o Claude (opcional)</span>}
        sub="Use a API oficial da Anthropic com a sua própria conta para receber sugestões de organização. Sem isso, a organização local funciona normalmente, inclusive offline."
        extra={claude?.configured ? <Tag color="success" icon={<CheckCircleOutlined />}>Configurada · {claude.keyHint}</Tag> : <Tag>Não configurada</Tag>}>
        <ol className="muted" style={{ marginTop: 0, paddingLeft: 20, lineHeight: 1.7 }}>
          <li>Entre em <span className="mono">console.anthropic.com</span> com sua conta e crie uma chave em <b>API Keys</b>.</li>
          <li>Cole a chave abaixo. Ela é guardada neste computador protegida pela DPAPI do Windows (só o seu usuário consegue lê-la).</li>
          <li>A cada pedido, o aplicativo mostra o que será enviado (apenas nomes e tipos de arquivos) e só envia depois da sua autorização.</li>
        </ol>
        <Flex gap={8} wrap style={{ marginTop: 12 }}>
          <Input.Password style={{ flex: "1 1 320px", fontFamily: "var(--mono)" }} value={key} onChange={(e) => setKey(e.target.value)} autoComplete="off" spellCheck={false}
            placeholder={claude?.configured ? "Chave salva — cole outra para substituir" : "sk-ant-…"} onPressEnter={save} />
          <Select value={model} onChange={setModel} style={{ width: 220 }} options={models.map((m) => ({ value: m, label: m }))} />
          <Button type="primary" icon={<KeyOutlined />} onClick={save}>Salvar</Button>
          {claude?.configured && <Button icon={<DeleteOutlined />} onClick={remove}>Remover chave</Button>}
        </Flex>
      </Section>
      <Section title={<span><RocketOutlined /> Abertura do app</span>}>
        <Flex gap={12} align="center">
          <Switch checked={preload} aria-label="Carregar as telas ao abrir" onChange={(v) => { setPreload(v); setPre(v); toast(v ? "As telas serão carregadas ao abrir o app." : "Cada tela carrega só quando for aberta.", "ok"); }} />
          <div>
            <div><b>Carregar as telas ao abrir</b></div>
            <Typography.Text type="secondary">Logo depois do Início, carrega em segundo plano Programas, Inicialização, Limpeza do sistema, Ferramentas e Histórico, para já abrirem prontas. Desligue se o computador ficar lento nos primeiros segundos. Vale a partir da próxima abertura.</Typography.Text>
          </div>
        </Flex>
        <Flex gap={12} align="center" style={{ marginTop: 14 }}>
          <Switch checked={updates} aria-label="Avisar quando houver versão nova" onChange={(v) => { setUpdateCheck(v); setUpdates(v); toast(v ? "O Raio-X vai avisar quando houver versão nova." : "O Raio-X não vai mais procurar versão nova sozinho.", "ok"); }} />
          <div>
            <div><b>Avisar quando houver versão nova</b></div>
            <Typography.Text type="secondary">Toda vez que o Raio-X abre, consulta as versões publicadas no GitHub e, se houver uma mais nova, mostra uma faixa no topo com “Atualizar agora”. Só avisa: baixar e trocar o programa fica com você. Na tela Sobre dá para procurar na hora.</Typography.Text>
          </div>
        </Flex>
      </Section>
      <Section title={<span><SafetyOutlined /> Proteções sempre ativas</span>}>
        <div className="plain-list">
          {PROTECTIONS.map((t) => <Flex key={t} gap={10} className="plain-list-item"><CheckCircleOutlined style={{ color: "#0ca30c", marginTop: 4 }} /><span>{t}</span></Flex>)}
        </div>
      </Section>
      {critical.length > 0 && (
        <Section title={<span><LockOutlined /> Pastas críticas do Windows</span>}
          sub="O Raio-X mostra o tamanho destas pastas, mas nunca apaga, move ou altera nada dentro delas, em nenhuma tela, mesmo com administrador e mesmo com a sua confirmação. Esse espaço também não entra nas sugestões de limpeza.">
          <div className="plain-list">
            {critical.map((d) => (
              <Flex key={d.id} gap={10} className="plain-list-item">
                <LockOutlined style={{ marginTop: 4, opacity: 0.7 }} />
                <span>
                  <b>{d.label}</b> <span className="mono muted">{d.anyVolume ? d.path.slice(2) + " (em todas as unidades)" : d.path}</span>
                  <div className="small muted">{d.why}</div>
                </span>
              </Flex>
            ))}
          </div>
        </Section>
      )}
      <Card title="Sobre" style={{ marginBottom: 16 }}>
        <Typography.Text type="secondary">Raio-X do Disco {info?.version || ""} · Wails v3 · React · Ant Design · AG Grid · AG Charts</Typography.Text>
        {info?.journalDir && (
          <Flex gap={8} align="center" wrap style={{ marginTop: 8 }}>
            <span>Registros de operações (para desfazer):</span><span className="mono">{info.journalDir}</span><PathActions path={info.journalDir} />
          </Flex>
        )}
        {info?.initError && <Alert type="error" showIcon style={{ marginTop: 12 }} title={info.initError} />}
      </Card>
    </>
  );
}
