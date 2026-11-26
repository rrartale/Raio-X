package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Os testes usam pastas temporárias reais no Windows (t.TempDir()).

func write(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i % 251)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func setOld(t *testing.T, root string, days int) {
	t.Helper()
	old := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			os.Chtimes(p, old, old)
		}
		return nil
	})
}

func mklinkJ(t *testing.T, link, target string) bool {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Logf("junction não criada: %v %s", err, out)
		return false
	}
	return true
}

func TestScanReadsTreeAndSkipsJunctions(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "videos", "filme.mp4"), 300_000)
	write(t, filepath.Join(root, "docs", "a.pdf"), 20_000)
	write(t, filepath.Join(root, "docs", "sub", "b.docx"), 10_000)
	write(t, filepath.Join(root, "raiz.zip"), 5_000)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "enorme.bin"), 900_000)
	hasJ := mklinkJ(t, filepath.Join(root, "atalho"), outside)

	s := NewScan(root)
	s.Start(context.Background())
	s.Wait()
	sum := s.Summary()
	if sum.Files != 4 {
		t.Fatalf("esperava 4 arquivos, obtive %d", sum.Files)
	}
	if sum.Bytes != 335_000 {
		t.Fatalf("esperava 335000 bytes, obtive %d (junction foi seguida?)", sum.Bytes)
	}
	if hasJ && sum.LinksSkipped < 1 {
		t.Fatalf("a junction deveria ser ignorada e contada")
	}
	lv, err := s.Level(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(lv.Children) != 2 || lv.Children[0].Name != "videos" || lv.Children[1].Size != 30_000 {
		t.Fatalf("nível inesperado: %+v", lv.Children)
	}
	sub, _ := s.Level(filepath.Join(root, "docs"))
	if sub.Size != 30_000 || len(sub.Children) != 1 {
		t.Fatalf("subnível inesperado: %+v", sub)
	}
	top := s.TopFiles(root)
	if len(top) != 4 || top[0].Name != "filme.mp4" {
		t.Fatalf("maiores arquivos inesperados: %+v", top)
	}
	if got := s.TopFiles(filepath.Join(root, "docs")); len(got) != 2 {
		t.Fatalf("filtro por pasta falhou: %d", len(got))
	}
	cats := map[string]int64{}
	for _, c := range sum.Categories {
		cats[c.Key] = c.Bytes
	}
	if cats["video"] != 300_000 || cats["documento"] != 30_000 || cats["compactado"] != 5_000 {
		t.Fatalf("categorias inesperadas: %+v", cats)
	}
}

func TestScanCancelIsPartial(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 60; i++ {
		for j := 0; j < 40; j++ {
			write(t, filepath.Join(root, "d"+itoa(i), "s"+itoa(j), "f.txt"), 10)
		}
	}
	s := NewScan(root)
	s.Start(context.Background())
	s.Cancel()
	s.Wait()
	sum := s.Summary()
	if !sum.Partial || !sum.Cancelled {
		t.Fatalf("análise cancelada deveria ser parcial: %+v", sum)
	}
	if sum.Files >= 2400 {
		t.Logf("aviso: o cancelamento chegou depois de ler tudo (%d arquivos)", sum.Files)
	}
}

func itoa(i int) string {
	return strings.TrimSpace(strings.Repeat(" ", 0) + string(rune('a'+i/26)) + string(rune('a'+i%26)))
}

