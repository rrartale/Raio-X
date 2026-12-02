package core

// Testes da Auditoria do Windows Installer com fontes simuladas e uma pasta
// temporária no lugar de C:\Windows\Installer. Nenhum arquivo real do Windows
// Installer é apagado, movido ou alterado.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	pA      = "{AAAAAAAA-1111-2222-3333-444444444444}"
	pB      = "{BBBBBBBB-1111-2222-3333-444444444444}"
	pC      = "{CCCCCCCC-1111-2222-3333-444444444444}"
	pGone   = "{DDDDDDDD-1111-2222-3333-444444444444}"
	patch1  = "{11111111-AAAA-BBBB-CCCC-DDDDDDDDDDDD}"
	patch2  = "{22222222-AAAA-BBBB-CCCC-DDDDDDDDDDDD}"
	sidMe   = "S-1-5-21-1-2-3-1001"
	sidThem = "S-1-5-21-1-2-3-1002"
)

// fakeSource devolve registros e situações prontos.
type fakeSource struct {
	recs []MsiRecord
	sts  []MsiSourceStatus
	wait bool // espera o cancelamento (para o teste de cancelar)
}

func (f fakeSource) Collect(ctx context.Context, progress func(string)) ([]MsiRecord, []MsiSourceStatus) {
	for _, r := range f.recs {
		progress(r.Code)
	}
	if f.wait {
		<-ctx.Done()
		sts := append([]MsiSourceStatus(nil), f.sts...)
		for i := range sts {
			sts[i].Partial, sts[i].Error = true, "a análise foi cancelada"
		}
		return f.recs, sts
	}
	return f.recs, f.sts
}

func okStatus(id string) MsiSourceStatus { return MsiSourceStatus{ID: id, Name: id, OK: true} }

// msiFixture cria a pasta do cache de mentira.
type msiFixture struct {
	dir   string
	prot  *Protection
	files map[string]string
}

func newMsiFixture(t *testing.T) *msiFixture {
	t.Helper()
	w := newFakeWindows(t)
	f := &msiFixture{dir: w.installer, prot: w.prot, files: map[string]string{}}
	os.Remove(w.msi)
	add := func(name string, size int) {
		p := filepath.Join(f.dir, name)
		write(t, p, size)
		f.files[name] = p
	}
	add("a1.msi", 1000)                             // produto A (por computador)
	add("b1.msp", 2000)                             // patch do produto A
	add("solto.msi", 300)                           // sem referência
	add("comum.msp", 600)                           // patch usado por A, B e C
	add("outro.msi", 150)                           // produto de outro usuário (só no Registro)
	add("MSI1F3.tmp", 40)                           // outro tipo de arquivo
	add(`$PatchCache$\Managed\x\arquivo.dll`, 5000) // pasta reservada
	add(pA+`\icone.exe`, 70)                        // pasta {GUID} de produto instalado
	add(pGone+`\icone.exe`, 90)                     // pasta {GUID} sem produto
	add("SourceHash"+pB, 20)                        // conferência de origem do produto B
	return f
}

// inventory devolve registros coerentes nas duas fontes.
func (f *msiFixture) inventory() (api, reg []MsiRecord) {
	both := func(r MsiRecord) {
		a, g := r, r
		a.Source, g.Source = "api", "registry"
		if r.Context == "user-unmanaged" {
			g.Context = "user" // o Registro não separa gerenciada de não gerenciada
		}
		api, reg = append(api, a), append(reg, g)
	}
	both(MsiRecord{Kind: "product", Code: pA, Name: "Produto A", Publisher: "Fábrica A", Version: "1.2.3", Context: "machine", LocalPackage: f.files["a1.msi"]})
	both(MsiRecord{Kind: "product", Code: pB, Name: "Produto B", Publisher: "Fábrica B", Version: "2.0", Context: "machine", LocalPackage: filepath.Join(f.dir, "sumiu.msi")})
	both(MsiRecord{Kind: "product", Code: pC, Name: "Produto C", Publisher: "Fábrica C", Version: "3.1", Context: "user-unmanaged", UserSID: sidMe})
	both(MsiRecord{Kind: "patch", Code: patch1, ProductCode: pA, Name: "Atualização 1", Context: "machine", State: "applied", LocalPackage: f.files["b1.msp"]})
	for _, p := range []string{pA, pB} {
		both(MsiRecord{Kind: "patch", Code: patch2, ProductCode: p, Name: "Atualização comum", Context: "machine", State: "applied", LocalPackage: f.files["comum.msp"]})
	}
	both(MsiRecord{Kind: "patch", Code: patch2, ProductCode: pC, Name: "Atualização comum", Context: "user-unmanaged", UserSID: sidMe, State: "applied", LocalPackage: f.files["comum.msp"]})
	// instalação de outro usuário: sem administrador, só o Registro enxerga
	reg = append(reg, MsiRecord{Kind: "product", Code: "{EEEEEEEE-1111-2222-3333-444444444444}", Name: "Produto de outro usuário", Publisher: "Fábrica E", Version: "9", Context: "user", UserSID: sidThem, LocalPackage: f.files["outro.msi"], Source: "registry"})
	return
}

