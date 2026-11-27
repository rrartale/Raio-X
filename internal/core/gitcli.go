package core

// Acesso ao Git instalado (git.exe), usado pela análise de sobras de
// repositório. É uma dependência opcional, como o Docker: sem o Git, a análise
// ainda lista e mede tudo, mas não confirma integração de commits e por isso
// nunca recomenda apagar worktrees ou clones.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// gitExe localiza o git.exe no PATH ou na instalação padrão do Git for Windows.
func gitExe() string {
	if p, err := exec.LookPath("git.exe"); err == nil {
		return p
	}
	for _, base := range []string{os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		if base == "" {
			continue
		}
		p := filepath.Join(base, "Git", "cmd", "git.exe")
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// gitCLI executa comandos somente de leitura do Git, sem janela e sem travas
// opcionais (--no-optional-locks), para não disputar o índice com outras
// ferramentas abertas no mesmo repositório.
type gitCLI struct {
	exe     string
	timeout time.Duration
}

func newGitCLI() *gitCLI {
	exe := gitExe()
	if exe == "" {
		return nil
	}
	return &gitCLI{exe: exe, timeout: 2 * time.Minute}
}

func (g *gitCLI) cmd(ctx context.Context, dir string, stdin []byte, args ...string) (string, error) {
	c, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	full := append([]string{"--no-optional-locks", "-c", "core.quotepath=false", "-c", "color.ui=false", "-C", dir}, args...)
	cmd := hiddenCmd(c, g.exe, full...)
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_PAGER=", "PAGER=")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return out.String(), fmt.Errorf("git %s: %v %s", args[0], err, msg)
	}
	return out.String(), nil
}

func (g *gitCLI) run(ctx context.Context, dir string, args ...string) (string, error) {
	return g.cmd(ctx, dir, nil, args...)
}

// ok indica se o comando terminou com sucesso (por exemplo, merge-base --is-ancestor).
func (g *gitCLI) ok(ctx context.Context, dir string, args ...string) bool {
	_, err := g.run(ctx, dir, args...)
	return err == nil
}

func (g *gitCLI) line(ctx context.Context, dir string, args ...string) string {
	out, err := g.run(ctx, dir, args...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// gitWorktree é um bloco de "git worktree list --porcelain".
type gitWorktree struct {
	Path     string
	Head     string
	Branch   string // sem refs/heads/
	Detached bool
	Locked   bool
	Prunable bool
	Bare     bool
}

func parseWorktrees(out string) []gitWorktree {
	var list []gitWorktree
	var cur *gitWorktree
	flush := func() {
		if cur != nil && cur.Path != "" {
			list = append(list, *cur)
		}
		cur = nil
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		ln := sc.Text()
		if ln == "" {
			flush()
			continue
		}
		k, v, _ := strings.Cut(ln, " ")
		switch k {
		case "worktree":
			flush()
			cur = &gitWorktree{Path: filepath.Clean(filepath.FromSlash(v))}
		case "HEAD":
			if cur != nil {
				cur.Head = v
			}
		case "branch":
			if cur != nil {
				cur.Branch = strings.TrimPrefix(v, "refs/heads/")
			}
		case "detached":
			if cur != nil {
				cur.Detached = true
			}
		case "locked":
			if cur != nil {
				cur.Locked = true
			}
		case "prunable":
			if cur != nil {
				cur.Prunable = true
			}
		case "bare":
			if cur != nil {
				cur.Bare = true
			}
		}
	}
	flush()
	return list
}

// statusEntry é uma linha de "git status --porcelain=v1 -z".
type statusEntry struct {
	Code string // "!!" ignorado, "??" não rastreado, outros = alterado
	Path string // relativo, com "/"
}

func parseStatusZ(out string) []statusEntry {
	var list []statusEntry
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if len(p) < 4 {
			continue
		}
		e := statusEntry{Code: p[:2], Path: p[3:]}
		// renomeações trazem o caminho de origem no campo seguinte
		if e.Code[0] == 'R' || e.Code[0] == 'C' {
			i++
		}
		list = append(list, e)
	}
	return list
}

// dirtyCount conta arquivos alterados ou não rastreados (ignorados não contam).
func (g *gitCLI) dirtyCount(ctx context.Context, dir string) (int, error) {
	out, err := g.run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=normal")
	if err != nil {
		return 0, err
	}
	return len(parseStatusZ(out)), nil
}

// countNotIn conta os commits de sha que não estão em nenhuma das refs dadas
// nem em nenhuma branch remota.
func (g *gitCLI) countNotIn(ctx context.Context, dir, sha string, refs []string) (int, error) {
	args := append([]string{"rev-list", "--count", sha, "--not", "--remotes"}, refs...)
	out, err := g.run(ctx, dir, args...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// missingObjects devolve quais objetos (SHA) não existem no repositório dir.
func (g *gitCLI) missingObjects(ctx context.Context, dir string, shas []string) ([]string, error) {
	if len(shas) == 0 {
		return nil, nil
	}
	in := []byte(strings.Join(shas, "\n") + "\n")
	out, err := g.cmd(ctx, dir, in, "cat-file", "--batch-check=%(objectname)")
	if err != nil {
		return nil, err
	}
	var miss []string
	for _, ln := range strings.Split(strings.TrimSpace(out), "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasSuffix(ln, " missing") {
			miss = append(miss, strings.TrimSuffix(ln, " missing"))
		}
	}
	return miss, nil
}
