package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Limpeza do sistema em modo híbrido: o Raio-X só mede e explica (somente
// leitura); quem apaga são as ferramentas oficiais do Windows — a Limpeza de
// Disco (cleanmgr /sagerun) e o DISM —, com administrador pedido só na hora.

// SysCategory é uma categoria da Limpeza de Disco do Windows.
type SysCategory struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Size        int64  `json:"size"`      // estimativa do que será liberado
	Total       int64  `json:"total"`     // tudo o que há nas pastas (quando difere)
	Kept        int64  `json:"kept"`      // sem uso, mas a Limpeza de Disco não apaga (somente leitura etc.)
	Files       int64  `json:"files"`     // arquivos medidos
	SizeKnown   bool   `json:"sizeKnown"` // false: só o Windows consegue medir
	Note        string `json:"note"`
	Warning     string `json:"warning"`
	Recommended bool   `json:"recommended"`
	Slow        bool   `json:"slow"`
	Folder      string `json:"folder"` // pasta principal, para "ver o que ocupa"
}

// Consumer é um grande consumidor de espaço que não é "lixo": discos virtuais
// do WSL e do Docker, o arquivo de hibernação e o de paginação.
type Consumer struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // wsl | docker | hiber | pagefile
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	Detail  string    `json:"detail"`
	State   string    `json:"state"` // hiber: full | reduced | off
	Note    string    `json:"note"`
	Actions []string  `json:"actions"` // compact | prune | hiber-off | hiber-reduced | hiber-full
	Docker  *DockerDF `json:"docker"`
}

// DockerDF resume o "docker system df".
type DockerDF struct {
	Running     bool          `json:"running"`
	Reclaimable int64         `json:"reclaimable"`
	Rows        []DockerDFRow `json:"rows"`
	Note        string        `json:"note"`
}

type DockerDFRow struct {
	Type        string `json:"type"`
	Total       string `json:"total"`
	Active      string `json:"active"`
	Size        int64  `json:"size"`
	Reclaimable int64  `json:"reclaimable"`
}

// SysScan é o resultado da medição (nada é alterado).
type SysScan struct {
	Drive      string        `json:"drive"`
	Free       int64         `json:"free"`
	Capacity   int64         `json:"capacity"`
	Categories []SysCategory `json:"categories"`
	Consumers  []Consumer    `json:"consumers"`
	Excluded   []string      `json:"excluded"`
	DurationMs int64         `json:"durationMs"`
}

// SysStep é o resultado de uma etapa executada pelo Windows.
type SysStep struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Note string `json:"note"`
	// para discos virtuais
	Before int64 `json:"before"`
	After  int64 `json:"after"`
}

type SysResult struct {
	FreeBefore int64     `json:"freeBefore"`
	FreeAfter  int64     `json:"freeAfter"`
	Freed      int64     `json:"freed"`
	Steps      []SysStep `json:"steps"`
	LogDir     string    `json:"logDir"`
	DurationMs int64     `json:"durationMs"`
}

