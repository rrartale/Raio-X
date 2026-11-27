package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// repoFixture monta um repositório com worktrees, clones, builds e
// temporários parecidos com os de um projeto real.
func repoFixture(t *testing.T) (root, temp string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "meurepo")
	write(t, filepath.Join(root, "main.go"), 100)
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".tmp/\nbuild/bin/\n/outputs/*\n!/outputs/go.mod\n.env\nworktrees/\n"), 0o644)
	write(t, filepath.Join(root, "outputs", "go.mod"), 10)
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	os.WriteFile(filepath.Join(root, "docs", "evidencias.md"), []byte("Ver outputs/evid-citada para as capturas.\n"), 0o644)
	runGit(t, root, "init", "-q", "-b", "main")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "inicial")

	// worktree integrado e limpo
	runGit(t, root, "worktree", "add", "-q", "-b", "feat-ok", filepath.Join(root, "worktrees", "ok"), "main")
	// worktree com commit exclusivo
	wtu := filepath.Join(root, "worktrees", "unico")
	runGit(t, root, "worktree", "add", "-q", "-b", "feat-unico", wtu, "main")
	write(t, filepath.Join(wtu, "novo.go"), 50)
	runGit(t, wtu, "add", ".")
	runGit(t, wtu, "commit", "-q", "-m", "trabalho exclusivo")
	// worktree com alteração sem commit
	wtd := filepath.Join(root, "worktrees", "sujo")
	runGit(t, root, "worktree", "add", "-q", "-b", "feat-sujo", wtd, "main")
	write(t, filepath.Join(wtd, "main.go"), 120)

	// clones dentro de .tmp
	runGit(t, root, "clone", "-q", root, filepath.Join(root, ".tmp", "clone-igual"))
	cu := filepath.Join(root, ".tmp", "clone-unico")
	runGit(t, root, "clone", "-q", root, cu)
	os.WriteFile(filepath.Join(cu, "so-aqui.txt"), []byte("conteúdo que só existe no clone"), 0o644)
	runGit(t, cu, "add", ".")
	runGit(t, cu, "commit", "-q", "-m", "exclusivo do clone")
	write(t, filepath.Join(root, ".tmp", "incompleto", ".git", "objects", "pack", "pack-1.pack"), 300)
	write(t, filepath.Join(root, ".tmp", "rascunho", "notas.txt"), 40)

	// builds, evidências, segredo e arquivo novo
	write(t, filepath.Join(root, "build", "bin", "app.exe"), 2000)
	write(t, filepath.Join(root, "outputs", "evid-citada", "tela.png"), 500)
	write(t, filepath.Join(root, "outputs", "evid-solta", "tela.png"), 500)
	write(t, filepath.Join(root, ".env"), 20)
	write(t, filepath.Join(root, "rascunho-novo.go"), 30)

	// sobra na Temp com o nome do projeto
	temp = filepath.Join(base, "Temp")
	write(t, filepath.Join(temp, "meurepo-check-123", "x.txt"), 10)
	write(t, filepath.Join(temp, "outra-coisa", "y.txt"), 10)

	setOld(t, root, 30)
	setOld(t, temp, 30)
	return root, temp
}

func runAudit(t *testing.T, root, temp string) *RepoAudit {
	t.Helper()
	ra := NewRepoAudit(root, NewGuard())
	ra.tempDir = temp
	ra.Start(context.Background())
	ra.Wait()
	return ra
}

func itemByRel(res RepoAuditResult, rel string) *RepoItem {
	for i := range res.Items {
		if strings.EqualFold(filepath.ToSlash(res.Items[i].Rel), rel) {
			return &res.Items[i]
		}
	}
	return nil
}

