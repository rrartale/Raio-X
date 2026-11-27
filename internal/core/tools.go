package core

import (
	"errors"
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// WindowsTool é uma ferramenta do próprio Windows aberta pelo Raio-X.
type WindowsTool struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Group       string `json:"group"` // system | disk | diag | repair
	Admin       bool   `json:"admin"` // o Windows pede administrador
	Console     bool   `json:"console"`
	Command     string `json:"command"` // o que roda (para mostrar)

	file string // relativo a System32
	args string
}

// Lista fixa: nada do que é executado vem da interface.
var windowsTools = []WindowsTool{
	{ID: "protection", Group: "system", Name: "Proteção do Sistema", Admin: true, file: "SystemPropertiesProtection.exe",
		Description: "Ligar ou desligar os pontos de restauração, escolher o espaço reservado e criar um ponto."},
	{ID: "restore", Group: "system", Name: "Restauração do Sistema", Admin: true, file: "rstrui.exe",
		Description: "Voltar o Windows a um ponto de restauração. Seus documentos não são afetados."},
	{ID: "services", Group: "system", Name: "Serviços", file: "services.msc",
		Description: "Ver, iniciar, parar e mudar a inicialização dos serviços do Windows e de outros programas."},
	{ID: "tasks", Group: "system", Name: "Agendador de Tarefas", file: "taskschd.msc",
		Description: "Tarefas que rodam sozinhas: ao ligar, ao entrar, em horários marcados."},
	{ID: "features", Group: "system", Name: "Recursos do Windows", Admin: true, file: "optionalfeatures.exe",
		Description: "Ativar ou desativar recursos opcionais (Hyper-V, WSL, .NET Framework, Sandbox…)."},
	{ID: "devices", Group: "system", Name: "Gerenciador de Dispositivos", file: "devmgmt.msc",
		Description: "Hardware instalado, drivers e dispositivos com problema."},

	{ID: "cleanmgr", Group: "disk", Name: "Limpeza de Disco", file: "cleanmgr.exe",
		Description: "A ferramenta clássica do Windows (a tela Limpeza do sistema do Raio-X usa ela por baixo)."},
	{ID: "defrag", Group: "disk", Name: "Otimizar Unidades", file: "dfrgui.exe",
		Description: "Desfragmentar HDs e enviar o TRIM aos SSDs; mostra quando cada unidade foi otimizada."},
	{ID: "diskmgmt", Group: "disk", Name: "Gerenciamento de Disco", Admin: true, file: "diskmgmt.msc",
		Description: "Partições, letras de unidade e discos virtuais."},

	{ID: "resmon", Group: "diag", Name: "Monitor de Recursos", file: "resmon.exe",
		Description: "Quem está usando o processador, a memória, o disco e a rede, em tempo real."},
	{ID: "reliability", Group: "diag", Name: "Monitor de Confiabilidade", file: "perfmon.exe", args: "/rel",
		Description: "Histórico de travamentos, erros e instalações, dia a dia."},
	{ID: "events", Group: "diag", Name: "Visualizador de Eventos", file: "eventvwr.msc",
		Description: "Os registros detalhados do Windows e dos programas."},
	{ID: "msinfo", Group: "diag", Name: "Informações do Sistema", file: "msinfo32.exe",
		Description: "Resumo completo de hardware, componentes e software."},
	{ID: "dxdiag", Group: "diag", Name: "Diagnóstico do DirectX", file: "dxdiag.exe",
		Description: "Placa de vídeo, som e drivers do DirectX."},

	{ID: "sfc", Group: "repair", Name: "Verificar arquivos do sistema (SFC)", Admin: true, Console: true, file: "cmd.exe",
		args:        `/k "title Raio-X: Verificador de Arquivos do Sistema && echo Verificando os arquivos protegidos do Windows. Pode levar de 5 a 20 minutos. && echo. && sfc /scannow"`,
		Command:     "sfc /scannow",
		Description: "Confere os arquivos protegidos do Windows e troca os corrompidos por cópias boas."},
	{ID: "dism", Group: "repair", Name: "Reparar a imagem do Windows (DISM)", Admin: true, Console: true, file: "cmd.exe",
		args:        `/k "title Raio-X: Reparo da imagem do Windows && echo Reparando o repositorio de componentes pelo Windows Update. Pode levar de 10 a 30 minutos. && echo. && DISM /Online /Cleanup-Image /RestoreHealth"`,
		Command:     "DISM /Online /Cleanup-Image /RestoreHealth",
		Description: "Repara o repositório de onde o SFC tira as cópias boas. Use antes do SFC quando ele não conseguir corrigir."},
	{ID: "chkdsk", Group: "repair", Name: "Verificar o disco do sistema (CHKDSK)", Admin: true, Console: true, file: "cmd.exe",
		args:        `/k "title Raio-X: Verificacao do disco && echo Verificacao somente leitura: nada e alterado. && echo. && chkdsk %SystemDrive%"`,
		Command:     "chkdsk C: (somente leitura)",
		Description: "Procura erros no sistema de arquivos da unidade do Windows, sem alterar nada."},
	{ID: "dns", Group: "repair", Name: "Limpar o cache de DNS", Console: true, file: "cmd.exe",
		args:        `/k "title Raio-X: Cache de DNS && ipconfig /flushdns"`,
		Command:     "ipconfig /flushdns",
		Description: "Resolve sites que não abrem depois de uma mudança de rede ou de endereço."},
}

// ListWindowsTools devolve as ferramentas disponíveis neste Windows.
func ListWindowsTools() []WindowsTool {
	sys := system32()
	out := make([]WindowsTool, 0, len(windowsTools))
	for _, t := range windowsTools {
		if pathMissing(filepath.Join(sys, t.file)) {
			continue
		}
		if t.Command == "" {
			t.Command = t.file
			if t.args != "" {
				t.Command += " " + t.args
			}
		}
		out = append(out, t)
	}
	return out
}

func system32() string {
	d, err := windows.GetSystemDirectory()
	if err != nil {
		return `C:\Windows\System32`
	}
	return d
}

// RunWindowsTool abre a ferramenta. As que precisam de administrador pedem
// pelo aviso do próprio Windows (UAC); o Raio-X continua sem administrador.
func RunWindowsTool(id string) error {
	for _, t := range windowsTools {
		if t.ID != id {
			continue
		}
		file := filepath.Join(system32(), t.file)
		verb := "open"
		if t.Admin && t.Console {
			verb = "runas" // cmd.exe não pede sozinho
		}
		v, _ := windows.UTF16PtrFromString(verb)
		f, _ := windows.UTF16PtrFromString(file)
		var a *uint16
		if t.args != "" {
			a, _ = windows.UTF16PtrFromString(t.args)
		}
		dir, _ := windows.UTF16PtrFromString(system32())
		if err := windows.ShellExecute(0, v, f, a, dir, windows.SW_SHOWNORMAL); err != nil {
			if errors.Is(err, windows.ERROR_CANCELLED) {
				return errors.New("cancelado no aviso de administrador do Windows")
			}
			return fmt.Errorf("não foi possível abrir %s: %v", t.Name, err)
		}
		return nil
	}
	return errors.New("ferramenta desconhecida")
}
