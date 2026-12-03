import { useCallback } from "react";
import { CloudDownloadOutlined, SyncOutlined } from "@ant-design/icons";
import { api, type UpdateInfo } from "../api";
import { baseName } from "./format";
import { useBusy, useUi } from "./ui";

/**
 * Baixa a versão nova, confere e troca o programa — sempre com confirmação.
 * Devolve a função e o nó da janela de progresso (precisa ser renderizado).
 */
export function useSelfUpdate() {
  const { confirm, showError, toast } = useUi();
  const { open, close, node } = useBusy();
  const install = useCallback(async (u: UpdateInfo) => {
    const ok = await confirm({
      title: `Atualizar para a versão ${u.latest}`, icon: <CloudDownloadOutlined />, okText: "Baixar",
      content: (
        <>
          <p>O Raio-X vai baixar a versão {u.latest} do GitHub (você está usando a {u.current}).</p>
          <ul>
            <li>O arquivo baixado é conferido com o SHA-256 publicado na página da versão. Se não bater, ele é descartado e nada muda.</li>
            <li>Depois de baixar, o Raio-X pergunta de novo antes de trocar o programa.</li>
          </ul>
        </>
      ),
    });
    if (!ok) return;
    open("Baixando a versão nova", `Baixando e conferindo a versão ${u.latest}…`);
    let r;
    try { r = await api.DownloadUpdate(); } catch (e) { close(); showError("Não foi possível baixar a versão nova", e); return; }
    close();
    const go = await confirm({
      title: `Versão ${r.version} pronta para instalar`, icon: <SyncOutlined />, okText: "Trocar e reiniciar",
      content: (
        <>
          <p>O arquivo foi baixado e confere com o SHA-256 publicado.</p>
          <ul>
            <li>O Raio-X vai fechar e abrir de novo já na versão {r.version}. Salve o que estiver fazendo nele.</li>
            <li>A versão atual não é apagada: fica guardada ao lado como <span className="mono">{baseName(r.backup)}</span>. Se algo der errado, é só abrir esse arquivo.</li>
            <li>Suas configurações, o Histórico e a análise guardada continuam os mesmos.</li>
          </ul>
        </>
      ),
    });
    if (!go) { toast(`Nada foi trocado. O arquivo baixado ficou na pasta do Raio-X como ${baseName(r.path)}.`, "info"); return; }
    open("Instalando", `Trocando para a versão ${r.version}. O Raio-X vai fechar e abrir de novo.`);
    try { await api.InstallUpdate(); } catch (e) { close(); showError("Não foi possível instalar a versão nova", e); }
  }, [open, close, confirm, showError, toast]);
  return { install, node };
}