const (
	cleanmgrFlag  = "StateFlags0777"
	cleanmgrRun   = "777"
	volumeCaches  = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\VolumeCaches`
	tempAgeDays   = 7
	dismCategory  = "dism"
	sysDriveLabel = "C:"
)

type sysCatDef struct {
	id, name, desc string
	handlers       []string
	recommended    bool
	slow           bool
	warning        string
	// present: false esconde a categoria (ex.: Windows.old inexistente)
	present func(env sysEnv) bool
	measure func(ctx context.Context, env sysEnv, c *SysCategory)
	// dirs e match dizem onde a categoria fica, para "Ver o que ocupa"
	// (match filtra os itens do primeiro nível; nil aceita todos). olderOnly:
	// a Limpeza de Disco só apaga o que está sem uso há mais de tempAgeDays.
	dirs      func(env sysEnv) []string
	match     func(name string) bool
	olderOnly bool
}

type sysEnv struct {
	windir, temp, local, programData, sysRoot string
	// cleanRule substitui, nos testes, a regra lida do registro
	cleanRule func(now time.Time) cleanRule
}

// rule é a regra de "Arquivos temporários" da Limpeza de Disco neste PC.
func (env sysEnv) rule(now time.Time) cleanRule {
	if env.cleanRule != nil {
		return env.cleanRule(now)
	}
	return tempCleanRule(now)
}

func defaultSysEnv() sysEnv {
	wd, err := windows.GetWindowsDirectory()
	if err != nil {
		wd = os.Getenv("WINDIR")
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return sysEnv{windir: wd, temp: os.TempDir(), local: os.Getenv("LOCALAPPDATA"), programData: pd, sysRoot: filepath.VolumeName(wd) + `\`}
}

// sysCatalog: só categorias úteis e seguras. Ficam de fora a Lixeira (o
// Raio-X a usa para desfazer), a pasta Downloads (arquivos pessoais) e as
// versões do Histórico de Arquivos.
func sysCatalog() []sysCatDef {
	measureDirs := func(dirs func(env sysEnv) []string, olderOnly bool) func(context.Context, sysEnv, *SysCategory) {
		return func(ctx context.Context, env sysEnv, c *SysCategory) {
			var sum treeSize
			rule := cleanRule{}
			if olderOnly {
				rule = env.rule(time.Now())
			}
			for _, d := range dirs(env) {
				sum.add(measureTree(ctx, d, rule))
			}
			total, old, files, denied := sum.total, sum.old, sum.files, sum.denied
			c.SizeKnown, c.Files = true, files
			if olderOnly {
				c.Size, c.Total, c.Kept = old, total, sum.kept
				if total > old {
					c.Note = fmt.Sprintf("A Limpeza de Disco só apaga o que não é usado há mais de %d dias (%s de %s).", rule.days, FormatBytes(old), FormatBytes(total))
					if sum.kept > 0 {
						c.Note += fmt.Sprintf(" Outros %s também estão sem uso, mas ficam: são arquivos %s, que ela não apaga (costumam ser caches de ferramentas como Go e git).", FormatBytes(sum.kept), rule.skipNames())
					}
					if total > old+sum.kept {
						c.Note += " O resto foi usado há pouco e pode estar em uso agora."
					}
				}
			} else {
				c.Size, c.Total = total, total
			}
			if denied {
				c.Note = strings.TrimSpace(c.Note + " Algumas pastas do sistema não podem ser lidas sem administrador: o valor real pode ser maior.")
			}
			if ds := dirs(env); len(ds) > 0 {
				c.Folder = ds[0]
			}
		}
	}
	unknown := func(note string) func(context.Context, sysEnv, *SysCategory) {
		return func(_ context.Context, _ sysEnv, c *SysCategory) { c.Note = note }
	}
	exists := func(p func(env sysEnv) string) func(env sysEnv) bool {
		return func(env sysEnv) bool { _, err := os.Lstat(p(env)); return err == nil }
	}
	tempDirs := func(env sysEnv) []string { return []string{env.temp, filepath.Join(env.windir, "Temp")} }
	shaderDirs := func(env sysEnv) []string { return []string{filepath.Join(env.local, "D3DSCache")} }
	werDirs := func(env sysEnv) []string {
		return []string{filepath.Join(env.programData, `Microsoft\Windows\WER`), filepath.Join(env.local, `Microsoft\Windows\WER`)}
	}
	dumpDirs := func(env sysEnv) []string {
		return []string{filepath.Join(env.windir, "Minidump"), filepath.Join(env.windir, "MEMORY.DMP")}
	}
	inetDirs := func(env sysEnv) []string { return []string{filepath.Join(env.local, `Microsoft\Windows\INetCache`)} }
	pantherDirs := func(env sysEnv) []string { return []string{filepath.Join(env.windir, "Panther")} }
	thumbDirs := func(env sysEnv) []string { return []string{filepath.Join(env.local, `Microsoft\Windows\Explorer`)} }
	rootDir := func(name string) func(env sysEnv) []string {
		return func(env sysEnv) []string { return []string{filepath.Join(env.sysRoot, name)} }
	}
	return []sysCatDef{
		{id: "temp", name: "Arquivos temporários", handlers: []string{"Temporary Files"}, recommended: true,
			desc:    "Arquivos que os programas criam para uso passageiro e esquecem de apagar.",
			measure: measureDirs(tempDirs, true), dirs: tempDirs, olderOnly: true},
		{id: "update", name: "Limpeza do Windows Update", handlers: []string{"Update Cleanup"}, recommended: true,
			desc: "Versões antigas de atualizações já substituídas por outras mais novas.",
			measure: func(ctx context.Context, env sysEnv, c *SysCategory) {
				t := measureTree(ctx, filepath.Join(env.windir, `SoftwareDistribution\Download`), cleanRule{}).total
				c.Note = "O Windows calcula o tamanho na hora (fica dentro da pasta de componentes, que não dá para medir sem administrador)."
				if t > 0 {
					c.Note += " Para referência: a pasta de downloads do Windows Update tem " + FormatBytes(t) + "; ela costuma esvaziar sozinha depois que as atualizações são instaladas."
				}
			}},
		{id: "delivery", name: "Otimização de Entrega", handlers: []string{"Delivery Optimization Files"}, recommended: true,
			desc:    "Cópias de atualizações guardadas para compartilhar com outros PCs da rede.",
			measure: unknown("A pasta é do sistema e não pode ser lida sem administrador; o Windows calcula na hora.")},
		{id: "shader", name: "Cache de sombreamento do DirectX", handlers: []string{"D3D Shader Cache"}, recommended: true,
			desc:    "Gerado pelos jogos e programas gráficos; é recriado quando necessário.",
			measure: measureDirs(shaderDirs, false), dirs: shaderDirs},
		{id: "wer", name: "Relatórios de erros do Windows", handlers: []string{"Windows Error Reporting Files"}, recommended: true,
			desc:    "Relatórios de programas que travaram, já enviados ou não à Microsoft.",
			measure: measureDirs(werDirs, false), dirs: werDirs},
		{id: "dumps", name: "Despejos de memória de erros do sistema", handlers: []string{"System error memory dump files", "System error minidump files"}, recommended: true,
			desc: "Cópias da memória gravadas quando o Windows travou (tela azul). Só servem para diagnóstico.",
			measure: func(ctx context.Context, env sysEnv, c *SysCategory) {
				measureDirs(func(env sysEnv) []string { return []string{filepath.Join(env.windir, "Minidump")} }, false)(ctx, env, c)
				if fi, err := os.Stat(filepath.Join(env.windir, "MEMORY.DMP")); err == nil {
					c.Size += fi.Size()
					c.Total += fi.Size()
					c.Files++
				}
			},
			dirs: dumpDirs},
		{id: "internet", name: "Arquivos temporários de Internet", handlers: []string{"Internet Cache Files"}, recommended: true,
			desc:    "Cache de páginas do Internet Explorer/Edge antigo e de programas que usam o mesmo mecanismo.",
			measure: measureDirs(inetDirs, false), dirs: inetDirs},
		{id: "setuplogs", name: "Logs de instalação e de atualização do Windows", handlers: []string{"Setup Log Files", "Windows Upgrade Log Files"}, recommended: true,
			desc:    "Registros de instalações do Windows; só são úteis para investigar falhas.",
			measure: measureDirs(pantherDirs, false), dirs: pantherDirs},
		{id: "defender", name: "Microsoft Defender Antivirus", handlers: []string{"Windows Defender"}, recommended: true,
			desc:    "Arquivos temporários do antivírus (não mexe na proteção nem nas definições).",
			measure: unknown("A pasta é protegida; o Windows calcula na hora (costuma ser pequeno).")},
		{id: "thumbs", name: "Miniaturas", handlers: []string{"Thumbnail Cache"},
			desc: "Prévias de fotos e vídeos do Explorador de Arquivos. São recriadas, mas as pastas com muitas fotos ficam lentas na primeira abertura.",
			measure: func(ctx context.Context, env sysEnv, c *SysCategory) {
				dir := filepath.Join(env.local, `Microsoft\Windows\Explorer`)
				m, _ := filepath.Glob(filepath.Join(dir, "thumbcache_*.db"))
				for _, f := range m {
					if fi, err := os.Stat(f); err == nil {
						c.Size += fi.Size()
						c.Files++
					}
				}
				c.Total, c.SizeKnown, c.Folder = c.Size, true, dir
			},
			dirs: thumbDirs, match: isThumbCache},
		{id: "drivers", name: "Pacotes de drivers antigos", handlers: []string{"Device Driver Packages"},
			desc:    "Versões anteriores de drivers que já foram atualizados.",
			warning: "Depois de apagar, não dá para voltar um driver para a versão anterior pelo Gerenciador de Dispositivos.",
			measure: unknown("O Windows calcula na hora.")},
		{id: "oldwin", name: "Instalações anteriores do Windows", handlers: []string{"Previous Installations"},
			desc:    "A pasta Windows.old, com o Windows de antes da última grande atualização.",
			warning: "Depois de apagar, não dá mais para voltar à versão anterior do Windows.",
			present: exists(func(env sysEnv) string { return filepath.Join(env.sysRoot, "Windows.old") }),
			measure: measureDirs(rootDir("Windows.old"), false), dirs: rootDir("Windows.old")},
		{id: "esd", name: "Arquivos de instalação ESD do Windows", handlers: []string{"Windows ESD installation files"},
			desc:    "Cópia de instalação usada por \"Restaurar o PC\".",
			warning: "Sem eles, \"Restaurar o PC\" precisa baixar o Windows pela internet.",
			present: exists(func(env sysEnv) string { return filepath.Join(env.sysRoot, "$Windows.~WS") }),
			measure: measureDirs(rootDir("$Windows.~WS"), false), dirs: rootDir("$Windows.~WS")},
		{id: "upgrade", name: "Arquivos temporários de instalação do Windows", handlers: []string{"Temporary Setup Files", "Upgrade Discarded Files"},
			desc:    "Sobras de uma atualização grande do Windows (pasta $Windows.~BT).",
			present: exists(func(env sysEnv) string { return filepath.Join(env.sysRoot, "$Windows.~BT") }),
			measure: measureDirs(rootDir("$Windows.~BT"), false), dirs: rootDir("$Windows.~BT")},
		{id: dismCategory, name: "Componentes antigos do Windows (DISM)", slow: true,
			desc:    "Remove versões antigas de componentes da pasta WinSxS com a ferramenta oficial DISM. As atualizações instaladas continuam podendo ser desinstaladas.",
			warning: "Demora (de 5 a 30 minutos) e o PC fica mais lento enquanto roda.",
			measure: unknown("Só dá para medir com administrador; o próprio DISM informa o resultado no fim.")},
	}
}

// cleanRule é o que a Limpeza de Disco apaga numa categoria que só leva o
// que está sem uso: arquivos sem uso desde 'before' e sem nenhum dos
// atributos de skipAttrs (por padrão ela pula os somente leitura, os ocultos
// e os do sistema). before zero: a categoria leva tudo.
type cleanRule struct {
	before    time.Time
	days      int
	skipAttrs uint32
}

// Bits de Flags do DataDrivenCleaner (VolumeCaches\<categoria>\Flags).
const (
	ddevcfRemoveReadonly = 0x04
	ddevcfRemoveSystem   = 0x08
	ddevcfRemoveHidden   = 0x10
)

// tempCleanRule lê do registro a regra de "Arquivos temporários": LastAccess
// (dias) e Flags. Sem os valores, usa o padrão do Windows (7 dias, Flags 65).
func tempCleanRule(now time.Time) cleanRule {
	days, flags := uint64(tempAgeDays), uint64(0x41)
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, volumeCaches+`\Temporary Files`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("LastAccess"); err == nil && v > 0 && v < 3650 {
			days = v
		}
		if v, _, err := k.GetIntegerValue("Flags"); err == nil {
			flags = v
		}
		k.Close()
	}
	return newCleanRule(now, int(days), flags)
}

func newCleanRule(now time.Time, days int, flags uint64) cleanRule {
	r := cleanRule{before: now.AddDate(0, 0, -days), days: days}
	if flags&ddevcfRemoveReadonly == 0 {
		r.skipAttrs |= windows.FILE_ATTRIBUTE_READONLY
	}
	if flags&ddevcfRemoveHidden == 0 {
		r.skipAttrs |= windows.FILE_ATTRIBUTE_HIDDEN
	}
	if flags&ddevcfRemoveSystem == 0 {
		r.skipAttrs |= windows.FILE_ATTRIBUTE_SYSTEM
	}
	return r
}

// skipNames descreve os atributos que a Limpeza de Disco pula ("somente leitura, ocultos ou do sistema").
func (r cleanRule) skipNames() string {
	var n []string
	if r.skipAttrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
		n = append(n, "somente leitura")
	}
	if r.skipAttrs&windows.FILE_ATTRIBUTE_HIDDEN != 0 {
		n = append(n, "ocultos")
	}
	if r.skipAttrs&windows.FILE_ATTRIBUTE_SYSTEM != 0 {
		n = append(n, "do sistema")
	}
	switch len(n) {
	case 0:
		return "protegidos"
	case 1:
		return n[0]
	}
	return strings.Join(n[:len(n)-1], ", ") + " ou " + n[len(n)-1]
}

// classify diz se um arquivo sem uso seria apagado (old) ou ficaria (kept).
func (r cleanRule) classify(fi fs.FileInfo) (old, kept bool) {
	if r.before.IsZero() || !lastUse(fi).Before(r.before) {
		return false, false
	}
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && a.FileAttributes&r.skipAttrs != 0 {
		return false, true
	}
	return true, false
}

// treeSize é a medição de uma pasta: total, o que a Limpeza de Disco apaga
// (old), o que está sem uso mas fica (kept) e o uso mais recente.
type treeSize struct {
	total, old, kept, files int64
	newest                  time.Time
	denied                  bool
}

func (t *treeSize) add(o treeSize) {
	t.total += o.total
	t.old += o.old
	t.kept += o.kept
	t.files += o.files
	t.denied = t.denied || o.denied
	if o.newest.After(t.newest) {
		t.newest = o.newest
	}
}

// lastUse é a data mais recente entre a última alteração e o último acesso.
func lastUse(fi fs.FileInfo) time.Time {
	last := fi.ModTime()
	if a, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		if at := time.Unix(0, a.LastAccessTime.Nanoseconds()); at.After(last) {
			last = at
		}
	}
	return last
}

// measureTree soma os arquivos de uma pasta e separa, pela regra, o que a
// Limpeza de Disco apaga e o que fica. Não segue junções nem links.
func measureTree(ctx context.Context, root string, rule cleanRule) (t treeSize) {
	if _, err := os.Lstat(root); err != nil {
		t.denied = !errors.Is(err, fs.ErrNotExist)
		return
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			t.denied = true
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			if d.IsDir() && p != root {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		t.total += fi.Size()
		t.files++
		if last := lastUse(fi); last.After(t.newest) {
			t.newest = last
		}
		switch old, kept := rule.classify(fi); {
		case old:
			t.old += fi.Size()
		case kept:
			t.kept += fi.Size()
		}
		return nil
	})
	return
}

// ScanSystemCleanup mede as categorias e os grandes consumidores (somente leitura).
func ScanSystemCleanup(ctx context.Context) *SysScan {
	start := time.Now()
	env := defaultSysEnv()
	s := &SysScan{Drive: strings.TrimSuffix(env.sysRoot, `\`),
		Excluded: []string{
			"Lixeira — o Raio-X usa a Lixeira para você poder desfazer; esvazie você mesmo quando tiver certeza.",
			"Downloads — são arquivos pessoais; use Organizar pasta para revisar.",
			"Versões de arquivos do Histórico de Arquivos — são os seus backups.",
		}}
	s.Free, s.Capacity = diskFree(env.sysRoot)

	defs := sysCatalog()
	cats := make([]*SysCategory, len(defs))
	var wg sync.WaitGroup
	for i, d := range defs {
		if d.present != nil && !d.present(env) {
			continue
		}
		c := &SysCategory{ID: d.id, Name: d.name, Description: d.desc, Recommended: d.recommended, Slow: d.slow, Warning: d.warning}
		cats[i] = c
		wg.Add(1)
		go func(d sysCatDef, c *SysCategory) {
			defer wg.Done()
			d.measure(ctx, env, c)
		}(d, c)
	}
	var cons []Consumer
	wg.Add(1)
	go func() { defer wg.Done(); cons = listConsumers(ctx, env) }()
	wg.Wait()
	for _, c := range cats {
		if c != nil {
			s.Categories = append(s.Categories, *c)
		}
	}
	s.Consumers = cons
	s.DurationMs = time.Since(start).Milliseconds()
	return s
}

func diskFree(root string) (free, total int64) {
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, 0
	}
	var avail, tot, totFree uint64
	if windows.GetDiskFreeSpaceEx(p, &avail, &tot, &totFree) != nil {
		return 0, 0
	}
	return int64(totFree), int64(tot)
}

// ---------- grandes consumidores ----------

func listConsumers(ctx context.Context, env sysEnv) []Consumer {
	var out []Consumer
	seen := map[string]bool{}
	for _, v := range wslDisks() {
		if seen[strings.ToLower(v.Path)] {
			continue
		}
		seen[strings.ToLower(v.Path)] = true
		out = append(out, v)
	}
	// O disco de dados do Docker Desktop não aparece como distribuição.
	for _, p := range []string{filepath.Join(env.local, `Docker\wsl\disk\docker_data.vhdx`), filepath.Join(env.local, `Docker\wsl\data\ext4.vhdx`)} {
		if seen[strings.ToLower(p)] {
			continue
		}
		if fi, err := os.Stat(p); err == nil {
			seen[strings.ToLower(p)] = true
			out = append(out, Consumer{ID: itemID("vhd", p), Kind: "docker", Name: "Docker Desktop — imagens, contêineres e volumes", Path: p, Size: fi.Size(),
				Detail: "Disco virtual onde o Docker guarda tudo.", Actions: []string{"compact", "prune"}})
		}
	}
	var df *DockerDF
	for i := range out {
		if out[i].Kind == "docker" && strings.Contains(strings.Join(out[i].Actions, ","), "prune") {
			if df == nil {
				df = dockerDF(ctx)
			}
			out[i].Docker = df
		}
	}
	{
		c := Consumer{ID: "hiber", Kind: "hiber", Name: "Arquivo de hibernação", Path: filepath.Join(env.sysRoot, "hiberfil.sys"), State: hiberState()}
		if fi, err := os.Stat(c.Path); err == nil {
			c.Size = fi.Size()
		}
		switch c.State {
		case "full":
			c.Detail = "Hibernação completa ligada: o Windows reserva no disco uma parte do tamanho da memória RAM."
			c.Actions = []string{"hiber-reduced", "hiber-off"}
		case "reduced":
			c.Detail = "Modo reduzido: só a Inicialização Rápida usa o arquivo; a opção Hibernar some do menu Iniciar."
			c.Actions = []string{"hiber-full", "hiber-off"}
		default:
			c.Detail = "Hibernação desligada: nenhum espaço reservado."
			c.Actions = []string{"hiber-full"}
		}
		c.Note = "Reduzir mantém a Inicialização Rápida e libera parte do espaço. Desligar libera tudo, mas também desliga a Inicialização Rápida (o PC liga alguns segundos mais devagar). Dá para voltar atrás a qualquer momento por aqui."
		out = append(out, c)
	}
	for _, name := range []string{"pagefile.sys", "swapfile.sys"} {
		p := filepath.Join(env.sysRoot, name)
		if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
			out = append(out, Consumer{ID: name, Kind: "pagefile", Name: map[string]string{"pagefile.sys": "Arquivo de paginação", "swapfile.sys": "Arquivo de troca dos apps"}[name], Path: p, Size: fi.Size(),
				Detail: "Memória virtual gerenciada pelo Windows.", Note: "Apenas informativo: o Windows ajusta o tamanho sozinho; mexer nisso pode causar travamentos."})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out
}

// wslDisks lê as distribuições do WSL registradas para este usuário.
func wslDisks() []Consumer {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Lxss`, registry.READ)
	if err != nil {
		return nil
	}
	defer k.Close()
	subs, _ := k.ReadSubKeyNames(-1)
	var out []Consumer
	for _, s := range subs {
		dk, err := registry.OpenKey(k, s, registry.READ)
		if err != nil {
			continue
		}
		name := regString(dk, "DistributionName")
		base := strings.TrimPrefix(regString(dk, "BasePath"), `\\?\`)
		vhd := regString(dk, "VhdFileName")
		dk.Close()
		if base == "" {
			continue
		}
		if vhd == "" {
			vhd = "ext4.vhdx"
		}
		p := filepath.Join(base, vhd)
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		c := Consumer{ID: itemID("vhd", p), Kind: "wsl", Name: "Linux (WSL) — " + name, Path: p, Size: fi.Size(),
			Detail:  "Disco virtual da distribuição " + name + ". Ele cresce quando você grava arquivos no Linux, mas não encolhe sozinho quando você apaga.",
			Actions: []string{"compact"}}
		if strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
			c.Kind, c.Name = "docker", "Docker Desktop — sistema ("+name+")"
			c.Detail = "Disco virtual interno do Docker Desktop."
		}
		out = append(out, c)
	}
	return out
}

func hiberState() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Power`, registry.READ)
	if err != nil {
		return "full"
	}
	defer k.Close()
	if v, _, err := k.GetIntegerValue("HibernateEnabled"); err == nil && v == 0 {
		return "off"
	}
	if v, _, err := k.GetIntegerValue("HiberFileType"); err == nil && v == 1 {
		return "reduced"
	}
	return "full"
}