func (f *msiFixture) run(t *testing.T, sources ...MsiSource) MsiAuditResult {
	t.Helper()
	a := NewMsiAudit(f.dir, sources, f.prot)
	a.Start(context.Background())
	a.Wait()
	return a.Result()
}

func (f *msiFixture) complete(t *testing.T) MsiAuditResult {
	t.Helper()
	api, reg := f.inventory()
	return f.run(t,
		fakeSource{recs: api, sts: []MsiSourceStatus{okStatus("api-products"), okStatus("api-patches")}},
		fakeSource{recs: reg, sts: []MsiSourceStatus{{ID: "registry", Name: "registry", OK: true, AllUsers: true}}})
}

func msiByName(r MsiAuditResult) map[string]MsiEntry {
	m := map[string]MsiEntry{}
	for _, e := range r.Entries {
		m[e.Name] = e
	}
	return m
}

func wantClass(t *testing.T, m map[string]MsiEntry, name, class string) MsiEntry {
	t.Helper()
	e, ok := m[name]
	if !ok {
		t.Fatalf("%s não apareceu no resultado", name)
	}
	if e.Class != class {
		t.Errorf("%s: classificação %q (%s), quero %q", name, e.Class, e.Reason, class)
	}
	if e.Reason == "" || e.Label == "" {
		t.Errorf("%s: sem motivo ou sem rótulo", name)
	}
	return e
}

// Cenários 1 a 5: MSI de produto instalado, MSP de atualização, arquivo sem
// referência, arquivo compartilhado por vários produtos e referência para
// arquivo que não existe.
func TestMsiAuditClassifies(t *testing.T) {
	f := newMsiFixture(t)
	r := f.complete(t)
	if !r.Coverage.Conclusive || r.Coverage.Level != "complete" || r.Partial {
		t.Fatalf("a coleta simulada é completa: %+v", r.Coverage)
	}
	m := msiByName(r)

	// 1. MSI vinculado a um produto instalado
	a := wantClass(t, m, "a1.msi", MsiLinked)
	if a.Product != "Produto A" || a.Publisher != "Fábrica A" || a.Version != "1.2.3" || a.Ext != ".msi" {
		t.Errorf("a1.msi: produto errado: %+v", a)
	}
	if len(a.Evidence) != 2 || !strings.Contains(a.Evidence[0], pA) || !strings.Contains(strings.Join(a.Evidence, " "), "Registro") {
		t.Errorf("a1.msi: quero uma evidência de cada fonte: %v", a.Evidence)
	}
	// 2. MSP vinculado a uma atualização
	b := wantClass(t, m, "b1.msp", MsiLinked)
	if b.Product != "Produto A" || len(b.Products) != 1 || b.Products[0].Patch != patch1 || b.Products[0].State != "applied" {
		t.Errorf("b1.msp: deveria apontar o patch do Produto A: %+v", b.Products)
	}
	if !strings.Contains(b.Evidence[0], "patch "+patch1) || !strings.Contains(b.Evidence[0], "aplicado") {
		t.Errorf("b1.msp: evidência sem o patch: %v", b.Evidence)
	}
	// 3. arquivo sem referência: possível órfão, nunca "pode apagar"
	s := wantClass(t, m, "solto.msi", MsiOrphan)
	if !strings.Contains(s.Reason, "não apaga") || len(s.Products) != 0 {
		t.Errorf("solto.msi: o motivo tem de avisar que não é seguro apagar: %q", s.Reason)
	}
	// 4. arquivo compartilhado por vários produtos: contado uma vez só
	c := wantClass(t, m, "comum.msp", MsiLinked)
	if len(c.Products) != 3 {
		t.Errorf("comum.msp: quero 3 produtos, vieram %d: %+v", len(c.Products), c.Products)
	}
	// 5. referência para arquivo inexistente
	g := wantClass(t, m, "sumiu.msi", MsiMissing)
	if g.Size != 0 || g.Product != "Produto B" || !strings.Contains(g.Reason, "não existe no disco") {
		t.Errorf("sumiu.msi: %+v", g)
	}
	// demais itens
	wantClass(t, m, "$PatchCache$", MsiProtected)
	wantClass(t, m, pA, MsiLinked)
	wantClass(t, m, pGone, MsiOrphan)
	wantClass(t, m, "SourceHash"+pB, MsiLinked)
	wantClass(t, m, "MSI1F3.tmp", MsiUnknown)
	o := wantClass(t, m, "outro.msi", MsiLinked) // instalação de outro usuário: só o Registro vê, e não é conflito
	if !strings.Contains(strings.Join(o.Evidence, " "), sidThem) {
		t.Errorf("outro.msi: a evidência deveria citar o outro usuário: %v", o.Evidence)
	}

	// indicadores: cada arquivo uma vez só
	var want int64 = 1000 + 2000 + 300 + 600 + 150 + 40 + 5000 + 70 + 90 + 20
	if r.Totals.Bytes != want || r.Totals.Files != 10 || r.Totals.Missing != 1 {
		t.Errorf("totais: %+v, quero %d bytes em 10 arquivos e 1 referência ausente", r.Totals, want)
	}
	if r.Totals.LinkedBytes != 1000+2000+600+150+70+20 || r.Totals.OrphanBytes != 300+90 || r.Totals.UnknownBytes != 40 || r.Totals.ProtectedBytes != 5000 {
		t.Errorf("totais por classificação: %+v", r.Totals)
	}
	if r.Totals.CleanableBytes != 0 {
		t.Errorf("o espaço autorizado para limpeza é sempre zero: %d", r.Totals.CleanableBytes)
	}
	var byClass, byExt, byProduct int64
	for _, c := range r.ByClass {
		byClass += c.Bytes
	}
	for _, x := range r.ByExt {
		byExt += x.Bytes
	}
	for _, p := range r.Products {
		byProduct += p.Bytes
	}
	if byClass != want || byExt != want {
		t.Errorf("os gráficos somam %d (classificação) e %d (extensão), quero %d", byClass, byExt, want)
	}
	// o espaço por produto não pode passar do espaço vinculado (o arquivo
	// comum é dividido entre os três produtos, não contado três vezes)
	if byProduct != r.Totals.LinkedBytes {
		t.Errorf("espaço por produto soma %d, quero %d (vinculado)", byProduct, r.Totals.LinkedBytes)
	}
	if len(r.TopFiles) == 0 || r.TopFiles[0].Name != "b1.msp" {
		t.Errorf("o maior arquivo deveria ser b1.msp: %+v", r.TopFiles)
	}
	if r.Products[0].Name != "Produto A" {
		t.Errorf("o produto com mais espaço deveria ser o Produto A: %+v", r.Products)
	}
}

