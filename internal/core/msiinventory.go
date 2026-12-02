package core

// Inventário do Windows Installer: o que o Windows registrou sobre cada
// produto e cada atualização (patch) e qual arquivo do cache cada um usa.
// Tudo somente leitura.
//
// São duas fontes independentes, comparadas depois pela classificação:
//   - a API oficial (msi.dll), em msiapi.go;
//   - o Registro (HKLM\…\Installer\UserData), como evidência complementar,
//     que também enxerga as instalações de outros usuários sem administrador.
//
// Cada fonte diz se a coleta foi completa. Se alguma falhar, mesmo em parte,
// a auditoria não chama nenhum arquivo de "possível órfão".

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// MsiRecord é uma referência registrada no Windows Installer.
type MsiRecord struct {
	Kind         string   `json:"kind"`        // product | patch
	Code         string   `json:"code"`        // {GUID} do produto ou do patch
	ProductCode  string   `json:"productCode"` // patch: produto a que se aplica
	Name         string   `json:"name"`
	Publisher    string   `json:"publisher"`
	Version      string   `json:"version"`
	Context      string   `json:"context"` // machine | user-managed | user-unmanaged | user
	UserSID      string   `json:"userSid"` // "" = por computador
	State        string   `json:"state"`   // patch: applied | superseded | obsoleted | registered
	LocalPackage string   `json:"localPackage"`
	Transforms   []string `json:"transforms"`
	Source       string   `json:"source"` // api | registry
}

// MsiSourceStatus conta como foi a coleta de uma fonte.
type MsiSourceStatus struct {
	ID      string   `json:"id"`   // api-products | api-patches | registry
	Name    string   `json:"name"` // para exibir
	OK      bool     `json:"ok"`   // a fonte respondeu
	Partial bool     `json:"partial"`
	Error   string   `json:"error"`
	Count   int      `json:"count"`
	Notes   []string `json:"notes"`
	// AllUsers: a fonte leu também as instalações de outros usuários.
	AllUsers bool `json:"allUsers"`
}

// complete: a fonte respondeu e não deixou nada de fora.
func (s MsiSourceStatus) complete() bool { return s.OK && !s.Partial }

// MsiSource é uma fonte de evidências do inventário.
type MsiSource interface {
	Collect(ctx context.Context, progress func(string)) ([]MsiRecord, []MsiSourceStatus)
}

// ---------- fonte 1: API do Windows Installer ----------

type msiAPISource struct {
	api msiAPI
	// currentSid é o SID do usuário atual (para rotular os registros).
	currentSid string
}

// NewMsiAPISource usa a msi.dll deste computador.
func NewMsiAPISource() MsiSource {
	return &msiAPISource{api: winMsiAPI{}, currentSid: currentUserSID()}
}

func msiContextName(c uint32) string {
	switch c {
	case msiCtxMachine:
		return "machine"
	case msiCtxUserManaged:
		return "user-managed"
	case msiCtxUserUnmanaged:
		return "user-unmanaged"
	}
	return "user"
}

func msiPatchStateName(s string) string {
	switch strings.TrimSpace(s) {
	case "1":
		return "applied"
	case "2":
		return "superseded"
	case "4":
		return "obsoleted"
	case "8":
		return "registered"
	}
	return ""
}

func (s *msiAPISource) Collect(ctx context.Context, progress func(string)) ([]MsiRecord, []MsiSourceStatus) {
	// A enumeração (índice 0, 1, 2…) tem de acontecer sempre na mesma thread
	// do sistema: o Windows Installer guarda a posição por thread.
	type out struct {
		recs []MsiRecord
		st   []MsiSourceStatus
	}
	ch := make(chan out, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		var o out
		prods, ps := s.products(ctx, progress)
		patches, pt := s.patches(ctx, progress)
		o.recs = append(prods, patches...)
		o.st = []MsiSourceStatus{ps, pt}
		ch <- o
	}()
	o := <-ch
	return o.recs, o.st
}

// msiScope é uma passada da enumeração: o usuário atual e o computador, ou
// todos os usuários.
type msiScope struct {
	sid     string
	context uint32
	all     bool
}

func (s *msiAPISource) scopes() []msiScope {
	return []msiScope{
		{sid: "", context: msiCtxAll},
		{sid: msiEveryone, context: msiCtxAllUser, all: true},
	}
}