func TestRepoAuditRecommendations(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git não instalado")
	}
	root, temp := repoFixture(t)
	ra := runAudit(t, root, temp)
	res := ra.Result()
	if !res.GitFound {
		t.Fatal("deveria encontrar o git")
	}
	want := map[string]string{
		"worktrees/ok":        RecDelete,
		"worktrees/unico":     RecKeep,
		"worktrees/sujo":      RecKeep,
		".tmp/clone-igual":    RecDelete,
		".tmp/clone-unico":    RecKeep,
		".tmp/incompleto":     RecDelete,
		".tmp/rascunho":       RecDelete,
		"build/bin/app.exe":   RecRebuild,
		"outputs/evid-citada": RecDecide,
		"outputs/evid-solta":  RecDecide,
		".env":                RecKeep,
		"rascunho-novo.go":    RecKeep,
		"meurepo-check-123":   RecDelete,
	}
	for rel, rec := range want {
		it := itemByRel(res, rel)
		if it == nil {
			var got []string
			for _, x := range res.Items {
				got = append(got, filepath.ToSlash(x.Rel))
			}
			t.Errorf("item %s não encontrado; itens: %v", rel, got)
			continue
		}
		if it.Rec != rec {
			t.Errorf("%s: recomendação %s, esperado %s (%s)", rel, it.Rec, rec, it.Reason)
		}
		if it.Size <= 0 && it.Kind != "worktree" {
			t.Errorf("%s: tamanho não medido", rel)
		}
	}
	if it := itemByRel(res, "outputs/evid-citada"); it != nil && !containsStr(it.Badges, "citado nos docs") {
		t.Errorf("evid-citada deveria ter o selo de citação: %v", it.Badges)
	}
	if itemByRel(res, "outra-coisa") != nil {
		t.Error("pasta da Temp sem o nome do projeto não deveria aparecer")
	}
	if itemByRel(res, "outputs/go.mod") != nil {
		t.Error("arquivo versionado não deveria aparecer")
	}
	if it := itemByRel(res, "worktrees/unico"); it != nil && !strings.Contains(it.Reason, "commit") {
		t.Errorf("motivo do worktree exclusivo deveria citar commits: %s", it.Reason)
	}
}

func TestRepoAuditCleanSendsAndPrunes(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git não instalado")
	}
	root, temp := repoFixture(t)
	ra := runAudit(t, root, temp)
	res := ra.Result()
	wt := itemByRel(res, "worktrees/ok")
	keep := itemByRel(res, "worktrees/unico")
	if wt == nil || keep == nil {
		t.Fatal("worktrees não encontrados")
	}
	if keep.Selectable {
		t.Fatal("worktree com commit exclusivo não pode ser selecionável")
	}
	j, err := NewJournal(filepath.Join(t.TempDir(), "ops"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := ra.Clean(context.Background(), []string{wt.ID, keep.ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Sent) != 1 || !samePath(out.Sent[0].Path, wt.Path) {
		t.Fatalf("deveria enviar só o worktree integrado: %+v", out)
	}
	if len(out.Preserved) != 1 {
		t.Errorf("o worktree exclusivo deveria ser preservado: %+v", out.Preserved)
	}
	if exists(wt.Path) {
		t.Error("o worktree enviado continua no disco")
	}
	if !out.Pruned {
		t.Errorf("deveria limpar o registro do worktree: %s", out.PruneNote)
	}
	if list := gitOut(t, root, "worktree", "list"); strings.Contains(filepath.ToSlash(list), "worktrees/ok") {
		t.Errorf("o registro do worktree enviado continua: %s", list)
	}
	if gitOut(t, root, "branch", "--list", "feat-ok") == "" {
		t.Error("a branch do worktree deveria continuar no repositório")
	}
}

func TestRepoAuditRevalidatesChangedWorktree(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git não instalado")
	}
	root, temp := repoFixture(t)
	ra := runAudit(t, root, temp)
	wt := itemByRel(ra.Result(), "worktrees/ok")
	if wt == nil || wt.Rec != RecDelete {
		t.Fatalf("worktree integrado deveria ser recomendado: %+v", wt)
	}
	// depois da análise, alguém começa a trabalhar no worktree
	write(t, filepath.Join(wt.Path, "main.go"), 999)
	j, _ := NewJournal(filepath.Join(t.TempDir(), "ops"))
	out, err := ra.Clean(context.Background(), []string{wt.ID}, j)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Sent) != 0 || len(out.Preserved) != 1 {
		t.Fatalf("o worktree alterado deveria ser preservado: %+v", out)
	}
	if !exists(wt.Path) {
		t.Error("o worktree alterado não pode sair do lugar")
	}
}

func TestRepoAuditNotARepo(t *testing.T) {
	dir := t.TempDir()
	ra := runAudit(t, dir, t.TempDir())
	res := ra.Result()
	if len(res.Items) != 0 || len(res.Warnings) == 0 {
		t.Errorf("pasta sem .git deveria só avisar: %+v", res)
	}
}

func TestParseWorktreesAndStatus(t *testing.T) {
	wts := parseWorktrees("worktree C:/r\nHEAD aaa\nbranch refs/heads/main\n\nworktree C:/r/wt\nHEAD bbb\ndetached\nprunable gitdir file points to non-existent location\n\n")
	if len(wts) != 2 || wts[0].Branch != "main" || !wts[1].Detached || !wts[1].Prunable {
		t.Fatalf("worktrees: %+v", wts)
	}
	st := parseStatusZ("!! .tmp/\x00?? novo.go\x00R  b.go\x00a.go\x00 M c.go\x00")
	if len(st) != 4 || st[0].Code != "!!" || st[1].Path != "novo.go" || st[2].Path != "b.go" || st[3].Path != "c.go" {
		t.Fatalf("status: %+v", st)
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