// Fontes que discordam: o arquivo fica "inconsistente".
func TestMsiAuditConflict(t *testing.T) {
	f := newMsiFixture(t)
	api, reg := f.inventory()
	for i := range reg {
		if reg[i].Code == pA && reg[i].Kind == "product" {
			reg[i].LocalPackage = f.files["solto.msi"] // o Registro aponta outro arquivo
		}
	}
	// a API conhece um produto que o Registro (lido por inteiro) não tem
	api = append(api, MsiRecord{Kind: "product", Code: pGone, Name: "Só na API", Context: "machine", LocalPackage: f.files["MSI1F3.tmp"], Source: "api"})
	r := f.run(t,
		fakeSource{recs: api, sts: []MsiSourceStatus{okStatus("api-products"), okStatus("api-patches")}},
		fakeSource{recs: reg, sts: []MsiSourceStatus{{ID: "registry", OK: true, AllUsers: true}}})
	m := msiByName(r)
	for _, name := range []string{"a1.msi", "solto.msi"} {
		e := wantClass(t, m, name, MsiConflict)
		if !strings.Contains(e.Reason, "discordam") || !strings.Contains(e.Reason, pA) {
			t.Errorf("%s: o motivo deveria citar a discordância: %q", name, e.Reason)
		}
	}
	e := wantClass(t, m, "MSI1F3.tmp", MsiConflict)
	if !strings.Contains(e.Reason, "não tem essa referência") {
		t.Errorf("referência só em uma fonte: %q", e.Reason)
	}
	wantClass(t, m, "b1.msp", MsiLinked) // o resto continua vinculado
	if r.Totals.ConflictBytes != 1000+300+40 {
		t.Errorf("espaço inconsistente: %d", r.Totals.ConflictBytes)
	}
}