func dockerExe() string {
	if p, err := exec.LookPath("docker.exe"); err == nil {
		return p
	}
	return ""
}

func hiddenCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	return cmd
}

var dfLine = regexp.MustCompile(`^\{.*\}$`)

func dockerDF(ctx context.Context) *DockerDF {
	df := &DockerDF{}
	exe := dockerExe()
	if exe == "" {
		df.Note = "O comando docker não foi encontrado."
		return df
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := hiddenCmd(c, exe, "system", "df", "--format", "{{json .}}").Output()
	if err != nil {
		df.Note = "O Docker Desktop está fechado: abra-o para ver quanto as imagens e o cache ocupam e para limpar."
		return df
	}
	df.Running = true
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !dfLine.MatchString(line) {
			continue
		}
		var m struct{ Type, TotalCount, Active, Size, Reclaimable string }
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		r := DockerDFRow{Type: dockerTypePT(m.Type), Total: m.TotalCount, Active: m.Active, Size: parseDockerSize(m.Size), Reclaimable: parseDockerSize(m.Reclaimable)}
		df.Reclaimable += r.Reclaimable
		df.Rows = append(df.Rows, r)
	}
	return df
}

func dockerTypePT(t string) string {
	switch t {
	case "Images":
		return "Imagens"
	case "Containers":
		return "Contêineres"
	case "Local Volumes":
		return "Volumes"
	case "Build Cache":
		return "Cache de build"
	}
	return t
}

