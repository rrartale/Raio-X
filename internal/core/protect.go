package core

// Proteção central das pastas críticas do Windows.
//
// Estas pastas guardam o que o Windows precisa para reparar, atualizar e
// desinstalar programas e a si mesmo. Elas continuam aparecendo nas análises
// de espaço, mas nenhuma função do Raio-X apaga, move ou manda para a Lixeira
// algo que esteja nelas, nem uma pasta de cima que as contenha. A confirmação
// do usuário não muda isso: a recusa acontece no ponto mais baixo, logo antes
// de cada chamada ao Windows (shellRecycle, shellRecycleMany, moveNoReplace) e
// de novo dentro dos scripts que rodam com administrador.
//
// As regras ficam só aqui. As telas e as buscas consultam este serviço (pelo
// Guard) para mostrar o item como protegido e deixá-lo fora da seleção.

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
)

// ErrProtected marca toda recusa feita por esta proteção (errors.Is).
var ErrProtected = errors.New("pasta crítica do Windows")

// CriticalDir é uma pasta crítica do Windows.
type CriticalDir struct {
	ID    string `json:"id"`
	Path  string `json:"path"`  // caminho real neste computador
	Label string `json:"label"` // nome curto
	Why   string `json:"why"`   // por que não se mexe nela
	// AnyVolume: a pasta existe com este nome na raiz de toda unidade
	// (Path traz a da unidade do Windows, só para exibição).
	AnyVolume bool `json:"anyVolume"`

	name string // nome na raiz da unidade, quando AnyVolume
}

// ProtectedError explica uma recusa.
type ProtectedError struct {
	Path string
	Dir  CriticalDir
	// Indirect: o caminho não fica dentro da pasta crítica, mas a contém.
	Indirect bool
	// Unresolved: não deu para conferir o caminho real; recusado por segurança.
	Unresolved bool
	cause      error
}

func (e *ProtectedError) Error() string {
	switch {
	case e.Unresolved:
		return fmt.Sprintf("não foi possível conferir o caminho real de \"%s\" (%v); por segurança, o item foi preservado.", e.Path, e.cause)
	case e.Indirect:
		return fmt.Sprintf("\"%s\" contém uma pasta crítica do Windows (%s: %s). O Raio-X não apaga nem move essa pasta, nem com confirmação.", e.Path, e.Dir.Label, e.Dir.Path)
	default:
		return fmt.Sprintf("\"%s\" fica em uma pasta crítica do Windows (%s: %s). O Raio-X não apaga nem move nada ali, nem com confirmação.", e.Path, e.Dir.Label, e.Dir.Path)
	}
}

func (e *ProtectedError) Unwrap() error { return ErrProtected }

// Protection guarda a lista de pastas críticas e responde às consultas.
type Protection struct {
	dirs []CriticalDir
	// resolve devolve o caminho real (links, junctions e nomes curtos
	// resolvidos). Trocado nos testes.
	resolve func(string) (string, error)
}