// Cenários 7 e 18: falha na leitura do Registro, e inventário incompleto
// impedindo a classificação como possível órfão.
func TestMsiAuditIncompleteInventoryBlocksOrphan(t *testing.T) {
	f := newMsiFixture(t)
	api, reg := f.inventory()
	cases := map[string][]MsiSource{
		"o Registro não respondeu": {
			fakeSource{recs: api, sts: []MsiSourceStatus{okStatus("api-products"), okStatus("api-patches")}},
			fakeSource{sts: []MsiSourceStatus{{ID: "registry", Name: "Registro", OK: false, Partial: true, Error: "acesso negado"}}}},
		"a lista de produtos veio pela metade": {
			fakeSource{recs: api[:2], sts: []MsiSourceStatus{{ID: "api-products", Name: "API", OK: true, Partial: true, Error: "parou no item 3"}, okStatus("api-patches")}},
			fakeSource{recs: reg, sts: []MsiSourceStatus{okStatus("registry")}}},
		"a lista de patches veio pela metade": {
			fakeSource{recs: api, sts: []MsiSourceStatus{okStatus("api-products"), {ID: "api-patches", Name: "API", OK: true, Partial: true, Error: "parou no item 2"}}},
			fakeSource{recs: reg, sts: []MsiSourceStatus{okStatus("registry")}}},
		"nenhuma fonte": nil,
	}
	for name, sources := range cases {
		r := f.run(t, sources...)
		if r.Coverage.Conclusive || r.Coverage.Level == "complete" {
			t.Errorf("%s: a análise não pode ser conclusiva: %+v", name, r.Coverage)
		}
		for _, e := range r.Entries {
			if e.Class == MsiOrphan {
				t.Errorf("%s: %s virou possível órfão com o inventário incompleto", name, e.Name)
			}
		}
		m := msiByName(r)
		s := wantClass(t, m, "solto.msi", MsiUnknown)
		if !strings.Contains(s.Reason, "não foi completa") {
			t.Errorf("%s: o motivo deveria dizer que a coleta foi incompleta: %q", name, s.Reason)
		}
		if r.Totals.OrphanBytes != 0 || r.Totals.CleanableBytes != 0 {
			t.Errorf("%s: totais %+v", name, r.Totals)
		}
		if len(sources) > 0 && len(r.Coverage.Notes) == 0 {
			t.Errorf("%s: a limitação tem de aparecer nas notas da cobertura", name)
		}
		if !strings.Contains(strings.Join(r.Limits, " "), "não foi completa") {
			t.Errorf("%s: as limitações deveriam avisar: %v", name, r.Limits)
		}
	}
}

// ---------- API simulada (msi.dll) ----------

type fakeProduct struct {
	code, sid string
	context   uint32
	props     map[string]string
}

type fakePatch struct {
	patch, product, sid string
	context             uint32
	props               map[string]string
}

type fakeMsiAPI struct {
	products []fakeProduct
	patches  []fakePatch
	// erros forçados
	denyAllUsers   bool   // S-1-1-0 devolve acesso negado (sem administrador)
	denyCurrent    bool   // até o usuário atual é negado
	failProductAt  int    // índice em que a lista de produtos falha (-1 = nunca)
	failPatchAt    int    // idem, patches
	failProductErr uint32 // código devolvido na falha
	infoDenied     string // produto cujas propriedades não podem ser lidas
}

func (f *fakeMsiAPI) scope(sid string, context uint32, itemSid string, itemCtx uint32) bool {
	if itemCtx&context == 0 {
		return false
	}
	if itemCtx == msiCtxMachine {
		return true
	}
	if sid == msiEveryone {
		return true
	}
	return itemSid == sidMe
}

func (f *fakeMsiAPI) EnumProducts(sid string, context, index uint32) (string, uint32, string, uint32) {
	if (sid == msiEveryone && f.denyAllUsers) || f.denyCurrent {
		return "", 0, "", msiAccessDenied
	}
	if f.failProductAt >= 0 && int(index) == f.failProductAt {
		return "", 0, "", f.failProductErr
	}
	n := uint32(0)
	for _, p := range f.products {
		if !f.scope(sid, context, p.sid, p.context) {
			continue
		}
		if n == index {
			return p.code, p.context, p.sid, msiOK
		}
		n++
	}
	return "", 0, "", msiNoMoreItems
}

func (f *fakeMsiAPI) ProductInfo(code, sid string, context uint32, prop string) (string, uint32) {
	if code == f.infoDenied {
		return "", msiAccessDenied
	}
	for _, p := range f.products {
		if p.code == code && p.context == context {
			if v, ok := p.props[prop]; ok {
				return v, msiOK
			}
			return "", msiUnknownProperty
		}
	}
	return "", msiUnknownProduct
}

func (f *fakeMsiAPI) EnumPatches(sid string, context, filter, index uint32) (string, string, uint32, string, uint32) {
	if (sid == msiEveryone && f.denyAllUsers) || f.denyCurrent {
		return "", "", 0, "", msiAccessDenied
	}
	if f.failPatchAt >= 0 && int(index) == f.failPatchAt {
		return "", "", 0, "", msiBadConfig
	}
	n := uint32(0)
	for _, p := range f.patches {
		if !f.scope(sid, context, p.sid, p.context) {
			continue
		}
		if n == index {
			return p.patch, p.product, p.context, p.sid, msiOK
		}
		n++
	}
	return "", "", 0, "", msiNoMoreItems
}

