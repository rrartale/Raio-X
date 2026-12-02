package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Limpeza de registro órfão: um programa apagado sem passar pelo desinstalador
// deixa a entrada em Aplicativos, chaves do instalador, serviços e atalhos
// apontando para uma pasta que não existe mais. O plano é montado somente
// com leitura; a execução faz cópia .reg de cada chave antes de apagar, manda
// atalhos para a Lixeira e pede administrador (UAC) só quando algum item exige.

// OrphanItem é um item que a limpeza vai remover.
type OrphanItem struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // uninstall | regkey | service | shortcut | folder
	Path   string `json:"path"`
	Detail string `json:"detail"`
	Admin  bool   `json:"admin"`

	reg     regLoc // chaves e serviços
	service string // nome do serviço
}

// OrphanPlan é o que será feito, mostrado antes da confirmação.
type OrphanPlan struct {
	AppID      string       `json:"appId"`
	Name       string       `json:"name"`
	Dirs       []string     `json:"dirs"` // pastas que não existem mais
	Items      []OrphanItem `json:"items"`
	NeedsAdmin bool         `json:"needsAdmin"`
	Kept       []string     `json:"kept"` // dados do programa que não são tocados
}

// OrphanOutcome é o resultado de um item.
type OrphanOutcome struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Status string `json:"status"` // removed | kept | failed
	Note   string `json:"note"`
	Backup string `json:"backup"`
}

// OrphanResult resume a limpeza.
type OrphanResult struct {
	Removed   int             `json:"removed"`
	Failed    int             `json:"failed"`
	BackupDir string          `json:"backupDir"`
	OpID      string          `json:"opId"`
	Items     []OrphanOutcome `json:"items"`
}

// regLoc localiza uma chave do registro.
type regLoc struct {
	root   registry.Key
	access uint32
	sub    string
}