// NewProtection monta a lista a partir do Windows em execução, sem supor que
// ele esteja na unidade C:.
func NewProtection() *Protection {
	win, err := windows.GetWindowsDirectory()
	if err != nil || win == "" {
		win = `C:\Windows`
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil || sys == "" {
		sys = filepath.Join(win, "System32")
	}
	data, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil || data == "" {
		data = filepath.VolumeName(win) + `\ProgramData`
	}
	return newProtectionAt(win, sys, data)
}

// newProtectionAt monta a lista para as pastas informadas (também usado nos
// testes, com pastas temporárias ou com o Windows em outra unidade).
func newProtectionAt(windowsDir, systemDir, programData string) *Protection {
	win := filepath.Clean(windowsDir)
	sys := filepath.Clean(systemDir)
	drive := filepath.VolumeName(win)
	p := &Protection{resolve: realPath}
	p.dirs = []CriticalDir{
		{ID: "installer", Path: filepath.Join(win, "Installer"), Label: "Cache do Windows Installer",
			Why: "Guarda os instaladores (MSI) e as atualizações (MSP) que o Windows usa para reparar, atualizar e desinstalar programas. Apagar um arquivo daqui pode impedir a desinstalação ou a atualização de um programa."},
		{ID: "winsxs", Path: filepath.Join(win, "WinSxS"), Label: "Repositório de componentes (WinSxS)",
			Why: "Guarda os componentes do próprio Windows. Só as ferramentas oficiais (Limpeza de Disco e DISM) podem reduzir esta pasta."},
		{ID: "system32", Path: sys, Label: "System32",
			Why: "Programas e bibliotecas essenciais do Windows."},
		{ID: "syswow64", Path: filepath.Join(win, "SysWOW64"), Label: "SysWOW64",
			Why: "Programas e bibliotecas essenciais do Windows para aplicativos de 32 bits."},
		{ID: "servicing", Path: filepath.Join(win, "servicing"), Label: "Manutenção do Windows (servicing)",
			Why: "Pacotes e registros que o Windows usa para instalar e remover atualizações."},
		{ID: "driverstore", Path: filepath.Join(sys, "DriverStore"), Label: "Repositório de drivers (DriverStore)",
			Why: "Cópia de todos os drivers instalados. O Windows usa esta pasta para reinstalar e reverter drivers."},
		{ID: "packagecache", Path: filepath.Join(filepath.Clean(programData), "Package Cache"), Label: "Package Cache",
			Why: "Instaladores guardados por programas como Visual Studio, .NET e Visual C++ para reparo e desinstalação."},
		{ID: "svi", Path: drive + `\System Volume Information`, Label: "System Volume Information", AnyVolume: true, name: "System Volume Information",
			Why: "Pontos de restauração, cópias de sombra e dados internos de cada unidade."},
		{ID: "recovery", Path: drive + `\Recovery`, Label: "Recuperação do Windows (Recovery)",
			Why: "Ambiente de recuperação usado para consertar o Windows quando ele não inicia."},
	}
	return p
}

var (
	protMu   sync.RWMutex
	protInst *Protection
)

// SystemProtection devolve a proteção deste computador (montada uma vez).
func SystemProtection() *Protection {
	protMu.RLock()
	p := protInst
	protMu.RUnlock()
	if p != nil {
		return p
	}
	protMu.Lock()
	defer protMu.Unlock()
	if protInst == nil {
		protInst = NewProtection()
	}
	return protInst
}

// swapProtection troca a proteção em uso e devolve a função que a restaura
// (somente para os testes).
func swapProtection(p *Protection) (restore func()) {
	protMu.Lock()
	old := protInst
	protInst = p
	protMu.Unlock()
	return func() {
		protMu.Lock()
		protInst = old
		protMu.Unlock()
	}
}

// Dirs devolve a lista de pastas críticas (cópia).
func (p *Protection) Dirs() []CriticalDir { return append([]CriticalDir(nil), p.dirs...) }

// protectNorm deixa o caminho na forma em que é comparado: sem os prefixos de
// dispositivo, com "\", sem ".." e sem os pontos e espaços finais que o
// Windows ignora em cada nome ("Installer." é a mesma pasta que "Installer").
// Devolve ok=false quando o caminho não é de uma unidade nem de um
// compartilhamento (por exemplo \\?\GLOBALROOT\…): nesse caso só o caminho
// real pode dizer onde ele fica.
func protectNorm(path string) (string, bool) {
	s := strings.TrimSpace(strings.Trim(strings.TrimSpace(path), `"`))
	s = strings.ReplaceAll(s, "/", `\`)
	up := strings.ToUpper(s)
	switch {
	case strings.HasPrefix(up, `\\?\UNC\`), strings.HasPrefix(up, `\\.\UNC\`), strings.HasPrefix(up, `\??\UNC\`):
		s = `\\` + s[8:]
	case strings.HasPrefix(s, `\\?\`), strings.HasPrefix(s, `\\.\`), strings.HasPrefix(s, `\??\`):
		s = s[4:]
	}
	vol := filepath.VolumeName(s)
	if vol == "" || (len(vol) == 2 && vol[1] != ':') {
		return "", false
	}
	if len(vol) == 2 && !((vol[0] >= 'a' && vol[0] <= 'z') || (vol[0] >= 'A' && vol[0] <= 'Z')) {
		return "", false
	}
	rest := s[len(vol):]
	var parts []string
	for _, part := range strings.Split(rest, `\`) {
		// fluxo alternativo ("nome:fluxo" ou "nome::$DATA"): vale o nome
		if i := strings.IndexByte(part, ':'); i >= 0 {
			part = part[:i]
		}
		if part != "." && part != ".." {
			part = strings.TrimRight(part, ". ")
		}
		if part == "" {
			continue
		}
		parts = append(parts, part)
	}
	return filepath.Clean(vol + `\` + strings.Join(parts, `\`)), true
}

// inside procura a pasta crítica que contém o caminho (já normalizado).
func (p *Protection) inside(n string) (CriticalDir, bool) {
	for _, d := range p.dirs {
		if d.AnyVolume {
			vol := filepath.VolumeName(n)
			if IsWithin(vol+`\`+d.name, n, true) {
				d.Path = vol + `\` + d.name
				return d, true
			}
			continue
		}
		if IsWithin(d.Path, n, true) {
			return d, true
		}
	}
	return CriticalDir{}, false
}

// holds procura a pasta crítica que fica dentro do caminho (já normalizado):
// apagar o caminho apagaria a pasta crítica junto.
func (p *Protection) holds(n string) (CriticalDir, bool) {
	for _, d := range p.dirs {
		if d.AnyVolume {
			if IsDriveRoot(n) {
				d.Path = filepath.VolumeName(n) + `\` + d.name
				return d, true
			}
			continue
		}
		if IsWithin(n, d.Path, false) {
			return d, true
		}
	}
	return CriticalDir{}, false
}

// Find diz se o caminho fica em uma pasta crítica (ou é uma delas), olhando
// só o texto do caminho. É rápido e serve para marcar os itens nas listas; a
// conferência que vale para apagar ou mover é a CheckModify.
func (p *Protection) Find(path string) (CriticalDir, bool) {
	n, ok := protectNorm(path)
	if !ok {
		return CriticalDir{}, false
	}
	return p.inside(n)
}

// Holds diz se o caminho contém uma pasta crítica (olhando só o texto).
func (p *Protection) Holds(path string) (CriticalDir, bool) {
	n, ok := protectNorm(path)
	if !ok {
		return CriticalDir{}, false
	}
	return p.holds(n)
}

// CheckPath recusa o caminho que fica em uma pasta crítica ou que contém uma,
// olhando só o texto do caminho (sem consultar o disco).
func (p *Protection) CheckPath(path string) error {
	n, ok := protectNorm(path)
	if !ok {
		return nil
	}
	return p.checkNorm(path, n)
}

func (p *Protection) checkNorm(orig, n string) error {
	if d, ok := p.inside(n); ok {
		return &ProtectedError{Path: orig, Dir: d}
	}
	if d, ok := p.holds(n); ok {
		return &ProtectedError{Path: orig, Dir: d, Indirect: true}
	}
	return nil
}

// CheckModify é a conferência feita logo antes de apagar, mover ou mandar algo
// para a Lixeira. Além do texto do caminho, confere o caminho real: assim um
// link, uma junction, um nome curto (INSTAL~1) ou outra forma de escrever a
// mesma pasta não escapam. Se o caminho real não puder ser lido, recusa.
func (p *Protection) CheckModify(path string) error {
	n, ok := protectNorm(path)
	if ok {
		if err := p.checkNorm(path, n); err != nil {
			return err
		}
	}
	real, err := p.resolve(path)
	if err != nil {
		return &ProtectedError{Path: path, Unresolved: true, cause: err}
	}
	rn, rok := protectNorm(real)
	if !rok {
		return &ProtectedError{Path: path, Unresolved: true, cause: errors.New("o caminho real não é de uma unidade")}
	}
	return p.checkNorm(path, rn)
}

// realPath resolve o caminho real. Se o item ainda não existe, resolve a
// pasta existente mais próxima e junta o resto.
func realPath(path string) (string, error) {
	cur := path
	var rest []string
	for {
		r, err := finalPath(cur)
		if err == nil {
			for i := len(rest) - 1; i >= 0; i-- {
				r = filepath.Join(r, rest[i])
			}
			return r, nil
		}
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, windows.ERROR_PATH_NOT_FOUND) && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) && !errors.Is(err, windows.ERROR_INVALID_NAME) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur || parent == "." || parent == "" {
			return "", err
		}
		rest = append(rest, filepath.Base(cur))
		cur = parent
	}
}

// guardModify confere um caminho na proteção deste computador.
func guardModify(path string) error { return SystemProtection().CheckModify(path) }

// IsProtectedErr diz se o erro veio da proteção de pastas críticas.
func IsProtectedErr(err error) bool { return errors.Is(err, ErrProtected) }

// ---------- scripts com administrador ----------

// psProtectFns gera as funções do PowerShell que repetem a conferência dentro
// dos scripts (inclusive os que rodam como administrador): Test-RxProtected
// diz se o caminho fica em uma pasta crítica, contém uma, ou passa por um
// link; Send-RxBin manda um arquivo para a Lixeira só depois dessa conferência.
func psProtectFns(p *Protection) string {
	var fixed, names []string
	for _, d := range p.dirs {
		if d.AnyVolume {
			names = append(names, psq(strings.ToLower(d.name)))
			continue
		}
		fixed = append(fixed, psq(strings.ToLower(filepath.Clean(d.Path))))
	}
	return "$rxCritical = @(" + strings.Join(fixed, ", ") + ")\n" +
		"$rxRootNames = @(" + strings.Join(names, ", ") + ")\n" +
		`function Test-RxProtected([string]$p) {
  try { $full = [IO.Path]::GetFullPath($p) } catch { return $true }
  $n = $full.TrimEnd('\').ToLowerInvariant()
  foreach ($d in $rxCritical) { if ($n -eq $d -or $n.StartsWith($d + '\') -or $d.StartsWith($n + '\')) { return $true } }
  $root = ([IO.Path]::GetPathRoot($full)).TrimEnd('\').ToLowerInvariant()
  if ($n.Length -le $root.Length) { return $true }
  $first = $n.Substring($root.Length).TrimStart('\').Split('\')[0]
  if ($rxRootNames -contains $first) { return $true }
  $cur = $full
  while ($cur -and $cur.TrimEnd('\').Length -gt $root.Length) {
    try {
      $it = Get-Item -LiteralPath $cur -Force -ErrorAction Stop
      if (($it.Attributes -band [IO.FileAttributes]::ReparsePoint) -and $it.LinkType) { return $true }
    } catch {}
    $cur = [IO.Path]::GetDirectoryName($cur)
  }
  return $false
}
function Send-RxBin([string]$p) {
  if (Test-RxProtected $p) { throw 'O item fica em uma pasta crítica do Windows ou o caminho passa por um link; ele foi preservado.' }
  Add-Type -AssemblyName Microsoft.VisualBasic
  [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($p, 'OnlyErrorDialogs', 'SendToRecycleBin')
}
`
}