func (s *msiAPISource) products(ctx context.Context, progress func(string)) ([]MsiRecord, MsiSourceStatus) {
	st := MsiSourceStatus{ID: "api-products", Name: "API do Windows Installer: produtos", OK: true}
	var recs []MsiRecord
	seen := map[string]bool{}
	for _, sc := range s.scopes() {
		for i := uint32(0); ; i++ {
			if ctx.Err() != nil {
				st.Partial, st.Error = true, "a análise foi cancelada"
				return recs, st
			}
			code, found, sid, errno := s.api.EnumProducts(sc.sid, sc.context, i)
			if errno == msiNoMoreItems {
				if sc.all {
					st.AllUsers = true
				}
				break
			}
			if errno != msiOK {
				if sc.all && errno == msiAccessDenied {
					st.Notes = append(st.Notes, "As instalações feitas só para outros usuários não foram lidas pela API (exige administrador); elas são conferidas pelo Registro.")
					break
				}
				if !sc.all && i == 0 {
					st.OK = false
				}
				st.Partial = true
				st.Error = fmt.Sprintf("a lista de produtos parou no item %d: %s (código %d)", i+1, msiErrText(errno), errno)
				break
			}
			if found == msiCtxMachine {
				sid = ""
			} else if sid == "" {
				sid = s.currentSid
			}
			key := strings.ToUpper(code) + "|" + msiContextName(found) + "|" + strings.ToUpper(sid)
			if seen[key] {
				continue
			}
			seen[key] = true
			progress(code)
			r := MsiRecord{Kind: "product", Code: strings.ToUpper(code), Context: msiContextName(found), UserSID: sid, Source: "api"}
			infoSid := sid
			if found == msiCtxMachine {
				infoSid = ""
			}
			get := func(prop string) string {
				v, e := s.api.ProductInfo(code, infoSid, found, prop)
				if e != msiOK && e != msiUnknownProperty {
					st.Partial = true
					if st.Error == "" {
						st.Error = fmt.Sprintf("não foi possível ler \"%s\" do produto %s: %s (código %d)", prop, code, msiErrText(e), e)
					}
				}
				return strings.TrimSpace(v)
			}
			r.LocalPackage = get("LocalPackage")
			r.Name = get("InstalledProductName")
			if r.Name == "" {
				r.Name = get("ProductName")
			}
			r.Publisher = get("Publisher")
			r.Version = get("VersionString")
			r.Transforms = splitTransforms(get("Transforms"))
			recs = append(recs, r)
		}
	}
	st.Count = len(recs)
	return recs, st
}

func (s *msiAPISource) patches(ctx context.Context, progress func(string)) ([]MsiRecord, MsiSourceStatus) {
	st := MsiSourceStatus{ID: "api-patches", Name: "API do Windows Installer: atualizações (patches)", OK: true}
	var recs []MsiRecord
	seen := map[string]bool{}
	for _, sc := range s.scopes() {
		for i := uint32(0); ; i++ {
			if ctx.Err() != nil {
				st.Partial, st.Error = true, "a análise foi cancelada"
				return recs, st
			}
			patch, product, found, sid, errno := s.api.EnumPatches(sc.sid, sc.context, msiPatchAll, i)
			if errno == msiNoMoreItems {
				if sc.all {
					st.AllUsers = true
				}
				break
			}
			if errno != msiOK {
				if sc.all && errno == msiAccessDenied {
					st.Notes = append(st.Notes, "As atualizações de instalações de outros usuários não foram lidas pela API (exige administrador); elas são conferidas pelo Registro.")
					break
				}
				if !sc.all && i == 0 {
					st.OK = false
				}
				st.Partial = true
				st.Error = fmt.Sprintf("a lista de atualizações parou no item %d: %s (código %d)", i+1, msiErrText(errno), errno)
				break
			}
			if found == msiCtxMachine {
				sid = ""
			} else if sid == "" {
				sid = s.currentSid
			}
			key := strings.ToUpper(patch) + "|" + strings.ToUpper(product) + "|" + msiContextName(found) + "|" + strings.ToUpper(sid)
			if seen[key] {
				continue
			}
			seen[key] = true
			progress(patch)
			r := MsiRecord{Kind: "patch", Code: strings.ToUpper(patch), ProductCode: strings.ToUpper(product), Context: msiContextName(found), UserSID: sid, Source: "api"}
			infoSid := sid
			if found == msiCtxMachine {
				infoSid = ""
			}
			get := func(prop string) string {
				v, e := s.api.PatchInfo(patch, product, infoSid, found, prop)
				if e != msiOK && e != msiUnknownProperty {
					st.Partial = true
					if st.Error == "" {
						st.Error = fmt.Sprintf("não foi possível ler \"%s\" do patch %s: %s (código %d)", prop, patch, msiErrText(e), e)
					}
				}
				return strings.TrimSpace(v)
			}
			r.LocalPackage = get("LocalPackage")
			r.Name = get("DisplayName")
			r.State = msiPatchStateName(get("State"))
			recs = append(recs, r)
		}
	}
	st.Count = len(recs)
	return recs, st
}