// display devolve o caminho como o Regedit mostra (HKLM\..., HKCU\...).
func (r regLoc) display() string {
	if r.root == registry.CURRENT_USER {
		return `HKCU\` + r.sub
	}
	if r.access == registry.WOW64_32KEY && strings.HasPrefix(strings.ToUpper(r.sub), `SOFTWARE\`) && !strings.HasPrefix(strings.ToUpper(r.sub), `SOFTWARE\WOW6432NODE\`) {
		return `HKLM\SOFTWARE\WOW6432Node\` + r.sub[len(`SOFTWARE\`):]
	}
	return `HKLM\` + r.sub
}

// forScript devolve o caminho para o reg.exe; as chaves do usuário usam
// HKU\<SID>, que continua certo mesmo se o UAC for aprovado por outra conta.
func (r regLoc) forScript(sid string) string {
	d := r.display()
	if r.root == registry.CURRENT_USER && sid != "" {
		return `HKU\` + sid + d[len(`HKCU`):]
	}
	return d
}

func (r regLoc) exists() bool {
	k, err := registry.OpenKey(r.root, r.sub, registry.READ|r.access)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// regLocFromDisplay converte HKLM\... / HKCU\... (64 bits) em regLoc.
func regLocFromDisplay(p string) (regLoc, bool) {
	switch {
	case strings.HasPrefix(strings.ToUpper(p), `HKLM\`):
		return regLoc{registry.LOCAL_MACHINE, registry.WOW64_64KEY, p[5:]}, true
	case strings.HasPrefix(strings.ToUpper(p), `HKCU\`):
		return regLoc{registry.CURRENT_USER, 0, p[5:]}, true
	}
	return regLoc{}, false
}

// orphanEnv são os lugares consultados (trocados nos testes).
type orphanEnv struct {
	software  []regRoot      // raízes com SOFTWARE\<programa>
	softSub   string         // normalmente "SOFTWARE"
	services  string         // chave dos serviços ("" = não procura)
	shortcuts []leftoverRoot // pastas de atalhos
	kept      []string       // pastas de dados (só informativo)
	profile   string
}

func defaultOrphanEnv(g *Guard) orphanEnv {
	kf := func(id *windows.KNOWNFOLDERID) string {
		p, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			return ""
		}
		return filepath.Clean(p)
	}
	return orphanEnv{
		software: []regRoot{
			{registry.LOCAL_MACHINE, registry.WOW64_64KEY, "HKLM", false},
			{registry.LOCAL_MACHINE, registry.WOW64_32KEY, "HKLM (32 bits)", false},
			{registry.CURRENT_USER, 0, "HKCU", true},
		},
		softSub:  "SOFTWARE",
		services: `SYSTEM\CurrentControlSet\Services`,
		shortcuts: []leftoverRoot{
			{kf(windows.FOLDERID_CommonPrograms), false, true},
			{kf(windows.FOLDERID_Programs), true, true},
			{kf(windows.FOLDERID_PublicDesktop), false, true},
			{kf(windows.FOLDERID_Desktop), true, true},
		},
		kept:    []string{kf(windows.FOLDERID_ProgramData), kf(windows.FOLDERID_RoamingAppData), kf(windows.FOLDERID_LocalAppData)},
		profile: g.profile,
	}
}

func itemID(kind, path string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(kind + "|" + strings.ToLower(path)))
	return fmt.Sprintf("%x", h.Sum64())
}

// PlanOrphanCleanup monta o plano para um programa com o selo "Só o
// registro". Somente leitura. installed é a lista atual de programas.
func PlanOrphanCleanup(g *Guard, id string, installed []InstalledApp) (*OrphanPlan, error) {
	tag, sub, ok := strings.Cut(id, "|")
	if !ok || sub == "" || strings.ContainsAny(sub, `\/`) {
		return nil, errors.New("programa inválido")
	}
	var r *uninstallRoot
	for i := range uninstallRoots {
		if uninstallRoots[i].tag == tag {
			r = &uninstallRoots[i]
		}
	}
	if r == nil {
		return nil, errors.New("só programas tradicionais têm registro para limpar")
	}
	loc := regLoc{r.root, r.access, uninstallPath + `\` + sub}
	k, err := registry.OpenKey(r.root, loc.sub, registry.READ|r.access)
	if err != nil {
		return nil, errors.New("o programa não está mais registrado; atualize a lista")
	}
	defer k.Close()
	a, ok := entryFromKey(*r, sub, k)
	if !ok {
		return nil, errors.New("o programa não está mais registrado; atualize a lista")
	}
	a.ID = id
	return planOrphan(g, a, loc, installed, defaultOrphanEnv(g))
}

func planOrphan(g *Guard, a InstalledApp, loc regLoc, installed []InstalledApp, env orphanEnv) (*OrphanPlan, error) {
	if !a.Orphan {
		return nil, errors.New("a pasta ou o desinstalador deste programa ainda existem; use o desinstalador dele")
	}
	p := &OrphanPlan{AppID: a.ID, Name: a.Name}
	// pastas que sumiram e identificam o programa (nunca raiz, nem pastas genéricas)
	for _, d := range []string{a.Location, a.uninstDir} {
		if d == "" || !pathMissing(d) || IsDriveRoot(d) || g.genericPath(d) != "" || strings.Count(filepath.Clean(d), `\`) < 1 {
			continue
		}
		dup := false
		for _, x := range p.Dirs {
			dup = dup || samePath(x, d)
		}
		if !dup {
			p.Dirs = append(p.Dirs, filepath.Clean(d))
		}
	}
	// outros programas instalados: o que for deles nunca entra
	var otherLocs []string
	otherKeys := map[string]bool{}
	for _, o := range installed {
		if o.ID == a.ID {
			continue
		}
		for _, d := range []string{o.Location, o.uninstDir} {
			if d != "" && !IsDriveRoot(d) {
				otherLocs = append(otherLocs, d)
			}
		}
		for _, k := range productKeys(o.Name, o.Publisher, "", "", o.family) {
			otherKeys[k] = true
		}
	}
	for _, d := range p.Dirs {
		for _, o := range otherLocs {
			if IsWithin(d, o, true) || IsWithin(o, d, true) {
				return nil, fmt.Errorf("a pasta %s também pertence a outro programa instalado; a limpeza não é segura", d)
			}
		}
	}

	add := func(it OrphanItem) {
		it.ID = itemID(it.Kind, it.Path)
		for _, x := range p.Items {
			if x.ID == it.ID {
				return
			}
		}
		p.Items = append(p.Items, it)
		p.NeedsAdmin = p.NeedsAdmin || it.Admin
	}

	if len(p.Dirs) > 0 {
		if env.services != "" {
			for _, s := range orphanServices(env.services, p.Dirs) {
				add(s)
			}
		}
		for _, it := range orphanSoftwareKeys(env, a, p.Dirs, otherKeys) {
			add(it)
		}
		for _, it := range orphanShortcuts(env, p.Dirs) {
			add(it)
		}
	}
	// a entrada em Aplicativos vem por último (some só depois do resto)
	add(OrphanItem{Kind: "uninstall", Path: loc.display(), Detail: "Entrada do programa em Configurações › Aplicativos", Admin: loc.root != registry.CURRENT_USER, reg: loc})

	// dados do programa que ficam (só informativo)
	for _, root := range env.kept {
		if root == "" {
			continue
		}
		for _, n := range []string{a.Name, cleanProductName(a.Name)} {
			if n == "" || strings.ContainsAny(n, `\/:*?"<>|`) {
				continue
			}
			d := filepath.Join(root, n)
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				dup := false
				for _, x := range p.Kept {
					dup = dup || samePath(x, d)
				}
				if !dup {
					p.Kept = append(p.Kept, d)
				}
			}
		}
	}
	return p, nil
}