func (f *fakeMsiAPI) PatchInfo(patch, product, sid string, context uint32, prop string) (string, uint32) {
	for _, p := range f.patches {
		if p.patch == patch && p.product == product && p.context == context {
			if v, ok := p.props[prop]; ok {
				return v, msiOK
			}
			return "", msiUnknownProperty
		}
	}
	return "", msiUnknownPatch
}

func newFakeAPI() *fakeMsiAPI {
	return &fakeMsiAPI{failProductAt: -1, failPatchAt: -1, failProductErr: msiBadConfig,
		products: []fakeProduct{
			{code: pA, context: msiCtxMachine, props: map[string]string{"LocalPackage": `C:\Windows\Installer\a1.msi`, "InstalledProductName": "Produto A", "Publisher": "Fábrica A", "VersionString": "1.2.3", "Transforms": `@interna.mst;|C:\Windows\Installer\x.mst;:embutida`}},
			{code: pB, context: msiCtxMachine, props: map[string]string{"LocalPackage": `C:\Windows\Installer\b.msi`, "ProductName": "Produto B"}},
			{code: pC, sid: sidMe, context: msiCtxUserUnmanaged, props: map[string]string{"LocalPackage": `C:\Windows\Installer\c.msi`, "InstalledProductName": "Produto C"}},
			{code: pGone, sid: sidThem, context: msiCtxUserManaged, props: map[string]string{"LocalPackage": `C:\Windows\Installer\d.msi`, "InstalledProductName": "De outro usuário"}},
		},
		patches: []fakePatch{
			{patch: patch1, product: pA, context: msiCtxMachine, props: map[string]string{"LocalPackage": `C:\Windows\Installer\p1.msp`, "DisplayName": "Atualização 1", "State": "1"}},
			{patch: patch2, product: pA, context: msiCtxMachine, props: map[string]string{"LocalPackage": `C:\Windows\Installer\p2.msp`, "State": "2"}},
			{patch: patch2, product: pC, sid: sidMe, context: msiCtxUserUnmanaged, props: map[string]string{"LocalPackage": `C:\Windows\Installer\p2.msp`, "State": "4"}},
		},
	}
}

func collectAPI(api msiAPI) ([]MsiRecord, map[string]MsiSourceStatus) {
	src := &msiAPISource{api: api, currentSid: sidMe}
	recs, sts := src.Collect(context.Background(), func(string) {})
	m := map[string]MsiSourceStatus{}
	for _, s := range sts {
		m[s.ID] = s
	}
	return recs, m
}

// Cenário 6: falta de privilégios administrativos.
func TestMsiAPIWithoutAdmin(t *testing.T) {
	api := newFakeAPI()
	api.denyAllUsers = true
	recs, st := collectAPI(api)
	for _, id := range []string{"api-products", "api-patches"} {
		s := st[id]
		if !s.complete() || s.AllUsers || len(s.Notes) != 1 || !strings.Contains(s.Notes[0], "administrador") {
			t.Errorf("%s sem administrador: a coleta do que está ao alcance é completa, com o aviso: %+v", id, s)
		}
	}
	if st["api-products"].Count != 3 || st["api-patches"].Count != 3 {
		t.Errorf("quero 3 produtos e 3 patches ao alcance do usuário: %+v", st)
	}
	byCode := map[string]MsiRecord{}
	for _, r := range recs {
		if r.Kind == "product" {
			byCode[r.Code] = r
		}
	}
	if _, ok := byCode[pGone]; ok {
		t.Error("o produto de outro usuário não pode aparecer sem administrador")
	}
	a := byCode[pA]
	if a.Context != "machine" || a.UserSID != "" || a.Name != "Produto A" || a.Publisher != "Fábrica A" || a.Version != "1.2.3" || !strings.HasSuffix(a.LocalPackage, "a1.msi") {
		t.Errorf("produto A: %+v", a)
	}
	if len(a.Transforms) != 2 || a.Transforms[0] != "interna.mst" || a.Transforms[1] != `C:\Windows\Installer\x.mst` {
		t.Errorf("transformações: %v", a.Transforms)
	}
	if byCode[pB].Name != "Produto B" {
		t.Errorf("sem InstalledProductName, vale o ProductName: %+v", byCode[pB])
	}
	if c := byCode[pC]; c.Context != "user-unmanaged" || c.UserSID != sidMe {
		t.Errorf("produto C: %+v", c)
	}
	// com administrador: tudo, inclusive os outros usuários
	api.denyAllUsers = false
	recs, st = collectAPI(api)
	if !st["api-products"].AllUsers || st["api-products"].Count != 4 || len(st["api-products"].Notes) != 0 {
		t.Errorf("com administrador: %+v (%d registros)", st["api-products"], len(recs))
	}
	// o usuário atual sem acesso nenhum: a fonte não respondeu
	api.denyCurrent = true
	_, st = collectAPI(api)
	if st["api-products"].OK || !st["api-products"].Partial || st["api-patches"].OK {
		t.Errorf("acesso negado ao próprio usuário: %+v", st)
	}
	// uma propriedade negada deixa a coleta parcial
	api = newFakeAPI()
	api.infoDenied = pB
	_, st = collectAPI(api)
	if s := st["api-products"]; !s.Partial || !strings.Contains(s.Error, pB) {
		t.Errorf("propriedade negada: %+v", s)
	}
}