func TestGuardForbiddenPaths(t *testing.T) {
	g := NewGuard()
	sysRoot := filepath.VolumeName(g.windowsDir) + `\`
	cases := []string{
		sysRoot,
		g.windowsDir,
		filepath.Join(g.windowsDir, "System32"),
		g.profile,
		filepath.Dir(g.profile), // C:\Users (contém o perfil)
	}
	for _, c := range cases {
		if _, err := g.ValidateWorkFolder(c); err == nil {
			t.Errorf("deveria recusar %s", c)
		} else {
			t.Logf("recusado %s: %v", c, err)
		}
	}
	// A raiz continua aceita para leitura
	if _, err := g.ValidateReadFolder(sysRoot); err != nil {
		t.Errorf("a raiz deveria ser aceita para leitura: %v", err)
	}
	ok := t.TempDir()
	if _, err := g.ValidateWorkFolder(ok); err != nil {
		t.Errorf("pasta temporária deveria ser aceita: %v", err)
	}
	// Caminhos relativos e fora da pasta
	if err := EnsureInside(ok, filepath.Join(ok, "..", "fora.txt")); err == nil {
		t.Error("deveria recusar destino fora da pasta de trabalho")
	}
	for _, bad := range []string{`..\x.txt`, `C:\x.txt`, `a\..\..\x`, `CON\x.txt`, `a:b.txt`, `pasta.\x`} {
		if _, err := ValidateRelative(bad); err == nil {
			t.Errorf("ValidateRelative deveria recusar %q", bad)
		}
	}
	// junction dentro da pasta de trabalho apontando para fora
	other := t.TempDir()
	if mklinkJ(t, filepath.Join(ok, "link"), other) {
		if err := EnsureInside(ok, filepath.Join(ok, "link", "x.txt")); err == nil {
			t.Error("deveria bloquear destino através de junction")
		}
		if _, err := g.ValidateWorkFolder(filepath.Join(ok, "link")); err == nil {
			t.Error("deveria recusar junction como pasta de trabalho")
		}
	}
}

func gitAvailable() bool { _, err := exec.LookPath("git"); return err == nil }

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func TestProjectArtifacts(t *testing.T) {
	root := t.TempDir()
	// Projeto parado (100 dias) com node_modules aninhado e dist válido
	old := filepath.Join(root, "app-antigo")
	write(t, filepath.Join(old, "package.json"), 50)
	write(t, filepath.Join(old, "src", "index.js"), 100)
	write(t, filepath.Join(old, "node_modules", "lib", "index.js"), 4000)
	write(t, filepath.Join(old, "node_modules", "lib", "node_modules", "dep", "x.js"), 1000) // aninhado: não conta duas vezes
	write(t, filepath.Join(old, "dist", "bundle.js"), 2000)
	setOld(t, old, 100)
	// Projeto recente
	recent := filepath.Join(root, "app-novo")
	write(t, filepath.Join(recent, "package.json"), 50)
	write(t, filepath.Join(recent, "node_modules", "a.js"), 3000)
	// "build" sem marcador de build: só diagnóstico
	doc := filepath.Join(root, "docs-site")
	write(t, filepath.Join(doc, "README.md"), 10)
	write(t, filepath.Join(doc, "build", "deploy.sh"), 10)
	setOld(t, doc, 200)
	// Python
	py := filepath.Join(root, "py")
	write(t, filepath.Join(py, "main.py"), 10)
	write(t, filepath.Join(py, ".venv", "pyvenv.cfg"), 10)
	write(t, filepath.Join(py, ".venv", "Lib", "x.py"), 500)
	write(t, filepath.Join(py, "__pycache__", "main.cpython-312.pyc"), 300)
	setOld(t, py, 120)
	// Projeto só com artefatos: idade indeterminada
	empty := filepath.Join(root, "so-artefato")
	write(t, filepath.Join(empty, "target", "x.o"), 10)

	// Repositório Git com arquivo versionado dentro de dist
	var gitProj string
	if gitAvailable() {
		gitProj = filepath.Join(root, "repo")
		write(t, filepath.Join(gitProj, "package.json"), 20)
		write(t, filepath.Join(gitProj, "dist", "versionado.js"), 700)
		write(t, filepath.Join(gitProj, "pkg", "package.json"), 20)
		write(t, filepath.Join(gitProj, "pkg", "node_modules", "z.js"), 800)
		runGit(t, gitProj, "init", "-q")
		runGit(t, gitProj, "add", "package.json", "dist/versionado.js", "pkg/package.json")
		runGit(t, gitProj, "commit", "-q", "-m", "x")
	}

	ps := NewProjectScan(root, NewGuard())
	ps.Start(context.Background())
	ps.Wait()
	res := ps.Result()
	by := map[string]Artifact{}
	for _, a := range res.Artifacts {
		rel, _ := filepath.Rel(root, a.Path)
		by[filepath.ToSlash(rel)] = a
	}
	nm := by["app-antigo/node_modules"]
	if !nm.Eligible || nm.Size != 5000 || nm.AgeDays < 99 || nm.Recent {
		t.Fatalf("node_modules antigo inesperado: %+v", nm)
	}
	if _, ok := by["app-antigo/node_modules/lib/node_modules"]; ok {
		t.Fatal("node_modules aninhado não deveria ser listado separadamente")
	}
	if d := by["app-antigo/dist"]; !d.Eligible {
		t.Fatalf("dist com package.json deveria ser elegível: %+v", d)
	}
	if r := by["app-novo/node_modules"]; !r.Recent || !r.AgeKnown {
		t.Fatalf("projeto recente deveria estar marcado: %+v", r)
	}
	if b := by["docs-site/build"]; b.Eligible {
		t.Fatalf("build sem marcador deveria ficar só no diagnóstico: %+v", b)
	}
	if v := by["py/.venv"]; !v.Eligible {
		t.Fatalf(".venv deveria ser elegível: %+v", v)
	}
	if c := by["py/__pycache__"]; !c.Eligible {
		t.Fatalf("__pycache__ deveria ser elegível: %+v", c)
	}
	if e := by["so-artefato/target"]; e.AgeKnown || e.Eligible {
		t.Fatalf("target sem Cargo.toml e sem arquivos deveria ter idade indeterminada e ficar no diagnóstico: %+v", e)
	}
	if gitProj != "" {
		d := by["repo/dist"]
		if d.Eligible || !strings.Contains(d.Reason, "versionado") {
			t.Fatalf("dist com arquivo versionado deveria ficar no diagnóstico: %+v", d)
		}
		n := by["repo/pkg/node_modules"]
		if !n.Eligible || !strings.EqualFold(n.ProjectPath, gitProj) {
			t.Fatalf("node_modules do monorepo deveria pertencer ao repositório e ser elegível: %+v", n)
		}
	}
	var sum int64
	for _, a := range res.Artifacts {
		if a.Eligible {
			sum += a.Size
		}
	}
	if sum != res.Recoverable {
		t.Fatalf("total recuperável inconsistente: %d x %d", sum, res.Recoverable)
	}
}

func TestExtraArtifactKinds(t *testing.T) {
	root := t.TempDir()
	// projeto Node com tmp limpo, .cache, coverage e temp com documento pessoal
	app := filepath.Join(root, "app")
	write(t, filepath.Join(app, "package.json"), 10)
	write(t, filepath.Join(app, "index.js"), 10)
	write(t, filepath.Join(app, "tmp", "upload-123.bin"), 300)
	write(t, filepath.Join(app, ".cache", "x.json"), 200)
	write(t, filepath.Join(app, "coverage", "lcov.info"), 100)
	write(t, filepath.Join(app, "temp", "contrato-assinado.pdf"), 100)
	write(t, filepath.Join(app, ".tmp", "script.ts"), 50) // código-fonte
	// projeto Python com cache marcado por CACHEDIR.TAG
	py := filepath.Join(root, "py")
	write(t, filepath.Join(py, "main.py"), 10)
	os.MkdirAll(filepath.Join(py, ".pytest_cache"), 0o755)
	os.WriteFile(filepath.Join(py, ".pytest_cache", "CACHEDIR.TAG"), []byte(cacheDirTagSig+"\n"), 0o644)
	// .NET
	cs := filepath.Join(root, "api")
	write(t, filepath.Join(cs, "Api.csproj"), 10)
	write(t, filepath.Join(cs, "obj", "Debug", "Api.AssemblyInfo.cs"), 50)
	write(t, filepath.Join(cs, "bin", "Debug", "net8.0", "Api.dll"), 500)
	// bin com scripts num projeto Node: só diagnóstico
	write(t, filepath.Join(app, "bin", "deploy.sh"), 20)
	// vendor do Composer
	php := filepath.Join(root, "site-php")
	write(t, filepath.Join(php, "composer.json"), 10)
	write(t, filepath.Join(php, "composer.lock"), 10)
	write(t, filepath.Join(php, "vendor", "autoload.php"), 10)
	write(t, filepath.Join(php, "vendor", "monolog", "Logger.php"), 400)
	// vendor do Go
	gop := filepath.Join(root, "svc-go")
	write(t, filepath.Join(gop, "go.mod"), 10)
	write(t, filepath.Join(gop, "vendor", "modules.txt"), 10)
	write(t, filepath.Join(gop, "vendor", "github.com", "x", "y.go"), 100)
	// vendor copiado à mão num site estático: só diagnóstico
	web := filepath.Join(root, "web")
	write(t, filepath.Join(web, "package.json"), 10)
	write(t, filepath.Join(web, "vendor", "jquery.min.js"), 90)
	// out do Next.js export e out solto sem projeto
	nx := filepath.Join(root, "next-site")
	write(t, filepath.Join(nx, "package.json"), 10)
	write(t, filepath.Join(nx, "next.config.js"), 10)
	write(t, filepath.Join(nx, "out", "index.html"), 300)
	write(t, filepath.Join(root, "relatorios", "out", "resultado.csv"), 30)
	// .idea do JetBrains e .idea sem arquivos típicos
	jb := filepath.Join(root, "kotlin-app")
	write(t, filepath.Join(jb, "build.gradle.kts"), 10)
	write(t, filepath.Join(jb, ".idea", "workspace.xml"), 200)
	write(t, filepath.Join(jb, ".idea", "misc.xml"), 50)
	write(t, filepath.Join(nx, ".idea", "notas.txt"), 10)
	// .gradle do Gradle (com e sem build.gradle ao lado) e .dart_tool do Flutter
	write(t, filepath.Join(jb, ".gradle", "8.5", "checksums", "checksums.lock"), 400)
	write(t, filepath.Join(root, "solto", "notas.txt"), 10)
	write(t, filepath.Join(root, "solto", ".gradle", "x.bin"), 40)
	fl := filepath.Join(root, "flutter-app")
	write(t, filepath.Join(fl, "pubspec.yaml"), 10)
	write(t, filepath.Join(fl, "lib", "main.dart"), 10)
	write(t, filepath.Join(fl, ".dart_tool", "package_config.json"), 300)
	write(t, filepath.Join(root, "dart-solto", ".dart_tool", "x.json"), 30)
	// temp solto, fora de projeto
	write(t, filepath.Join(root, "temp", "coisa.bin"), 10)
	// tmp dentro de node_modules nunca deve aparecer
	write(t, filepath.Join(app, "node_modules", "pkg", "tmp", "x.js"), 10)
	setOld(t, root, 100)

	ps := NewProjectScan(root, NewGuard())
	ps.Start(context.Background())
	ps.Wait()
	by := map[string]Artifact{}
	for _, a := range ps.Result().Artifacts {
		rel, _ := filepath.Rel(root, a.Path)
		by[filepath.ToSlash(rel)] = a
	}
	expect := map[string]bool{
		"app/tmp": true, "app/.cache": true, "app/coverage": true, "py/.pytest_cache": true, "api/obj": true,
		"app/temp": false, "app/.tmp": false, "temp": false,
		"api/bin": true, "app/bin": false, "site-php/vendor": true, "svc-go/vendor": true, "web/vendor": false,
		"next-site/out": true, "relatorios/out": false, "kotlin-app/.idea": true, "next-site/.idea": false,
		"kotlin-app/.gradle": true, "solto/.gradle": false, "flutter-app/.dart_tool": true, "dart-solto/.dart_tool": false,
	}
	if by["kotlin-app/.idea"].Group != "ide" {
		t.Errorf(".idea deveria estar no grupo ide: %+v", by["kotlin-app/.idea"])
	}
	for k, want := range expect {
		a, ok := by[k]
		if !ok {
			t.Errorf("%s não foi encontrado", k)
			continue
		}
		if a.Eligible != want {
			t.Errorf("%s: elegível=%v, esperado %v (%s)", k, a.Eligible, want, a.Reason)
		}
		t.Logf("%-18s elegível=%-5v %s", k, a.Eligible, a.Reason)
	}
	if _, ok := by["app/node_modules/pkg/tmp"]; ok {
		t.Error("não deveria procurar dentro de node_modules")
	}
	if by["app/tmp"].Group != "temp" || by["app/tmp"].Label == "" {
		t.Errorf("grupo/rótulo ausentes: %+v", by["app/tmp"])
	}

	// vendor do Go versionado no Git: preservado
	if gitAvailable() {
		gv := filepath.Join(t.TempDir(), "svc")
		write(t, filepath.Join(gv, "go.mod"), 10)
		write(t, filepath.Join(gv, "main.go"), 10)
		write(t, filepath.Join(gv, "vendor", "modules.txt"), 10)
		write(t, filepath.Join(gv, "vendor", "a", "b.go"), 10)
		runGit(t, gv, "init", "-q")
		runGit(t, gv, "add", ".")
		runGit(t, gv, "commit", "-q", "-m", "x")
		pg := NewProjectScan(filepath.Dir(gv), NewGuard(), "vendor")
		pg.Start(context.Background())
		pg.Wait()
		r := pg.Result().Artifacts
		if len(r) != 1 || r[0].Eligible || !strings.Contains(r[0].Reason, "versionado") {
			t.Errorf("vendor versionado deveria ficar no diagnóstico: %+v", r)
		}
		// .idea parcialmente versionada (comum: misc.xml no Git)
		ji := filepath.Join(t.TempDir(), "jb")
		write(t, filepath.Join(ji, "pom.xml"), 10)
		write(t, filepath.Join(ji, ".idea", "misc.xml"), 10)
		write(t, filepath.Join(ji, ".idea", "workspace.xml"), 10)
		runGit(t, ji, "init", "-q")
		runGit(t, ji, "add", "pom.xml", ".idea/misc.xml")
		runGit(t, ji, "commit", "-q", "-m", "x")
		pi := NewProjectScan(filepath.Dir(ji), NewGuard(), ".idea")
		pi.Start(context.Background())
		pi.Wait()
		ri := pi.Result().Artifacts
		if len(ri) != 1 || ri[0].Eligible {
			t.Errorf(".idea com arquivo versionado deveria ficar no diagnóstico: %+v", ri)
		}
	}

	// Filtro por nomes: só "tmp"
	ps2 := NewProjectScan(root, NewGuard(), "tmp")
	ps2.Start(context.Background())
	ps2.Wait()
	for _, a := range ps2.Result().Artifacts {
		if a.Kind != "tmp" {
			t.Errorf("com filtro só tmp, apareceu %s", a.Path)
		}
	}
	if len(ps2.Result().Artifacts) != 1 {
		t.Errorf("esperava 1 tmp, obtive %d", len(ps2.Result().Artifacts))
	}
}

// Analisar uma pasta que contém o perfil (como C:\Users) é permitido, mas a
// limpeza fica bloqueada; o app sugere subpastas permitidas e deixa limitar a
// limpeza a uma delas sem refazer a busca.
func TestProjectSuggestionsAndRestrict(t *testing.T) {
	root := t.TempDir()
	users := filepath.Join(root, "Users")
	g := NewGuard()
	g.profile = filepath.Join(users, "fake")
	mk := func(p string, nm int) {
		write(t, filepath.Join(p, "package.json"), 20)
		write(t, filepath.Join(p, "index.ts"), 20)
		write(t, filepath.Join(p, "node_modules", "x.js"), nm)
		setOld(t, p, 120)
	}
	mk(filepath.Join(users, "fake", "Code", "app"), 5000)
	mk(filepath.Join(users, "fake", "Code", "api"), 3000)
	mk(filepath.Join(users, "fake", "Docs", "site"), 1000)
	mk(filepath.Join(users, "other", "proj"), 2000)

	ps := NewProjectScan(users, g, "node_modules")
	ps.Start(context.Background())
	ps.Wait()
	res := ps.Result()
	if res.WorkOK || !strings.Contains(res.WorkReason, "contém a sua pasta de perfil") {
		t.Fatalf("limpeza deveria estar bloqueada com motivo claro: ok=%v %q", res.WorkOK, res.WorkReason)
	}
	if len(res.Artifacts) != 4 {
		t.Fatalf("esperava 4 node_modules, veio %d", len(res.Artifacts))
	}
	var sug []string
	for _, s := range res.Suggestions {
		rel, _ := filepath.Rel(users, s.Path)
		sug = append(sug, rel)
	}
	want := []string{`fake\Code`, `other`, `fake\Docs`}
	if strings.Join(sug, "|") != strings.Join(want, "|") {
		t.Fatalf("sugestões = %v, esperava %v", sug, want)
	}
	if res.Suggestions[0].Eligible != 2 || res.Suggestions[0].Recoverable != 8000 {
		t.Fatalf("sugestão Code = %+v", res.Suggestions[0])
	}
	// Limpeza recusada enquanto a pasta de trabalho é a analisada
	if _, err := ps.Clean([]string{res.Artifacts[0].ID}, nil); err == nil {
		t.Fatal("Clean deveria recusar a pasta que contém o perfil")
	}
	// Restringir ao perfil, a algo fora da análise ou à própria raiz bloqueada
	if _, err := ps.Restrict(g.profile); err == nil {
		t.Fatal("Restrict deveria recusar o perfil inteiro")
	}
	if _, err := ps.Restrict(t.TempDir()); err == nil {
		t.Fatal("Restrict deveria recusar pasta fora da análise")
	}
	r2, err := ps.Restrict(res.Suggestions[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !r2.WorkOK || !r2.Narrowed || len(r2.Artifacts) != 2 || r2.Recoverable != 8000 || len(r2.Top) != 2 {
		t.Fatalf("restrição: ok=%v narrowed=%v n=%d rec=%d", r2.WorkOK, r2.Narrowed, len(r2.Artifacts), r2.Recoverable)
	}
	// IDs de fora da subpasta não são mais aceitos na limpeza
	ps.mu.Lock()
	_, outside := ps.byID[res.Artifacts[len(res.Artifacts)-1].ID]
	ps.mu.Unlock()
	for _, a := range r2.Artifacts {
		if !IsWithin(res.Suggestions[0].Path, a.Path, false) {
			t.Fatalf("artefato fora da subpasta: %s", a.Path)
		}
	}
	if outside {
		t.Fatal("artefato de fora da subpasta continua disponível para limpeza")
	}
	back, err := ps.Restrict("")
	if err != nil || back.WorkOK || len(back.Artifacts) != 4 || back.Narrowed {
		t.Fatalf("voltar à análise inteira: %v ok=%v n=%d", err, back.WorkOK, len(back.Artifacts))
	}
}

func TestPlanConflictsEditAndUndo(t *testing.T) {
	g := NewGuard()
	root := t.TempDir()
	write(t, filepath.Join(root, "boleto-luz-marco.pdf"), 100)
	write(t, filepath.Join(root, "NF-e 1234.pdf"), 110)
	write(t, filepath.Join(root, "Screenshot 2026-01-02.png"), 120)
	write(t, filepath.Join(root, "orcamento.xlsx"), 130)
	write(t, filepath.Join(root, "setup.exe"), 140)
	write(t, filepath.Join(root, "foto.jpg"), 150)
	write(t, filepath.Join(root, "foto (1).jpg"), 150) // duplicado idêntico
	write(t, filepath.Join(root, "sem-regra.xyz"), 10)
	// conflito: já existe Planilhas\orcamento.xlsx
	write(t, filepath.Join(root, "Planilhas", "orcamento.xlsx"), 999)

	p, err := BuildPlan(root, g)
	if err != nil {
		t.Fatal(err)
	}
	find := func(name, action string) *PlanItem {
		for i := range p.Items {
			if p.Items[i].Name == name && p.Items[i].Action == action {
				return &p.Items[i]
			}
		}
		t.Fatalf("item %s/%s não encontrado", name, action)
		return nil
	}
	wantDest := map[string]string{
		"boleto-luz-marco.pdf":      `Boletos\boleto-luz-marco.pdf`,
		"NF-e 1234.pdf":             `Notas fiscais\NF-e 1234.pdf`,
		"Screenshot 2026-01-02.png": `Prints\Screenshot 2026-01-02.png`,
		"setup.exe":                 `Instaladores\setup.exe`,
		"foto.jpg":                  `Fotos\foto.jpg`,
	}
	for n, d := range wantDest {
		if it := find(n, "move"); it.DestRel != d {
			t.Errorf("%s: destino %q, esperado %q", n, it.DestRel, d)
		}
	}
	if it := find("sem-regra.xyz", "move"); it.Selected {
		t.Error("arquivo sem regra deveria ficar desmarcado")
	}
	orc := find("orcamento.xlsx", "move")
	if orc.ConflictKind != "exists" || p.Counts.Unresolved == 0 {
		t.Fatalf("conflito de nome não detectado: %+v", orc)
	}
	// Execução bloqueada enquanto houver conflito
	j, _ := NewJournal(t.TempDir())
	if _, err := p.Execute(context.Background(), g, j, p.Counts.Moves, 0); err == nil {
		t.Fatal("execução deveria ser bloqueada com conflito pendente")
	}
	// Edição da prévia: resolve renomeando, muda um destino e desmarca outro
	var edits []PlanEdit
	for _, it := range p.Items {
		e := PlanEdit{ID: it.ID, Selected: it.Selected, DestRel: it.DestRel, Resolution: it.Resolution}
		switch it.Name {
		case "orcamento.xlsx":
			e.Resolution = "rename"
		case "boleto-luz-marco.pdf":
			e.DestRel = `Contas\2026\luz-marco.pdf`
		case "setup.exe":
			e.Selected = false
		}
		edits = append(edits, e)
	}
	p.ApplyEdits(edits)
	if p.Counts.Unresolved != 0 {
		t.Fatalf("ainda há conflitos: %+v", p.Items)
	}
	if orc := find("orcamento.xlsx", "move"); !strings.HasSuffix(orc.FinalRel, `orcamento (2).xlsx`) {
		t.Fatalf("renomeação esperada, obtive %s", orc.FinalRel)
	}
	// destino inválido editado
	bad := []PlanEdit{}
	for _, it := range p.Items {
		e := PlanEdit{ID: it.ID, Selected: it.Selected, DestRel: it.DestRel, Resolution: it.Resolution}
		if it.Name == "foto.jpg" {
			e.DestRel = `..\fora\foto.jpg`
		}
		bad = append(bad, e)
	}
	p.ApplyEdits(bad)
	if find("foto.jpg", "move").ConflictKind != "invalid" {
		t.Fatal("destino fora da pasta deveria ser recusado")
	}
	p.ApplyEdits(edits) // volta

	// Duplicados: hash só ao verificar; enviado à Lixeira desmarcado por padrão
	if err := p.VerifyDuplicates(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	dup := find("foto (1).jpg", "trash")
	if dup.Selected || !strings.HasSuffix(dup.KeepPath, "foto.jpg") {
		t.Fatalf("duplicado deveria vir desmarcado e preservar foto.jpg: %+v", dup)
	}
	// Seleciona o envio do duplicado à Lixeira (desmarcando a movimentação dele)
	edits = nil
	for _, it := range p.Items {
		e := PlanEdit{ID: it.ID, Selected: it.Selected, DestRel: it.DestRel, Resolution: it.Resolution}
		if it.Name == "foto (1).jpg" {
			e.Selected = it.Action == "trash"
		}
		if it.Name == "orcamento.xlsx" {
			e.Resolution = "rename"
		}
		edits = append(edits, e)
	}
	p.ApplyEdits(edits)
	if p.Counts.Unresolved != 0 || p.Counts.Trash != 1 {
		t.Fatalf("contagens inesperadas: %+v", p.Counts)
	}
	// Alteração depois da prévia: o arquivo deve ser preservado
	write(t, filepath.Join(root, "NF-e 1234.pdf"), 111)

	moves, trash := p.Counts.Moves, p.Counts.Trash
	res, err := p.Execute(context.Background(), g, j, moves, trash)
	if err != nil {
		t.Fatal(err)
	}
	if res.Trashed != 1 {
		t.Fatalf("esperava 1 duplicado na Lixeira: %+v", res)
	}
	if res.Preserved != 1 || res.Moved != moves-1 {
		t.Fatalf("o arquivo alterado deveria ser preservado: %+v", res)
	}
	if !exists(filepath.Join(root, "Contas", "2026", "luz-marco.pdf")) || !exists(filepath.Join(root, "Planilhas", "orcamento (2).xlsx")) {
		t.Fatal("arquivos não chegaram ao destino editado")
	}
	if !exists(filepath.Join(root, "Planilhas", "orcamento.xlsx")) {
		t.Fatal("o arquivo existente deveria ser preservado")
	}
	if exists(filepath.Join(root, "foto (1).jpg")) {
		t.Fatal("o duplicado deveria ter ido para a Lixeira")
	}

	// Desfazer após "reabrir" (novo Journal no mesmo diretório), com caminho original ocupado
	write(t, filepath.Join(root, "Screenshot 2026-01-02.png"), 5)
	j2, _ := NewJournal(j.Dir())
	ops := j2.List()
	if len(ops) != 1 || ops[0].MovesPending != moves-1 || len(ops[0].Trashed) != 1 {
		t.Fatalf("histórico inesperado: %+v", ops)
	}
	ur, err := j2.Undo(ops[0].ID, g)
	if err != nil {
		t.Fatal(err)
	}
	if ur.Conflicts != 1 || ur.Restored != moves-2 {
		t.Fatalf("desfazer inesperado: %+v", ur)
	}
	if !exists(filepath.Join(root, "boleto-luz-marco.pdf")) || !exists(filepath.Join(root, "Screenshot 2026-01-02 (restaurado).png")) {
		t.Fatal("arquivos não voltaram para a origem")
	}
	if exists(filepath.Join(root, "Contas")) {
		t.Fatal("pastas criadas vazias deveriam ser removidas no desfazer")
	}
	if fi, _ := os.Stat(filepath.Join(root, "Screenshot 2026-01-02.png")); fi.Size() != 5 {
		t.Fatal("o arquivo que ocupava o caminho original deveria ser preservado")
	}
	if ops := j2.List(); ops[0].MovesPending != 0 {
		t.Fatalf("todas as movimentações deveriam constar como desfeitas: %+v", ops[0])
	}
}

func TestCleanArtifactsRecycleAndRevalidation(t *testing.T) {
	g := NewGuard()
	root := t.TempDir()
	a := filepath.Join(root, "a")
	write(t, filepath.Join(a, "package.json"), 10)
	write(t, filepath.Join(a, "node_modules", "x.js"), 1000)
	b := filepath.Join(root, "b")
	write(t, filepath.Join(b, "package.json"), 10)
	write(t, filepath.Join(b, "node_modules", "y.js"), 1000)
	setOld(t, root, 120)
	ps := NewProjectScan(root, g)
	ps.Start(context.Background())
	ps.Wait()
	res := ps.Result()
	if !res.WorkOK || len(res.Artifacts) != 2 {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	var ids []string
	for _, ar := range res.Artifacts {
		ids = append(ids, ar.ID)
	}
	// "b" muda depois da análise: deve ser preservada
	time.Sleep(20 * time.Millisecond)
	write(t, filepath.Join(b, "node_modules", "novo.js"), 10)
	j, _ := NewJournal(t.TempDir())
	cr, err := ps.Clean(ids, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(cr.Sent) != 1 || len(cr.Preserved) != 1 {
		t.Fatalf("esperava 1 enviada e 1 preservada: %+v", cr)
	}
	if exists(filepath.Join(a, "node_modules")) {
		t.Fatal("node_modules de 'a' deveria estar na Lixeira")
	}
	if !exists(filepath.Join(a, "package.json")) {
		t.Fatal("o código do projeto deve ser preservado")
	}
	if !exists(filepath.Join(b, "node_modules")) {
		t.Fatal("pasta alterada deveria ser preservada")
	}
	t.Logf("preservada: %s", cr.Preserved[0].Reason)
}

func TestWorkFolderAccessDenied(t *testing.T) {
	g := NewGuard()
	dir := filepath.Join(t.TempDir(), "negada")
	os.Mkdir(dir, 0o755)
	user := os.Getenv("USERNAME")
	if out, err := exec.Command("icacls", dir, "/deny", user+":(OI)(CI)(RD)").CombinedOutput(); err != nil {
		t.Skipf("icacls indisponível: %v %s", err, out)
	}
	defer exec.Command("icacls", dir, "/remove:d", user).Run()
	_, err := g.ValidateReadFolder(dir)
	if err == nil || !strings.Contains(err.Error(), "negou acesso") {
		t.Fatalf("esperava acesso negado explicado, obtive %v", err)
	}
	if _, err := BuildPlan(dir, g); err == nil {
		t.Fatal("a organização deveria ser encerrada com acesso negado")
	}
}

func TestGitIndexParser(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git não instalado")
	}
	for _, ver := range []string{"2", "3", "4"} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "a", "b.txt"), 1)
		write(t, filepath.Join(dir, "a", "bb", "c.txt"), 1)
		write(t, filepath.Join(dir, "z.txt"), 1)
		runGit(t, dir, "init", "-q")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "update-index", "--index-version", ver)
		idx, err := LoadGitIndex(dir)
		if err != nil {
			t.Fatalf("v%s: %v", ver, err)
		}
		if idx.Len() != 3 {
			t.Fatalf("v%s: esperava 3, obtive %d", ver, idx.Len())
		}
		if n, _ := idx.TrackedUnder(filepath.Join(dir, "a")); n != 2 {
			t.Fatalf("v%s: esperava 2 em a/, obtive %d", ver, n)
		}
		if n, _ := idx.TrackedUnder(filepath.Join(dir, "a", "b")); n != 0 {
			t.Fatalf("v%s: prefixo não deveria casar a/bb", ver)
		}
	}
}

func TestNormalizeDupName(t *testing.T) {
	cases := map[string]string{
		"foto (1).jpg":             "foto.jpg",
		"Relatório - Cópia.pdf":    "relatório.pdf",
		"Cópia de contrato.docx":   "contrato.docx",
		"planilha - Copy (2).xlsx": "planilha.xlsx",
	}
	for in, want := range cases {
		if got := NormalizeDupName(in); got != want {
			t.Errorf("%s => %s, esperado %s", in, got, want)
		}
	}
}

func TestRecycleCheckFixedDrive(t *testing.T) {
	ok, reason := RecycleCheck(t.TempDir(), 10)
	if !ok {
		t.Fatalf("a pasta temporária em disco fixo deveria ter Lixeira: %s", reason)
	}
	if ok, _ := RecycleCheck(`\\servidor\pasta\x`, 10); ok {
		t.Fatal("pasta de rede não deveria aceitar Lixeira")
	}
}

func TestListDrives(t *testing.T) {
	ds, err := ListDrives()
	if err != nil || len(ds) == 0 {
		t.Fatalf("nenhuma unidade: %v", err)
	}
	for _, d := range ds {
		t.Logf("%s %q %s %s %s total=%s livre=%s", d.Letter, d.Label, d.Kind, d.Media, d.Bus, FormatBytes(d.Total), FormatBytes(d.Free))
	}
}