// pointsInto diz se o texto contém um caminho dentro de uma das pastas.
func pointsInto(text string, dirs []string) bool {
	t := strings.ToLower(text)
	for _, d := range dirs {
		dl := strings.ToLower(filepath.Clean(d))
		for from := 0; ; {
			i := strings.Index(t[from:], dl)
			if i < 0 {
				break
			}
			end := from + i + len(dl)
			if end == len(t) || t[end] == '\\' || t[end] == '"' || t[end] == 0 || t[end] == ',' || t[end] == ' ' {
				return true
			}
			from = end
		}
	}
	return false
}

var reImagePath = regexp.MustCompile(`(?i)^\s*"?([a-z]:\\[^"]*?\.exe)`)

func orphanServices(servicesKey string, dirs []string) []OrphanItem {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, servicesKey, registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	names, _ := k.ReadSubKeyNames(-1)
	k.Close()
	var out []OrphanItem
	for _, n := range names {
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE, servicesKey+`\`+n, registry.QUERY_VALUE|registry.WOW64_64KEY)
		if err != nil {
			continue
		}
		img := regString(sk, "ImagePath")
		disp := regString(sk, "DisplayName")
		start, _ := regInt(sk, "Start")
		sk.Close()
		m := reImagePath.FindStringSubmatch(img)
		if m == nil {
			continue
		}
		exe := m[1]
		inside := false
		for _, d := range dirs {
			inside = inside || IsWithin(d, exe, false)
		}
		if !inside || !pathMissing(exe) {
			continue
		}
		mode := map[uint64]string{2: "início automático", 3: "início manual", 4: "desativado"}[start]
		detail := "Serviço do Windows cujo executável não existe mais"
		if disp != "" && !strings.HasPrefix(disp, "@") {
			detail = "Serviço “" + disp + "”, cujo executável não existe mais"
		}
		if mode != "" {
			detail += " (" + mode + ")"
		}
		out = append(out, OrphanItem{Kind: "service", Path: n, Detail: detail + ": " + exe, Admin: true,
			reg: regLoc{registry.LOCAL_MACHINE, registry.WOW64_64KEY, servicesKey + `\` + n}, service: n})
	}
	return out
}

// orphanSoftwareKeys procura SOFTWARE\<programa> (e SOFTWARE\<editor>\<programa>)
// e só propõe chaves com algum valor apontando para a pasta que sumiu.
func orphanSoftwareKeys(env orphanEnv, a InstalledApp, dirs []string, otherKeys map[string]bool) []OrphanItem {
	pubKeys := publisherKeys(a.Publisher)
	var keys []string
	for _, k := range productKeys(a.Name, a.Publisher, a.Location, a.uninstDir, "") {
		if !pubKeys[k] && !otherKeys[k] {
			keys = append(keys, k)
		}
	}
	isProduct := func(n string) bool {
		k := nameKey(n)
		for _, x := range keys {
			if x == k {
				return true
			}
		}
		return false
	}
	var out []OrphanItem
	for _, r := range env.software {
		top, err := registry.OpenKey(r.key, env.softSub, registry.READ|r.access)
		if err != nil {
			continue
		}
		names, _ := top.ReadSubKeyNames(-1)
		top.Close()
		var candidates []string
		for _, n := range names {
			if strings.EqualFold(n, "Microsoft") || strings.EqualFold(n, "Classes") || strings.EqualFold(n, "Policies") || strings.EqualFold(n, "WOW6432Node") {
				continue
			}
			if isProduct(n) {
				candidates = append(candidates, env.softSub+`\`+n)
			} else if pubKeys[nameKey(n)] {
				if pk, err := registry.OpenKey(r.key, env.softSub+`\`+n, registry.READ|r.access); err == nil {
					subs, _ := pk.ReadSubKeyNames(-1)
					pk.Close()
					for _, s := range subs {
						if isProduct(s) {
							candidates = append(candidates, env.softSub+`\`+n+`\`+s)
						}
					}
				}
			}
		}
		for _, c := range candidates {
			for _, sub := range keysPointingInto(r, c, dirs) {
				l := regLoc{r.key, r.access, sub}
				out = append(out, OrphanItem{Kind: "regkey", Path: l.display(), Detail: "Chave do instalador com caminhos para a pasta que não existe mais", Admin: !r.user, reg: l})
			}
		}
	}
	return out
}

// keysPointingInto devolve as chaves sob top (até 2 níveis) com algum valor
// dentro das pastas. Se top não tem valores próprios e todas as subchaves
// apontam para lá, devolve top inteira.
func keysPointingInto(r regRoot, top string, dirs []string) []string {
	var walk func(sub string, depth int) (matched []string, all bool)
	walk = func(sub string, depth int) ([]string, bool) {
		k, err := registry.OpenKey(r.key, sub, registry.READ|r.access)
		if err != nil {
			return nil, false
		}
		vals, _ := k.ReadValueNames(-1)
		subs, _ := k.ReadSubKeyNames(-1)
		own := false
		for _, v := range vals {
			if s, _, err := k.GetStringValue(v); err == nil && pointsInto(s, dirs) {
				own = true
			}
		}
		k.Close()
		if own {
			return []string{sub}, true
		}
		if depth >= 2 {
			return nil, false
		}
		var matched []string
		all := len(subs) > 0 && len(vals) == 0
		for _, s := range subs {
			m, a := walk(sub+`\`+s, depth+1)
			matched = append(matched, m...)
			all = all && a
		}
		if all {
			return []string{sub}, true
		}
		return matched, false
	}
	m, _ := walk(top, 0)
	return m
}

func orphanShortcuts(env orphanEnv, dirs []string) []OrphanItem {
	var out []OrphanItem
	seen := map[string]bool{}
	for _, root := range env.shortcuts {
		if root.path == "" {
			continue
		}
		_ = filepath.WalkDir(root.path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.Type()&fs.ModeSymlink != 0 {
				if d != nil && d.IsDir() && p != root.path {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".lnk") || seen[strings.ToLower(p)] {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil || len(b) > 1<<20 || !pointsInto(lnkText(b), dirs) {
				return nil
			}
			seen[strings.ToLower(p)] = true
			user := env.profile != "" && IsWithin(env.profile, p, false)
			out = append(out, OrphanItem{Kind: "shortcut", Path: p, Detail: "Atalho para o programa que não existe mais (vai para a Lixeira)", Admin: !user})
			// pasta do Menu Iniciar que ficar vazia
			if par := filepath.Dir(p); !samePath(par, root.path) && IsWithin(root.path, par, false) && !seen[strings.ToLower(par)] {
				seen[strings.ToLower(par)] = true
				out = append(out, OrphanItem{Kind: "folder", Path: par, Detail: "Pasta de atalhos; é removida só se ficar vazia", Admin: !user})
			}
			return nil
		})
	}
	// pastas depois dos atalhos
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind == "shortcut" && out[j].Kind == "folder" })
	return out
}

// lnkText junta o texto ANSI e UTF-16 (nos dois alinhamentos) de um atalho.
func lnkText(b []byte) string {
	var sb strings.Builder
	sb.Write(b)
	for off := 0; off < 2; off++ {
		u := make([]uint16, 0, len(b)/2)
		for i := off; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
		}
		sb.WriteByte(0)
		sb.WriteString(string(utf16.Decode(u)))
	}
	return sb.String()
}

// ---------- execução ----------

// ExecuteOrphanCleanup refaz o plano, confere que é o mesmo confirmado pelo
// usuário e executa (com UAC se precisar).
func ExecuteOrphanCleanup(g *Guard, id string, confirmed []string, installed []InstalledApp, j *Journal, backupRoot string) (OrphanResult, error) {
	p, err := PlanOrphanCleanup(g, id, installed)
	if err != nil {
		return OrphanResult{}, err
	}
	if !sameIDs(p.Items, confirmed) {
		return OrphanResult{}, errors.New("a situação do programa mudou desde a prévia; revise a limpeza de novo")
	}
	return runOrphanPlan(p, j, backupRoot, p.NeedsAdmin)
}

func sameIDs(items []OrphanItem, ids []string) bool {
	if len(items) != len(ids) {
		return false
	}
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for _, it := range items {
		if !set[it.ID] {
			return false
		}
	}
	return true
}

func currentUserSID() string {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return u.User.Sid.String()
}

// psq escreve um texto literal do PowerShell entre aspas simples.
func psq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

var reUnsafeName = regexp.MustCompile(`[^\pL\pN ._-]+`)

func safeName(s string) string {
	s = strings.TrimSpace(reUnsafeName.ReplaceAllString(s, "_"))
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		s = "programa"
	}
	return s
}

type scriptResult struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Msg    string `json:"msg"`
	Backup string `json:"backup"`
}

// psPrelude abre todo script do Raio-X: as funções de resultado e a
// conferência das pastas críticas do Windows (protect.go).
var psPrelude = psPreludeBase + psProtectFns(SystemProtection())

const psPreludeBase = `$ErrorActionPreference = 'Continue'
$res = New-Object System.Collections.ArrayList
function Add-Res($id, $ok, $msg, $bak) { [void]$res.Add([pscustomobject]@{ id = $id; ok = [bool]$ok; msg = [string]$msg; backup = [string]$bak }) }
function Save-Res($file) { [IO.File]::WriteAllText($file, (ConvertTo-Json -InputObject @($res) -Depth 3), (New-Object System.Text.UTF8Encoding $false)) }
$reg = Join-Path $env:WINDIR 'System32\reg.exe'
$sc = Join-Path $env:WINDIR 'System32\sc.exe'
`

// buildOrphanScript gera o script com caminhos fixos (nada vem da interface).
func buildOrphanScript(p *OrphanPlan, sid, backupDir, resultFile string) string {
	var b strings.Builder
	b.WriteString("# Raio-X do Disco: limpeza do registro de " + strings.ReplaceAll(p.Name, "\n", " ") + "\n")
	b.WriteString(psPrelude)
	b.WriteString("Add-Type -AssemblyName Microsoft.VisualBasic\n")
	b.WriteString("$out = " + psq(resultFile) + "\n")
	// revalida: as pastas continuam inexistentes
	for _, d := range p.Dirs {
		fmt.Fprintf(&b, "if (Test-Path -LiteralPath %s) { Add-Res '' $false %s ''; Save-Res $out; exit 2 }\n", psq(d), psq("A pasta "+d+" voltou a existir; nada foi alterado."))
	}
	n := 0
	for _, it := range p.Items {
		switch it.Kind {
		case "uninstall", "regkey", "service":
			n++
			key := it.reg.forScript(sid)
			bak := filepath.Join(backupDir, fmt.Sprintf("%02d-%s.reg", n, safeName(map[string]string{"uninstall": "aplicativos", "regkey": "chave", "service": "servico"}[it.Kind]+"-"+filepath.Base(it.reg.sub))))
			fmt.Fprintf(&b, "& $reg query %s *> $null\n", psq(key))
			fmt.Fprintf(&b, "if ($LASTEXITCODE -ne 0) { Add-Res %s $true 'Já não existia.' '' } else {\n", psq(it.ID))
			fmt.Fprintf(&b, "  & $reg export %s %s /y *> $null\n", psq(key), psq(bak))
			fmt.Fprintf(&b, "  if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath %s)) { Add-Res %s $false 'A cópia de segurança falhou; a chave foi preservada.' '' } else {\n", psq(bak), psq(it.ID))
			if it.Kind == "service" {
				fmt.Fprintf(&b, "    $s = Get-Service -Name %s -ErrorAction SilentlyContinue\n", psq(it.service))
				b.WriteString("    if ($s -and $s.Status -ne 'Stopped') { try { Stop-Service -InputObject $s -Force -ErrorAction Stop } catch {} }\n")
				fmt.Fprintf(&b, "    $o = & $sc delete %s 2>&1\n", psq(it.service))
			} else {
				fmt.Fprintf(&b, "    $o = & $reg delete %s /f 2>&1\n", psq(key))
			}
			fmt.Fprintf(&b, "    if ($LASTEXITCODE -eq 0) { Add-Res %s $true '' %s } else { Add-Res %s $false (($o | Out-String).Trim()) %s }\n  }\n}\n", psq(it.ID), psq(bak), psq(it.ID), psq(bak))
		case "shortcut":
			fmt.Fprintf(&b, "if (-not (Test-Path -LiteralPath %s)) { Add-Res %s $true 'Já não existia.' '' } else { try { Send-RxBin %s; Add-Res %s $true '' '' } catch { Add-Res %s $false $_.Exception.Message '' } }\n",
				psq(it.Path), psq(it.ID), psq(it.Path), psq(it.ID), psq(it.ID))
		case "folder":
			fmt.Fprintf(&b, "if (-not (Test-Path -LiteralPath %s)) { Add-Res %s $true 'Já não existia.' '' } elseif (@(Get-ChildItem -LiteralPath %s -Force).Count -gt 0) { Add-Res %s $true 'Mantida: ainda tem outros itens.' '' } elseif (Test-RxProtected %s) { Add-Res %s $false 'Pasta crítica do Windows ou caminho com link; ela foi preservada.' '' } else { try { [IO.Directory]::Delete(%s); Add-Res %s $true '' '' } catch { Add-Res %s $false $_.Exception.Message '' } }\n",
				psq(it.Path), psq(it.ID), psq(it.Path), psq(it.ID), psq(it.Path), psq(it.ID), psq(it.Path), psq(it.ID), psq(it.ID))
		}
	}
	b.WriteString("Save-Res $out\n")
	return b.String()
}

// writeScript grava em UTF-8 com BOM (o PowerShell 5.1 precisa dele para acentos).
func writeScript(path, content string) error {
	b := append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.ReplaceAll(content, "\n", "\r\n"))...)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return err
	}
	rememberScript(path, b) // conferido de novo na janela de administrador
	return nil
}

func runOrphanPlan(p *OrphanPlan, j *Journal, backupRoot string, elevate bool) (OrphanResult, error) {
	backupDir := filepath.Join(backupRoot, time.Now().Format("20060102-150405")+"-"+safeName(p.Name))
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return OrphanResult{}, fmt.Errorf("não foi possível criar a pasta das cópias de segurança: %v", err)
	}
	script := filepath.Join(backupDir, "limpeza.ps1")
	resultFile := filepath.Join(backupDir, "resultado.json")
	if err := writeScript(script, buildOrphanScript(p, currentUserSID(), backupDir, resultFile)); err != nil {
		return OrphanResult{}, err
	}
	if err := runPowerShellFile(script, elevate); err != nil {
		return OrphanResult{BackupDir: backupDir}, err
	}
	results, err := readScriptResults(resultFile)
	if err != nil {
		return OrphanResult{BackupDir: backupDir}, err
	}
	if r, ok := results[""]; ok && !r.OK {
		return OrphanResult{BackupDir: backupDir}, errors.New(r.Msg)
	}

	res := OrphanResult{BackupDir: backupDir}
	var w *OpWriter
	if j != nil {
		w, _ = j.Begin(OpHeader{Type: "orphan", Folder: strings.Join(p.Dirs, "; "), Description: "Limpeza do registro de " + p.Name})
		if w != nil {
			defer w.Close()
			res.OpID = w.ID
		}
	}
	for _, it := range p.Items {
		out := OrphanOutcome{ID: it.ID, Kind: it.Kind, Path: it.Path}
		r, ok := results[it.ID]
		switch {
		case !ok:
			out.Status, out.Note = "failed", "O item não foi processado."
		case !r.OK:
			out.Status, out.Note = "failed", r.Msg
		default:
			out.Status, out.Note, out.Backup = "removed", r.Msg, r.Backup
		}
		// confere de verdade, sem confiar só no script
		if out.Status == "removed" {
			still := false
			switch it.Kind {
			case "uninstall", "regkey", "service":
				still = it.reg.exists()
			case "shortcut":
				_, err := os.Lstat(it.Path)
				still = err == nil
			case "folder":
				if _, err := os.Lstat(it.Path); err == nil {
					out.Status = "kept"
				}
			}
			if still {
				out.Status, out.Note = "failed", "O item continua existindo depois da limpeza."
			}
		}
		if out.Status == "failed" {
			res.Failed++
		} else if out.Status == "removed" && r.Msg == "" {
			res.Removed++
			if w != nil {
				switch it.Kind {
				case "uninstall", "regkey", "service":
					note := ""
					if it.Kind == "service" {
						note = "service:" + it.service
					}
					_ = w.Append(OpEntry{Kind: "regdelete", From: it.reg.display(), To: out.Backup, Note: note})
				case "shortcut":
					_ = w.Append(OpEntry{Kind: "trash", From: it.Path})
				}
			}
		}
		res.Items = append(res.Items, out)
	}
	return res, nil
}

func readScriptResults(file string) (map[string]scriptResult, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, errors.New("a limpeza não devolveu o resultado (a janela de administrador pode ter sido fechada antes do fim)")
	}
	b = []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
	var list []scriptResult
	if err := json.Unmarshal(b, &list); err != nil {
		var one scriptResult
		if err2 := json.Unmarshal(b, &one); err2 != nil {
			return nil, fmt.Errorf("resultado da limpeza ilegível: %v", err)
		}
		list = []scriptResult{one}
	}
	out := map[string]scriptResult{}
	for _, r := range list {
		out[r.ID] = r
	}
	return out, nil
}

// errElevatedTimeout: a janela de administrador passou do tempo-limite. Ela
// não é encerrada, para não interromper uma limpeza ou compactação no meio.
var errElevatedTimeout = errors.New("a operação demorou demais e o Raio-X parou de esperar; ela pode continuar rodando em segundo plano")

// runPowerShellFile roda o script oculto; com elevate, pede administrador
// pelo UAC (o próprio Windows mostra o aviso) e espera terminar.
func runPowerShellFile(script string, elevate bool) error {
	return runPowerShellFileFor(script, elevate, 3*time.Minute, "a limpeza")
}

// runPowerShellFileFor é o mesmo, com tempo-limite e nome da tarefa (para as mensagens).
func runPowerShellFileFor(script string, elevate bool, timeout time.Duration, what string) error {
	args := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", script}
	if !elevate {
		cmd := exec.Command(powershellExe(), args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		if out, err := cmd.CombinedOutput(); err != nil {
			if _, ok := err.(*exec.ExitError); !ok {
				return fmt.Errorf("não foi possível executar %s: %v %s", what, err, strings.TrimSpace(string(out)))
			}
		}
		return nil
	}
	// Com administrador, o script não roda direto do arquivo: o carregador
	// confere a impressão digital e roda os bytes conferidos (elevated.go).
	loader, err := elevatedLoader(script, scriptHash(script))
	if err != nil {
		return err
	}
	code, err := shellExecuteWait("runas", powershellExe(), elevatedParams(loader), timeout)
	if err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New(what + " foi cancelada no aviso de administrador do Windows; nada foi alterado")
		}
		if errors.Is(err, errElevatedTimeout) {
			return fmt.Errorf("%s passou do tempo-limite (%d min). Ela pode continuar rodando em segundo plano; confira o resultado daqui a pouco", what, int(timeout.Minutes()))
		}
		return fmt.Errorf("não foi possível pedir permissão de administrador: %v", err)
	}
	if code == exitScriptChanged {
		return errors.New("o script foi alterado por outro programa antes de rodar como administrador; por segurança, nada foi executado")
	}
	return nil
}

// SHELLEXECUTEINFOW
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     windows.Handle
}

var (
	procShellExecuteExW          = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	procGetForegroundWindow      = windows.NewLazySystemDLL("user32.dll").NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowThreadProcessId")
)

// ownerWindow devolve a janela do Raio-X que está na frente (ou 0). Sem uma
// janela dona, o Windows costuma deixar o aviso de administrador só piscando
// na barra de tarefas, e ele parece não ter aparecido.
func ownerWindow() uintptr {
	h, _, _ := procGetForegroundWindow.Call()
	if h == 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid != uint32(os.Getpid()) {
		return 0
	}
	return h
}

// shellExecuteProc abre um programa pelo Windows e devolve o processo (que
// o chamador fecha). O processo pode vir vazio quando o Windows não o informa.
func shellExecuteProc(verb, file, params string, show int32) (windows.Handle, error) {
	const seeMaskNoCloseProcess, seeMaskNoAsync = 0x40, 0x100
	v, _ := windows.UTF16PtrFromString(verb)
	f, _ := windows.UTF16PtrFromString(file)
	info := shellExecuteInfo{fMask: seeMaskNoCloseProcess | seeMaskNoAsync, hwnd: ownerWindow(), lpVerb: v, lpFile: f, nShow: show}
	if params != "" {
		info.lpParameters, _ = windows.UTF16PtrFromString(params)
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if e == nil || e == windows.ERROR_SUCCESS {
			e = errors.New("falha desconhecida")
		}
		return 0, e
	}
	return info.hProcess, nil
}

func shellExecuteWait(verb, file, params string, timeout time.Duration) (uint32, error) {
	const seeMaskNoCloseProcess, seeMaskNoAsync = 0x40, 0x100
	v, _ := windows.UTF16PtrFromString(verb)
	f, _ := windows.UTF16PtrFromString(file)
	pa, _ := windows.UTF16PtrFromString(params)
	info := shellExecuteInfo{fMask: seeMaskNoCloseProcess | seeMaskNoAsync, hwnd: ownerWindow(), lpVerb: v, lpFile: f, lpParameters: pa, nShow: windows.SW_HIDE}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if e == nil || e == windows.ERROR_SUCCESS {
			e = errors.New("falha desconhecida")
		}
		return 0, e
	}
	if info.hProcess == 0 {
		return 0, errors.New("o processo não foi iniciado")
	}
	defer windows.CloseHandle(info.hProcess)
	ev, err := windows.WaitForSingleObject(info.hProcess, uint32(timeout/time.Millisecond))
	if err != nil {
		return 0, err
	}
	if ev == uint32(windows.WAIT_TIMEOUT) {
		return 0, errElevatedTimeout
	}
	var code uint32
	_ = windows.GetExitCodeProcess(info.hProcess, &code)
	return code, nil
}

// ---------- desfazer ----------

// undoOrphan reimporta as cópias .reg (pedindo administrador se alguma chave
// for do sistema). Atalhos voltam pela Lixeira.
func (j *Journal) undoOrphan(id string, h OpHeader, entries []OpEntry) (UndoResult, error) {
	sum := summarize(h, entries)
	res := UndoResult{Trashed: sum.Trashed}
	type todo struct {
		r   RegRecord
		loc regLoc
	}
	var list []todo
	elevate := false
	for _, r := range sum.RegKeys {
		if r.Undone {
			continue
		}
		out := UndoOutcome{From: r.Backup, To: r.Key}
		loc, ok := regLocFromDisplay(r.Key)
		switch {
		case !ok:
			out.Status, out.Note = "skipped", "Caminho de chave inválido."
		case loc.exists():
			out.Status, out.Note = "skipped", "A chave já existe de novo (o programa pode ter sido reinstalado); ela não foi sobrescrita."
		case pathMissing(r.Backup):
			out.Status, out.Note = "skipped", "A cópia de segurança não foi encontrada: "+r.Backup
		default:
			list = append(list, todo{r, loc})
			elevate = elevate || loc.root != registry.CURRENT_USER
			continue
		}
		res.Skipped++
		res.Items = append(res.Items, out)
	}
	if len(list) == 0 {
		return res, nil
	}
	dir := filepath.Dir(list[0].r.Backup)
	resultFile := filepath.Join(dir, "restauracao-"+time.Now().Format("150405")+".json")
	var b strings.Builder
	b.WriteString(psPrelude)
	for i, t := range list {
		fmt.Fprintf(&b, "$o = & $reg import %s 2>&1\nif ($LASTEXITCODE -eq 0) { Add-Res '%d' $true '' '' } else { Add-Res '%d' $false (($o | Out-String).Trim()) '' }\n", psq(t.r.Backup), i, i)
	}
	fmt.Fprintf(&b, "Save-Res %s\n", psq(resultFile))
	script := filepath.Join(dir, "restauracao.ps1")
	if err := writeScript(script, b.String()); err != nil {
		return res, err
	}
	if err := runPowerShellFile(script, elevate); err != nil {
		return res, err
	}
	results, err := readScriptResults(resultFile)
	if err != nil {
		return res, err
	}
	w, err := j.reopen(id, entries)
	if err != nil {
		return res, err
	}
	defer w.Close()
	for i, t := range list {
		out := UndoOutcome{From: t.r.Backup, To: t.r.Key}
		r := results[fmt.Sprint(i)]
		if r.OK && t.loc.exists() {
			out.Status = "restored"
			res.Restored++
			if strings.HasPrefix(t.r.Note, "service:") {
				out.Note = "O serviço volta a valer depois de reiniciar o Windows."
			}
			_ = w.Append(OpEntry{Kind: "undo", Ref: t.r.Seq, From: t.r.Backup, To: t.r.Key, Note: "Chave reimportada da cópia de segurança."})
		} else {
			out.Status, out.Note = "skipped", firstNonEmpty(r.Msg, "A chave não foi restaurada.")
			res.Skipped++
		}
		res.Items = append(res.Items, out)
	}
	return res, nil
}