// Cenários 8 e 9: falha parcial na enumeração de produtos e de patches.
func TestMsiAPIPartialEnumeration(t *testing.T) {
	api := newFakeAPI()
	api.failProductAt = 2 // o terceiro produto falha
	recs, st := collectAPI(api)
	p := st["api-products"]
	if !p.OK || !p.Partial || p.complete() || !strings.Contains(p.Error, "item 3") || !strings.Contains(p.Error, "1610") {
		t.Errorf("produtos: quero coleta parcial com o item e o código: %+v", p)
	}
	if !st["api-patches"].complete() {
		t.Errorf("os patches não falharam: %+v", st["api-patches"])
	}
	n := 0
	for _, r := range recs {
		if r.Kind == "product" {
			n++
		}
	}
	if n < 2 {
		t.Errorf("o que foi lido antes da falha deveria ficar: %d produtos", n)
	}

	api = newFakeAPI()
	api.failPatchAt = 1
	_, st = collectAPI(api)
	if q := st["api-patches"]; !q.OK || !q.Partial || !strings.Contains(q.Error, "item 2") {
		t.Errorf("patches: %+v", q)
	}
	if !st["api-products"].complete() {
		t.Errorf("os produtos não falharam: %+v", st["api-products"])
	}

	// a falha no primeiro item: a fonte nem respondeu
	api = newFakeAPI()
	api.failProductAt = 0
	_, st = collectAPI(api)
	if st["api-products"].OK {
		t.Errorf("falha logo no início: %+v", st["api-products"])
	}

	// e a auditoria, com a coleta parcial, não aponta órfãos
	f := newMsiFixture(t)
	api = newFakeAPI()
	api.failPatchAt = 1
	r := f.run(t, &msiAPISource{api: api, currentSid: sidMe}, fakeSource{sts: []MsiSourceStatus{okStatus("registry")}})
	if r.Coverage.Conclusive || r.Totals.OrphanBytes != 0 {
		t.Errorf("auditoria com patches pela metade: %+v %+v", r.Coverage, r.Totals)
	}
}

// ---------- Registro simulado ----------

type fakeReg struct {
	keys map[string]map[string]string // caminho -> valores
	fail map[string]error             // caminho -> erro
}