var dockerSizeRe = regexp.MustCompile(`^([0-9.]+)\s*([kKMGTP]?i?B)`)

// parseDockerSize entende "1.23GB", "512MB (45%)", "0B".
func parseDockerSize(s string) int64 {
	m := dockerSizeRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	mult := map[string]float64{"B": 1, "kB": 1e3, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12, "PB": 1e15,
		"KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40}[m[2]]
	if mult == 0 {
		mult = 1
	}
	return int64(v * mult)
}

// ---------- execução ----------

// RunSystemCleanup marca as categorias escolhidas para a Limpeza de Disco do
// Windows, roda "cleanmgr /sagerun" e, se pedido, o DISM — tudo num único
// script com administrador (o Windows mostra o aviso). As marcas são
// removidas no fim, mesmo se algo falhar.
func RunSystemCleanup(ids []string, logRoot string) (SysResult, error) {
	start := time.Now()
	env := defaultSysEnv()
	defs := map[string]sysCatDef{}
	for _, d := range sysCatalog() {
		defs[d.id] = d
	}
	var handlers, names []string
	dism := false
	for _, id := range ids {
		d, ok := defs[id]
		if !ok {
			return SysResult{}, fmt.Errorf("categoria desconhecida: %s", id)
		}
		if d.present != nil && !d.present(env) {
			continue
		}
		if id == dismCategory {
			dism = true
			continue
		}
		handlers = append(handlers, d.handlers...)
		names = append(names, d.name)
	}
	if len(handlers) == 0 && !dism {
		return SysResult{}, errors.New("nenhuma categoria escolhida")
	}
	for _, h := range handlers { // só nomes que existem no Windows
		if !volumeCacheExists(h) {
			return SysResult{}, fmt.Errorf("a categoria %q não existe neste Windows", h)
		}
	}
	dir, err := makeLogDir(logRoot, "limpeza-do-sistema")
	if err != nil {
		return SysResult{}, err
	}
	res := SysResult{LogDir: dir}
	res.FreeBefore, _ = diskFree(env.sysRoot)
	script := filepath.Join(dir, "limpeza.ps1")
	resultFile := filepath.Join(dir, "resultado.json")
	if err := writeScript(script, buildSysCleanupScript(handlers, dism, dir, resultFile)); err != nil {
		return res, err
	}
	timeout := 40 * time.Minute
	if dism {
		timeout = 90 * time.Minute
	}
	if err := runPowerShellFileFor(script, true, timeout, "a limpeza do sistema"); err != nil {
		return res, err
	}
	results, err := readScriptResults(resultFile)
	if err != nil {
		return res, err
	}
	if len(handlers) > 0 {
		r := results["cleanmgr"]
		res.Steps = append(res.Steps, SysStep{ID: "cleanmgr", Name: "Limpeza de Disco do Windows: " + strings.Join(names, ", "), OK: r.OK, Note: r.Msg})
	}
	if dism {
		r := results["dism"]
		res.Steps = append(res.Steps, SysStep{ID: "dism", Name: "Componentes antigos do Windows (DISM)", OK: r.OK, Note: r.Msg})
	}
	res.FreeAfter, _ = diskFree(env.sysRoot)
	res.Freed = res.FreeAfter - res.FreeBefore
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

func volumeCacheExists(h string) bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, volumeCaches+`\`+h, registry.READ)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func makeLogDir(root, name string) (string, error) {
	dir := filepath.Join(root, time.Now().Format("20060102-150405")+"-"+name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("não foi possível criar a pasta do registro da operação: %v", err)
	}
	return dir, nil
}

const psResultHelpers = `$ErrorActionPreference = 'Stop'
$res = New-Object System.Collections.ArrayList
function Add-Res($id, $ok, $msg, $extra) { [void]$res.Add([pscustomobject]@{ id = $id; ok = [bool]$ok; msg = [string]$msg; backup = [string]$extra }) }
function Save-Res($file) { ConvertTo-Json -InputObject @($res) -Depth 3 | Set-Content -LiteralPath $file -Encoding UTF8 }
`

func buildSysCleanupScript(handlers []string, dism bool, dir, resultFile string) string {
	var b strings.Builder
	b.WriteString(psResultHelpers)
	fmt.Fprintf(&b, "$out = %s\n$log = %s\n", psq(resultFile), psq(filepath.Join(dir, "saida.txt")))
	fmt.Fprintf(&b, "$base = 'HKLM:\\%s'\n$flag = %s\n", volumeCaches, psq(cleanmgrFlag))
	list := make([]string, len(handlers))
	for i, h := range handlers {
		list[i] = psq(h)
	}
	fmt.Fprintf(&b, "$handlers = @(%s)\n", strings.Join(list, ", "))
	b.WriteString(`if ($handlers.Count -gt 0) {
  try {
    foreach ($h in $handlers) { New-ItemProperty -LiteralPath (Join-Path $base $h) -Name $flag -PropertyType DWord -Value 2 -Force | Out-Null }
    $p = Start-Process -FilePath (Join-Path $env:WINDIR 'System32\cleanmgr.exe') -ArgumentList '/sagerun:` + cleanmgrRun + `' -PassThru -Wait
    Add-Res 'cleanmgr' $true '' ''
  } catch { Add-Res 'cleanmgr' $false $_.Exception.Message '' }
  finally {
    foreach ($k in Get-ChildItem -LiteralPath $base -ErrorAction SilentlyContinue) { Remove-ItemProperty -LiteralPath $k.PSPath -Name $flag -ErrorAction SilentlyContinue }
  }
}
`)
	if dism {
		b.WriteString(`try {
  $o = & (Join-Path $env:WINDIR 'System32\Dism.exe') /Online /Cleanup-Image /StartComponentCleanup /NoRestart 2>&1 | Out-String
  $o | Set-Content -LiteralPath $log -Encoding UTF8
  if ($LASTEXITCODE -eq 0) { Add-Res 'dism' $true '' '' }
  elseif ($LASTEXITCODE -eq 3010) { Add-Res 'dism' $true 'Concluído; o Windows pede para reiniciar.' '' }
  else { Add-Res 'dism' $false ("O DISM terminou com o código " + $LASTEXITCODE + ". Detalhes em saida.txt.") '' }
} catch { Add-Res 'dism' $false $_.Exception.Message '' }
`)
	}
	b.WriteString("Save-Res $out\n")
	return b.String()
}

// ---------- discos virtuais ----------

// dockerRunning: o Docker Desktop religa a máquina virtual sozinho, então
// ele precisa estar fechado para compactar.
func dockerRunning() bool {
	for _, n := range []string{"Docker Desktop.exe", "com.docker.backend.exe"} {
		out, err := hiddenCmd(context.Background(), "tasklist.exe", "/FI", "IMAGENAME eq "+n, "/NH", "/FO", "CSV").Output()
		if err == nil && strings.Contains(strings.ToLower(string(out)), strings.ToLower(n)) {
			return true
		}
	}
	return false
}

func wslExe() string {
	wd, err := windows.GetSystemDirectory()
	if err != nil {
		return "wsl.exe"
	}
	return filepath.Join(wd, "wsl.exe")
}

// CompactDisks desliga o WSL e compacta os discos virtuais escolhidos com o
// diskpart do Windows (pede administrador). Nenhum arquivo dentro do Linux é
// apagado: só o espaço já livre volta para o Windows.
func CompactDisks(ctx context.Context, ids []string, logRoot string) (SysResult, error) {
	start := time.Now()
	env := defaultSysEnv()
	byID := map[string]Consumer{}
	for _, c := range listConsumers(ctx, env) {
		byID[c.ID] = c
	}
	var disks []Consumer
	for _, id := range ids {
		c, ok := byID[id]
		if !ok || (c.Kind != "wsl" && c.Kind != "docker") || !strings.EqualFold(filepath.Ext(c.Path), ".vhdx") {
			return SysResult{}, errors.New("disco virtual não encontrado; atualize a lista")
		}
		disks = append(disks, c)
	}
	if len(disks) == 0 {
		return SysResult{}, errors.New("nenhum disco escolhido")
	}
	if dockerRunning() {
		return SysResult{}, errors.New("feche o Docker Desktop antes (ícone da baleia na bandeja › Quit Docker Desktop); ele religa o Linux sozinho e impede a compactação")
	}
	dir, err := makeLogDir(logRoot, "compactar-discos")
	if err != nil {
		return SysResult{}, err
	}
	res := SysResult{LogDir: dir}
	res.FreeBefore, _ = diskFree(env.sysRoot)

	// 1) avisa o Linux quais blocos estão livres (melhora muito a compactação)
	for _, d := range disks {
		if d.Kind != "wsl" {
			continue
		}
		name := strings.TrimPrefix(d.Name, "Linux (WSL) — ")
		c, cancel := context.WithTimeout(ctx, 3*time.Minute)
		_ = hiddenCmd(c, wslExe(), "-d", name, "-u", "root", "-e", "fstrim", "-a").Run()
		cancel()
	}
	// 2) desliga o WSL
	c, cancel := context.WithTimeout(ctx, 2*time.Minute)
	err = hiddenCmd(c, wslExe(), "--shutdown").Run()
	cancel()
	if err != nil {
		return res, fmt.Errorf("não foi possível desligar o WSL: %v", err)
	}
	time.Sleep(3 * time.Second)

	// 3) compacta com o diskpart (administrador)
	script := filepath.Join(dir, "compactar.ps1")
	resultFile := filepath.Join(dir, "resultado.json")
	if err := writeScript(script, buildCompactScript(disks, dir, resultFile)); err != nil {
		return res, err
	}
	if err := runPowerShellFileFor(script, true, 120*time.Minute, "a compactação"); err != nil {
		return res, err
	}
	results, err := readScriptResults(resultFile)
	if err != nil {
		return res, err
	}
	for _, d := range disks {
		r := results[d.ID]
		st := SysStep{ID: d.ID, Name: d.Name, OK: r.OK, Note: r.Msg, Before: d.Size}
		if fi, err := os.Stat(d.Path); err == nil {
			st.After = fi.Size()
		}
		res.Steps = append(res.Steps, st)
	}
	res.FreeAfter, _ = diskFree(env.sysRoot)
	res.Freed = res.FreeAfter - res.FreeBefore
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

func buildCompactScript(disks []Consumer, dir, resultFile string) string {
	var b strings.Builder
	b.WriteString(psResultHelpers)
	fmt.Fprintf(&b, "$out = %s\n", psq(resultFile))
	for i, d := range disks {
		dp := filepath.Join(dir, fmt.Sprintf("diskpart-%d.txt", i+1))
		log := filepath.Join(dir, fmt.Sprintf("saida-%d.txt", i+1))
		fmt.Fprintf(&b, `try {
  $vd = %s
  if (-not (Test-Path -LiteralPath $vd)) { throw 'O disco virtual não existe mais.' }
  Set-Content -LiteralPath %s -Encoding ASCII -Value @("select vdisk file=""$vd""", 'attach vdisk readonly', 'compact vdisk', 'detach vdisk', 'exit')
  $o = & (Join-Path $env:WINDIR 'System32\diskpart.exe') /s %s 2>&1 | Out-String
  $o | Set-Content -LiteralPath %s -Encoding UTF8
  if ($LASTEXITCODE -ne 0) {
    & (Join-Path $env:WINDIR 'System32\diskpart.exe') /s %s | Out-Null
    throw ("O diskpart terminou com o código " + $LASTEXITCODE + "; detalhes em " + (Split-Path -Leaf %s) + ". Se o disco estiver em uso, feche o Docker Desktop e o terminal do Linux.")
  }
  Add-Res %s $true '' ''
} catch { Add-Res %s $false $_.Exception.Message '' }
`, psq(d.Path), psq(dp), psq(dp), psq(log), psq(dp), psq(log), psq(d.ID), psq(d.ID))
	}
	b.WriteString("Save-Res $out\n")
	return b.String()
}

// DockerPrune roda "docker system prune" (contêineres parados, redes sem uso,
// imagens soltas e cache de build). Com all, também imagens sem contêiner.
// Volumes nunca são apagados.
func DockerPrune(ctx context.Context, all bool) (string, error) {
	exe := dockerExe()
	if exe == "" {
		return "", errors.New("o comando docker não foi encontrado")
	}
	args := []string{"system", "prune", "-f"}
	if all {
		args = append(args, "-a")
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	out, err := hiddenCmd(c, exe, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if strings.Contains(text, "daemon") || strings.Contains(text, "pipe") {
			return "", errors.New("o Docker Desktop está fechado; abra-o e tente de novo")
		}
		return "", fmt.Errorf("o Docker não conseguiu limpar: %s", lastLine(text))
	}
	if m := regexp.MustCompile(`Total reclaimed space:\s*(.+)`).FindStringSubmatch(text); m != nil {
		return strings.TrimSpace(m[1]), nil
	}
	return "0B", nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// SetHibernation usa o powercfg do Windows (pede administrador).
// mode: off | reduced | full.
func SetHibernation(mode string) error {
	var params string
	switch mode {
	case "off":
		params = "/hibernate off"
	case "reduced":
		params = "/hibernate /type reduced"
	case "full":
		params = "/hibernate on"
	default:
		return errors.New("opção inválida")
	}
	wd, _ := windows.GetSystemDirectory()
	pc := filepath.Join(wd, "powercfg.exe")
	if mode == "full" {
		// religa e volta ao tipo completo num só aviso de administrador
		params = "/c \"" + pc + " /hibernate on && " + pc + " /hibernate /type full\""
		pc = filepath.Join(wd, "cmd.exe")
	}
	code, err := shellExecuteWait("runas", pc, params, 2*time.Minute)
	if err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("a alteração foi cancelada no aviso de administrador do Windows; nada mudou")
		}
		return fmt.Errorf("não foi possível pedir permissão de administrador: %v", err)
	}
	if code != 0 {
		return fmt.Errorf("o powercfg terminou com o código %d", code)
	}
	if got := hiberState(); got != mode {
		return fmt.Errorf("o Windows não aplicou a alteração (estado atual: %s)", got)
	}
	return nil
}
