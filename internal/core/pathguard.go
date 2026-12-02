package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Guard concentra as regras que limitam onde o aplicativo pode modificar arquivos.
type Guard struct {
	windowsDir   string
	profile      string
	forbiddenSub []string    // a pasta e tudo abaixo dela
	appData      string      // pasta de dados do próprio Raio-X (e tudo abaixo dela)
	prot         *Protection // pastas críticas do Windows (nil = as deste computador)
}

// protection devolve a proteção das pastas críticas usada por este Guard.
func (g *Guard) protection() *Protection {
	if g != nil && g.prot != nil {
		return g.prot
	}
	return SystemProtection()
}

// Critical diz se o caminho fica em uma pasta crítica do Windows e devolve o
// motivo ("" quando não fica). Serve para marcar itens nas listas.
func (g *Guard) Critical(path string) string {
	if d, ok := g.protection().Find(path); ok {
		return d.Label + ": " + d.Why
	}
	return ""
}

// ProtectAppData bloqueia a pasta de dados do Raio-X: organizar ou limpar
// ali estragaria o histórico, o Desfazer e as cópias de segurança.
func (g *Guard) ProtectAppData(dir string) {
	if dir != "" {
		g.appData = filepath.Clean(dir)
	}
}

// NewGuard monta as regras a partir da sessão atual do Windows.
func NewGuard() *Guard {
	g := &Guard{}
	if wd, err := windows.GetWindowsDirectory(); err == nil {
		g.windowsDir = filepath.Clean(wd)
	} else {
		g.windowsDir = filepath.Clean(os.Getenv("WINDIR"))
	}
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Profile, 0); err == nil {
		g.profile = filepath.Clean(p)
	} else if h, err := os.UserHomeDir(); err == nil {
		g.profile = filepath.Clean(h)
	}
	g.forbiddenSub = append(g.forbiddenSub, g.windowsDir)
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramData} {
		if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
			g.forbiddenSub = append(g.forbiddenSub, filepath.Clean(p))
		}
	}
	return g
}

// ErrAccessDenied é devolvido quando o Windows nega acesso à pasta escolhida.
var ErrAccessDenied = errors.New("acesso negado")

// AccessDeniedMessage explica ao usuário por que a operação foi encerrada.
func AccessDeniedMessage(path string) string {
	return fmt.Sprintf("O Windows negou acesso a \"%s\" para o seu usuário. O aplicativo usa somente as permissões da sua sessão do Windows e não tenta contorná-las; a operação sobre esta pasta foi encerrada. Se precisar analisá-la, ajuste as permissões nas Propriedades da pasta (guia Segurança) ou escolha outra pasta.", path)
}