// splitTransforms separa a propriedade Transforms ("@a.mst;|C:\b.mst;c.mst").
func splitTransforms(v string) []string {
	var out []string
	for _, t := range strings.Split(v, ";") {
		t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "@|"))
		if t != "" && !strings.HasPrefix(t, ":") { // ":nome" é uma transformação embutida no MSI
			out = append(out, t)
		}
	}
	return out
}

// ---------- fonte 2: Registro ----------

// msiRegReader lê o Registro (somente leitura). Trocado nos testes.
type msiRegReader interface {
	// SubKeys lista as subchaves de um caminho de HKLM.
	SubKeys(path string) ([]string, error)
	// Values lê os valores de texto e numéricos de um caminho de HKLM.
	Values(path string) (map[string]string, error)
}

const msiUserData = `SOFTWARE\Microsoft\Windows\CurrentVersion\Installer\UserData`

// msiMachineSID é a conta do sistema: é onde ficam as instalações por computador.
const msiMachineSID = "S-1-5-18"

type winMsiReg struct{}

func (winMsiReg) open(path string) (registry.Key, error) {
	return registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ|registry.WOW64_64KEY)
}

func (r winMsiReg) SubKeys(path string) ([]string, error) {
	k, err := r.open(path)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	return k.ReadSubKeyNames(-1)
}

func (r winMsiReg) Values(path string) (map[string]string, error) {
	k, err := r.open(path)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range names {
		if s, _, err := k.GetStringValue(n); err == nil {
			out[n] = s
			continue
		}
		if v, _, err := k.GetIntegerValue(n); err == nil {
			out[n] = strconv.FormatUint(v, 10)
		}
	}
	return out, nil
}

type msiRegSource struct{ reg msiRegReader }

// NewMsiRegistrySource lê HKLM\…\Installer\UserData deste computador.
func NewMsiRegistrySource() MsiSource { return &msiRegSource{reg: winMsiReg{}} }

func regMissing(err error) bool {
	return errors.Is(err, registry.ErrNotExist) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND)
}