func (f *fakeReg) SubKeys(path string) ([]string, error) {
	if err := f.fail[path]; err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	found := false
	for k := range f.keys {
		if strings.EqualFold(k, path) {
			found = true
		}
		if len(k) > len(path) && strings.EqualFold(k[:len(path)], path) && k[len(path)] == '\\' {
			found = true
			name := strings.SplitN(k[len(path)+1:], `\`, 2)[0]
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	if !found {
		return nil, os.ErrNotExist
	}
	return out, nil
}

func (f *fakeReg) Values(path string) (map[string]string, error) {
	if err := f.fail[path]; err != nil {
		return nil, err
	}
	for k, v := range f.keys {
		if strings.EqualFold(k, path) {
			return v, nil
		}
	}
	return nil, os.ErrNotExist
}

func newFakeReg() *fakeReg {
	m := msiUserData + `\S-1-5-18`
	u := msiUserData + `\` + sidThem
	return &fakeReg{fail: map[string]error{}, keys: map[string]map[string]string{
		m + `\Products\` + packGUID(pA) + `\InstallProperties`:           {"LocalPackage": `C:\Windows\Installer\a1.msi`, "DisplayName": "Produto A", "Publisher": "Fábrica A", "DisplayVersion": "1.2.3"},
		m + `\Products\` + packGUID(pA) + `\Patches\` + packGUID(patch1): {"State": "1", "DisplayName": "Atualização 1"},
		m + `\Products\` + packGUID(pB) + `\Features`:                    {}, // só anunciado: sem InstallProperties
		m + `\Patches\` + packGUID(patch1):                               {"LocalPackage": `C:\Windows\Installer\p1.msp`},
		m + `\Patches\` + packGUID(patch2):                               {"LocalPackage": `C:\Windows\Installer\p2.msp`}, // registrado, sem produto
		u + `\Products\` + packGUID(pC) + `\InstallProperties`:           {"ManagedLocalPackage": `C:\Windows\Installer\c.msi`, "DisplayName": "Produto C"},
		u + `\Products\nome-invalido\InstallProperties`:                  {"LocalPackage": `C:\x.msi`},
	}}
}

// Cenário 7 (fonte): falha na leitura do Registro.
func TestMsiRegistrySource(t *testing.T) {
	reg := newFakeReg()
	recs, sts := (&msiRegSource{reg: reg}).Collect(context.Background(), func(string) {})
	st := sts[0]
	if !st.complete() || !st.AllUsers || st.ID != "registry" {
		t.Fatalf("leitura normal: %+v", st)
	}
	find := func(kind, code string) *MsiRecord {
		for i := range recs {
			if recs[i].Kind == kind && recs[i].Code == code {
				return &recs[i]
			}
		}
		return nil
	}
	if a := find("product", pA); a == nil || a.Context != "machine" || a.UserSID != "" || a.Name != "Produto A" || a.Version != "1.2.3" || !strings.HasSuffix(a.LocalPackage, "a1.msi") {
		t.Errorf("produto A: %+v", a)
	}
	if c := find("product", pC); c == nil || c.Context != "user" || c.UserSID != sidThem || !strings.HasSuffix(c.LocalPackage, "c.msi") {
		t.Errorf("produto C (de outro usuário, pacote gerenciado): %+v", c)
	}
	if find("product", pB) != nil {
		t.Error("produto só anunciado (sem InstallProperties) não tem pacote em cache")
	}
	if p := find("patch", patch1); p == nil || p.ProductCode != pA || p.State != "applied" || !strings.HasSuffix(p.LocalPackage, "p1.msp") {
		t.Errorf("patch 1: %+v", p)
	}
	if p := find("patch", patch2); p == nil || p.ProductCode != "" || p.State != "registered" {
		t.Errorf("patch registrado sem produto: %+v", p)
	}
	if len(recs) != 4 {
		t.Errorf("quero 4 registros (a chave com nome inválido é ignorada): %d", len(recs))
	}

	// a chave principal não abre: a fonte não respondeu
	reg = newFakeReg()
	reg.fail[msiUserData] = errors.New("acesso negado")
	recs, sts = (&msiRegSource{reg: reg}).Collect(context.Background(), func(string) {})
	if sts[0].OK || !sts[0].Partial || len(recs) != 0 || !strings.Contains(sts[0].Error, "acesso negado") {
		t.Errorf("Registro fechado: %+v", sts[0])
	}
	// um usuário não abre: coleta parcial, o resto fica
	reg = newFakeReg()
	reg.fail[msiUserData+`\`+sidThem+`\Products`] = errors.New("acesso negado")
	recs, sts = (&msiRegSource{reg: reg}).Collect(context.Background(), func(string) {})
	if !sts[0].OK || !sts[0].Partial || sts[0].complete() || len(recs) == 0 {
		t.Errorf("um usuário sem acesso: %+v (%d registros)", sts[0], len(recs))
	}
}

func TestMsiPackedGUID(t *testing.T) {
	// exemplo real: o código do Adobe Acrobat como aparece no Registro
	got, ok := unpackGUID("68AB67CA330100FF7706CB5110E47A00")
	if !ok || got != "{AC76BA86-1033-FF00-7760-BC15014EA700}" {
		t.Errorf("unpackGUID = %q, %v", got, ok)
	}
	if packGUID(got) != "68AB67CA330100FF7706CB5110E47A00" {
		t.Errorf("packGUID = %q", packGUID(got))
	}
	for _, bad := range []string{"", "curto", "68AB67CA330100FF7706CB5110E47A0Z", "68AB67CA330100FF7706CB5110E47A0000"} {
		if _, ok := unpackGUID(bad); ok {
			t.Errorf("%q deveria ser recusado", bad)
		}
	}
}

// Cenário 10: cancelamento da varredura.
func TestMsiAuditCancel(t *testing.T) {
	f := newMsiFixture(t)
	api, _ := f.inventory()
	a := NewMsiAudit(f.dir, []MsiSource{fakeSource{recs: api, sts: []MsiSourceStatus{okStatus("api-products"), okStatus("api-patches")}, wait: true}}, f.prot)
	a.Start(context.Background())
	deadline := time.Now().Add(5 * time.Second)
	for a.Progress().Records == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if p := a.Progress(); !p.Running || p.Phase != "inventory" || p.ScanID != a.ID {
		t.Fatalf("andamento antes de cancelar: %+v", p)
	}
	a.Cancel()
	done := make(chan struct{})
	go func() { a.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a auditoria não parou depois do cancelamento")
	}
	r := a.Result()
	if !r.Cancelled || !r.Partial || r.Coverage.Conclusive {
		t.Errorf("resultado cancelado: cancelada=%v parcial=%v cobertura=%+v", r.Cancelled, r.Partial, r.Coverage)
	}
	for _, e := range r.Entries {
		if e.Class == MsiOrphan {
			t.Errorf("%s virou possível órfão numa análise cancelada", e.Name)
		}
	}
	if p := a.Progress(); p.Running || !p.Cancelled || p.Phase != "done" {
		t.Errorf("andamento depois de cancelar: %+v", p)
	}
	// cancelada antes de começar: termina logo, sem classificar nada como órfão
	b := NewMsiAudit(f.dir, []MsiSource{fakeSource{sts: []MsiSourceStatus{okStatus("registry")}}}, f.prot)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.Start(ctx)
	b.Wait()
	if r := b.Result(); !r.Cancelled || r.Totals.OrphanBytes != 0 {
		t.Errorf("cancelada antes de começar: %+v", r.Totals)
	}
}

// A leitura da pasta não segue links nem junctions, e não muda nada.
func TestMsiAuditReadOnlyAndLinks(t *testing.T) {
	f := newMsiFixture(t)
	fora := filepath.Join(t.TempDir(), "fora")
	write(t, filepath.Join(fora, "grande.bin"), 50000)
	junction(t, filepath.Join(f.dir, "atalho"), fora)
	junction(t, filepath.Join(f.dir, pA, "dentro"), fora)
	before := treeSnapshot(t, f.dir)
	r := f.complete(t)
	m := msiByName(r)
	l := wantClass(t, m, "atalho", MsiUnknown)
	if l.Size != 0 || l.Kind != "link" {
		t.Errorf("a junction não pode ser seguida nem somada: %+v", l)
	}
	if g := m[pA]; g.Size != 70 {
		t.Errorf("a junction dentro da pasta {GUID} foi seguida: tamanho %d", g.Size)
	}
	if after := treeSnapshot(t, f.dir); after != before {
		t.Errorf("a auditoria alterou a pasta:\nantes:  %s\ndepois: %s", before, after)
	}
	// pasta que não existe: erro claro, nada conclusivo
	bad := NewMsiAudit(filepath.Join(f.dir, "nao-existe"), []MsiSource{fakeSource{sts: []MsiSourceStatus{okStatus("registry")}}}, f.prot)
	bad.Start(context.Background())
	bad.Wait()
	if r := bad.Result(); r.Error == "" || !r.Partial || r.Coverage.Conclusive {
		t.Errorf("pasta inexistente: %+v", r)
	}
}

// treeSnapshot lista nomes, tamanhos e datas de tudo na pasta.
func treeSnapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			b.WriteString(p + "\n") // a data das pastas o NTFS atualiza com atraso
			return nil
		}
		b.WriteString(p + "|" + FormatBytes(fi.Size()) + "|" + fi.ModTime().String() + "\n")
		return nil
	})
	return b.String()
}

// Relatórios CSV e JSON.
func TestMsiReports(t *testing.T) {
	f := newMsiFixture(t)
	write(t, filepath.Join(f.dir, "=cmd.msi"), 5) // nome que o Excel leria como fórmula
	r := f.complete(t)
	csv := MsiReportCSV(r)
	if !strings.HasPrefix(csv, string(rune(0xFEFF))+"Classificação;Nome do arquivo;Extensão;") {
		t.Errorf("cabeçalho do CSV: %q", csv[:80])
	}
	lines := strings.Split(strings.TrimSpace(csv), "\r\n")
	if len(lines) != len(r.Entries)+1 {
		t.Errorf("o CSV tem %d linhas, quero %d", len(lines), len(r.Entries)+1)
	}
	for _, want := range []string{"Vinculado;a1.msi;.msi;1000;", "Produto A;Fábrica A;1.2.3;", "Possível órfão;solto.msi;", "Referência ausente;sumiu.msi;.msi;;;", ";'=cmd.msi;", "Produto A, Produto B, Produto C"} {
		if !strings.Contains(csv, want) {
			t.Errorf("o CSV deveria conter %q", want)
		}
	}
	doc, err := MsiReportJSON(r, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Version    string     `json:"versaoDoRaioX"`
		ReadOnly   bool       `json:"somenteLeitura"`
		Conclusive bool       `json:"analiseConclusiva"`
		Totals     MsiTotals  `json:"indicadores"`
		Items      []MsiEntry `json:"itens"`
		Sources    []any      `json:"fontes"`
		Warning    string     `json:"aviso"`
	}
	if err := json.Unmarshal([]byte(doc), &back); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if back.Version != "9.9.9" || !back.ReadOnly || !back.Conclusive || len(back.Items) != len(r.Entries) || len(back.Sources) != 3 || back.Totals.CleanableBytes != 0 || back.Totals.Bytes != r.Totals.Bytes || back.Warning == "" {
		t.Errorf("JSON: %+v", back)
	}
	for _, e := range back.Items {
		if e.Class == MsiLinked && e.Kind != "guiddir" && len(e.Evidence) == 0 {
			t.Errorf("%s: item vinculado sem evidência no relatório", e.Name)
		}
	}
}