// NormalizePath valida a forma do caminho e devolve sua versão limpa.
func NormalizePath(p string) (string, error) {
	p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
	if p == "" {
		return "", errors.New("informe um caminho")
	}
	p = strings.ReplaceAll(p, "/", `\`)
	if strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `\\.\`) {
		return "", errors.New("caminhos de dispositivo (\\\\?\\ ou \\\\.\\) não são aceitos")
	}
	if len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("use um caminho completo, por exemplo D:\\Projetos")
	}
	p = filepath.Clean(p)
	vol := filepath.VolumeName(p)
	if strings.Contains(p[len(vol):], ":") {
		return "", errors.New("o caminho contém \":\" fora da letra da unidade (fluxos alternativos não são aceitos)")
	}
	return p, nil
}

// IsDriveRoot indica a raiz de uma unidade (C:\) ou de um compartilhamento.
func IsDriveRoot(p string) bool {
	vol := filepath.VolumeName(p)
	rest := strings.Trim(p[len(vol):], `\`)
	return rest == ""
}

func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// IsWithin indica se child está dentro de parent (ou é igual, se allowEqual).
func IsWithin(parent, child string, allowEqual bool) bool {
	if parent == "" || child == "" {
		return false
	}
	if samePath(parent, child) {
		return allowEqual
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, `..\`) {
		return false
	}
	return true
}

// ValidateReadFolder verifica uma pasta para diagnóstico em modo de leitura.
func (g *Guard) ValidateReadFolder(p string) (string, error) {
	n, err := NormalizePath(p)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(n)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return "", fmt.Errorf("%w: %s", ErrAccessDenied, AccessDeniedMessage(n))
		}
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("a pasta \"%s\" não existe", n)
		}
		return "", fmt.Errorf("não foi possível abrir \"%s\": %v", n, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("\"%s\" não é uma pasta", n)
	}
	f, err := os.Open(n)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return "", fmt.Errorf("%w: %s", ErrAccessDenied, AccessDeniedMessage(n))
		}
		return "", err
	}
	_, err = f.ReadDir(1)
	f.Close()
	if err != nil && errors.Is(err, fs.ErrPermission) {
		return "", fmt.Errorf("%w: %s", ErrAccessDenied, AccessDeniedMessage(n))
	}
	return n, nil
}

// ValidateWorkFolder verifica se a pasta pode receber movimentações e envios à
// Lixeira. Recusa a raiz do disco, a pasta do Windows e subpastas, a pasta de
// perfil inteira (e suas ancestrais), além de Arquivos de Programas e
// ProgramData.
func (g *Guard) ValidateWorkFolder(p string) (string, error) {
	n, err := g.ValidateReadFolder(p)
	if err != nil {
		return "", err
	}
	fi, err := os.Lstat(n)
	if err != nil {
		return "", err
	}
	if isLinkLike(fi) {
		return "", fmt.Errorf("\"%s\" é um link simbólico, junction ou ponto de montagem; escolha a pasta real", n)
	}
	candidates := []string{n}
	if real, err := finalPath(n); err == nil && !samePath(real, n) {
		candidates = append(candidates, filepath.Clean(real))
	}
	for _, c := range candidates {
		if err := g.checkForbidden(c); err != nil {
			return "", err
		}
	}
	return n, nil
}

func (g *Guard) checkForbidden(n string) error {
	// Pastas críticas do Windows vêm primeiro, com o motivo próprio delas
	// (inclusive as que ficam fora da pasta do Windows, como Package Cache,
	// System Volume Information e Recovery).
	if d, ok := g.protection().Find(n); ok {
		return &ProtectedError{Path: n, Dir: d}
	}
	if IsDriveRoot(n) {
		return fmt.Errorf("a raiz da unidade (%s) só pode ser analisada em modo de leitura. Para mover arquivos ou enviar itens à Lixeira, escolha uma pasta de trabalho específica, como D:\\Projetos.", n)
	}
	if g.windowsDir != "" && IsWithin(g.windowsDir, n, true) {
		return fmt.Errorf("a pasta do Windows (%s) e suas subpastas são protegidas; nada pode ser movido ou enviado à Lixeira nelas.", g.windowsDir)
	}
	if g.profile != "" && samePath(g.profile, n) {
		return fmt.Errorf("a pasta de perfil inteira (%s) não pode ser usada como pasta de trabalho. Escolha uma subpasta, como Downloads ou Documentos\\Projetos.", g.profile)
	}
	if g.profile != "" && IsWithin(n, g.profile, false) {
		return fmt.Errorf("%s contém a sua pasta de perfil inteira (%s), por isso não pode ser usada como pasta de trabalho. Escolha uma subpasta do perfil, como Downloads ou Documentos\\Projetos.", n, g.profile)
	}
	for _, f := range g.forbiddenSub {
		if f != "" && IsWithin(f, n, true) {
			return fmt.Errorf("a pasta do sistema \"%s\" e suas subpastas são protegidas contra modificações.", f)
		}
	}
	if g.appData != "" && IsWithin(g.appData, n, true) {
		return fmt.Errorf("a pasta de dados do Raio-X (%s) guarda o histórico, o Desfazer e as cópias de segurança; nada pode ser movido ou enviado à Lixeira nela.", g.appData)
	}
	// uma pasta de cima que contenha uma pasta crítica também fica de fora
	return g.protection().CheckPath(n)
}

// EnsureInside confirma que target fica dentro de root e que nenhum componente
// existente entre root e target é link, junction ou ponto de montagem.
func EnsureInside(root, target string) error {
	t, err := NormalizePath(target)
	if err != nil {
		return err
	}
	if !IsWithin(root, t, false) {
		return fmt.Errorf("\"%s\" fica fora da pasta de trabalho \"%s\"", t, root)
	}
	rel, _ := filepath.Rel(root, t)
	parts := strings.Split(rel, `\`)
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // o restante ainda não existe
			}
			return err
		}
		if isLinkLike(fi) {
			return fmt.Errorf("\"%s\" é um link, junction ou ponto de montagem; a operação foi bloqueada", cur)
		}
		if i < len(parts)-1 && !fi.IsDir() {
			return fmt.Errorf("\"%s\" não é uma pasta", cur)
		}
	}
	return nil
}

// reservedNames são os nomes de dispositivo do Windows (com ou sem extensão):
// CON, PRN, AUX, NUL, CONIN$, CONOUT$ e COM/LPT com 0-9 ou ¹ ² ³.
var reservedNames = func() map[string]bool {
	m := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}
	for _, p := range []string{"COM", "LPT"} {
		for _, d := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
			m[p+d] = true
		}
	}
	return m
}()

// ValidateRelative confere um destino relativo digitado pelo usuário.
func ValidateRelative(rel string) (string, error) {
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "/", `\`))
	rel = strings.Trim(rel, `\`)
	if rel == "" {
		return "", errors.New("destino vazio")
	}
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || strings.HasPrefix(rel, `\`) {
		return "", errors.New("use um destino relativo à pasta de trabalho, como Boletos\\arquivo.pdf")
	}
	parts := strings.Split(rel, `\`)
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("o destino não pode conter \".\" ou \"..\"")
		}
		if strings.ContainsAny(part, `<>:"|?*`) {
			return "", fmt.Errorf("\"%s\" contém caracteres não permitidos pelo Windows (< > : \" | ? *)", part)
		}
		for _, r := range part {
			if r < 32 {
				return "", errors.New("o destino contém caracteres de controle")
			}
		}
		if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return "", fmt.Errorf("\"%s\" não pode terminar com espaço ou ponto", part)
		}
		base := strings.ToUpper(strings.TrimSpace(strings.SplitN(part, ".", 2)[0]))
		if reservedNames[base] {
			return "", fmt.Errorf("\"%s\" é um nome reservado do Windows", part)
		}
		if len(part) > 255 {
			return "", errors.New("nome muito longo")
		}
	}
	return filepath.Join(parts...), nil
}