func (s *msiRegSource) Collect(ctx context.Context, progress func(string)) ([]MsiRecord, []MsiSourceStatus) {
	st := MsiSourceStatus{ID: "registry", Name: "Registro do Windows (Installer\\UserData)", OK: true, AllUsers: true}
	var recs []MsiRecord
	fail := func(what string, err error) {
		st.Partial = true
		if st.Error == "" {
			st.Error = fmt.Sprintf("não foi possível ler %s: %v", what, err)
		}
	}
	sids, err := s.reg.SubKeys(msiUserData)
	if err != nil {
		st.OK, st.Partial = false, true
		st.Error = fmt.Sprintf("não foi possível ler o Registro do Windows Installer: %v", err)
		return nil, []MsiSourceStatus{st}
	}
	sort.Strings(sids)
	for _, sid := range sids {
		if ctx.Err() != nil {
			st.Partial, st.Error = true, "a análise foi cancelada"
			break
		}
		context, userSid := "user", sid
		if strings.EqualFold(sid, msiMachineSID) {
			context, userSid = "machine", ""
		}
		base := msiUserData + `\` + sid
		// produtos
		prods, err := s.reg.SubKeys(base + `\Products`)
		if err != nil && !regMissing(err) {
			fail("os produtos de "+sid, err)
		}
		for _, packed := range prods {
			code, ok := unpackGUID(packed)
			if !ok {
				continue
			}
			progress(code)
			vals, err := s.reg.Values(base + `\Products\` + packed + `\InstallProperties`)
			if err != nil {
				if !regMissing(err) {
					fail("as propriedades do produto "+code, err)
				}
				continue // sem InstallProperties: produto só anunciado, sem pacote em cache
			}
			r := MsiRecord{Kind: "product", Code: code, Context: context, UserSID: userSid, Source: "registry",
				Name: strings.TrimSpace(vals["DisplayName"]), Publisher: strings.TrimSpace(vals["Publisher"]), Version: strings.TrimSpace(vals["DisplayVersion"])}
			r.LocalPackage = strings.TrimSpace(vals["LocalPackage"])
			if r.LocalPackage == "" {
				r.LocalPackage = strings.TrimSpace(vals["ManagedLocalPackage"])
			}
			recs = append(recs, r)
		}
		// patches: o arquivo fica em UserData\<SID>\Patches; o produto e o
		// estado, em UserData\<SID>\Products\<produto>\Patches
		files := map[string]string{} // código do patch -> LocalPackage
		pkeys, err := s.reg.SubKeys(base + `\Patches`)
		if err != nil && !regMissing(err) {
			fail("as atualizações de "+sid, err)
		}
		for _, packed := range pkeys {
			code, ok := unpackGUID(packed)
			if !ok {
				continue
			}
			vals, err := s.reg.Values(base + `\Patches\` + packed)
			if err != nil {
				if !regMissing(err) {
					fail("a atualização "+code, err)
				}
				continue
			}
			files[code] = strings.TrimSpace(vals["LocalPackage"])
		}
		used := map[string]bool{}
		for _, packed := range prods {
			prod, ok := unpackGUID(packed)
			if !ok {
				continue
			}
			applied, err := s.reg.SubKeys(base + `\Products\` + packed + `\Patches`)
			if err != nil {
				if !regMissing(err) {
					fail("as atualizações do produto "+prod, err)
				}
				continue
			}
			for _, pp := range applied {
				patch, ok := unpackGUID(pp)
				if !ok {
					continue
				}
				vals, err := s.reg.Values(base + `\Products\` + packed + `\Patches\` + pp)
				if err != nil && !regMissing(err) {
					fail("o estado da atualização "+patch, err)
				}
				used[patch] = true
				recs = append(recs, MsiRecord{Kind: "patch", Code: patch, ProductCode: prod, Context: context, UserSID: userSid, Source: "registry",
					Name: strings.TrimSpace(vals["DisplayName"]), State: msiPatchStateName(vals["State"]), LocalPackage: files[patch]})
			}
		}
		// patch registrado sem nenhum produto que o use
		for patch, file := range files {
			if !used[patch] {
				recs = append(recs, MsiRecord{Kind: "patch", Code: patch, Context: context, UserSID: userSid, Source: "registry", State: "registered", LocalPackage: file})
			}
		}
	}
	st.Count = len(recs)
	return recs, []MsiSourceStatus{st}
}

// unpackGUID converte o GUID "compactado" que o Windows Installer usa no
// Registro (32 dígitos, com os grupos invertidos) para a forma {…}.
func unpackGUID(packed string) (string, bool) {
	p := strings.ToUpper(strings.TrimSpace(packed))
	if len(p) != 32 {
		return "", false
	}
	for _, c := range p {
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	rev := func(s string) string {
		b := []byte(s)
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}
		return string(b)
	}
	pairs := func(s string) string {
		b := []byte(s)
		for i := 0; i+1 < len(b); i += 2 {
			b[i], b[i+1] = b[i+1], b[i]
		}
		return string(b)
	}
	return "{" + rev(p[0:8]) + "-" + rev(p[8:12]) + "-" + rev(p[12:16]) + "-" + pairs(p[16:20]) + "-" + pairs(p[20:32]) + "}", true
}

// packGUID faz o caminho inverso de unpackGUID (usado nos testes).
func packGUID(guid string) string {
	g := strings.ToUpper(strings.Trim(strings.TrimSpace(guid), "{}"))
	parts := strings.Split(g, "-")
	if len(parts) != 5 {
		return ""
	}
	rev := func(s string) string {
		b := []byte(s)
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}
		return string(b)
	}
	pairs := func(s string) string {
		b := []byte(s)
		for i := 0; i+1 < len(b); i += 2 {
			b[i], b[i+1] = b[i+1], b[i]
		}
		return string(b)
	}
	return rev(parts[0]) + rev(parts[1]) + rev(parts[2]) + pairs(parts[3]) + pairs(parts[4])
}

// msiTransformPath resolve o caminho de uma transformação (.mst) guardada no
// cache: caminho completo, ou relativo à pasta {produto} do cache.
func msiTransformPath(installerDir, productCode, t string) string {
	if filepath.IsAbs(t) {
		return filepath.Clean(t)
	}
	return filepath.Join(installerDir, productCode, t)
}
