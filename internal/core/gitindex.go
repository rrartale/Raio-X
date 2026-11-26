package core

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// GitIndex guarda os caminhos versionados (rastreados) de um repositório,
// lidos diretamente do arquivo .git/index, sem depender do Git instalado.
type GitIndex struct {
	Root  string
	paths []string // minúsculas, separador "/"
}

// LoadGitIndex lê o índice do repositório em root (que contém .git).
func LoadGitIndex(root string) (*GitIndex, error) {
	gitDir := filepath.Join(root, ".git")
	fi, err := os.Stat(gitDir)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		// worktree ou submódulo: arquivo ".git" com "gitdir: caminho"
		b, err := os.ReadFile(gitDir)
		if err != nil {
			return nil, err
		}
		line := strings.TrimSpace(string(b))
		if !strings.HasPrefix(line, "gitdir:") {
			return nil, errors.New("arquivo .git em formato desconhecido")
		}
		gd := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
		if !filepath.IsAbs(gd) {
			gd = filepath.Join(root, gd)
		}
		gitDir = gd
	}
	idxPath := filepath.Join(gitDir, "index")
	f, err := os.Open(idxPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &GitIndex{Root: root}, nil // repositório sem nenhum arquivo adicionado
		}
		return nil, err
	}
	defer f.Close()
	paths, err := parseGitIndex(bufio.NewReaderSize(f, 1<<16))
	if err != nil {
		return nil, fmt.Errorf("índice do Git ilegível: %w", err)
	}
	for i := range paths {
		paths[i] = strings.ToLower(paths[i])
	}
	sort.Strings(paths)
	return &GitIndex{Root: root, paths: paths}, nil
}

func parseGitIndex(r *bufio.Reader) ([]string, error) {
	var hdr [12]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	if string(hdr[:4]) != "DIRC" {
		return nil, errors.New("assinatura inválida")
	}
	version := binary.BigEndian.Uint32(hdr[4:8])
	count := binary.BigEndian.Uint32(hdr[8:12])
	if version < 2 || version > 4 {
		return nil, fmt.Errorf("versão %d não suportada", version)
	}
	paths := make([]string, 0, count)
	prev := ""
	for i := uint32(0); i < count; i++ {
		var fixed [62]byte
		if _, err := io.ReadFull(r, fixed[:]); err != nil {
			return nil, err
		}
		flags := binary.BigEndian.Uint16(fixed[60:62])
		entryLen := 62
		if version >= 3 && flags&0x4000 != 0 {
			var ext [2]byte
			if _, err := io.ReadFull(r, ext[:]); err != nil {
				return nil, err
			}
			entryLen += 2
			// skip-worktree / intent-to-add continuam rastreados
		}
		var name string
		if version == 4 {
			strip, err := readVarint(r)
			if err != nil {
				return nil, err
			}
			suffix, err := r.ReadBytes(0)
			if err != nil {
				return nil, err
			}
			if int(strip) > len(prev) {
				return nil, errors.New("prefixo inválido")
			}
			name = prev[:len(prev)-int(strip)] + string(suffix[:len(suffix)-1])
		} else {
			b, err := r.ReadBytes(0)
			if err != nil {
				return nil, err
			}
			name = string(b[:len(b)-1])
			entryLen += len(b)
			pad := (8 - entryLen%8) % 8
			if _, err := r.Discard(pad); err != nil {
				return nil, err
			}
		}
		paths = append(paths, name) // qualquer estágio (inclusive conflitos) conta como versionado
		prev = name
	}
	// Extensões: índice dividido ("link") ou esparso ("sdir") guardam entradas
	// fora desta lista; nesses casos não dá para confiar no resultado.
	rest, _ := io.ReadAll(r)
	for len(rest) >= 8+20 {
		sig := rest[:4]
		size := int(binary.BigEndian.Uint32(rest[4:8]))
		if sig[0] < 'A' || sig[0] > 'z' || 8+size > len(rest) {
			break
		}
		if bytes.Equal(sig, []byte("link")) {
			return nil, errors.New("índice dividido (split index) não suportado")
		}
		if bytes.Equal(sig, []byte("sdir")) {
			return nil, errors.New("índice esparso (sparse index) não suportado")
		}
		rest = rest[8+size:]
	}
	return paths, nil
}

func readVarint(r *bufio.Reader) (uint64, error) {
	c, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	val := uint64(c & 0x7f)
	for c&0x80 != 0 {
		c, err = r.ReadByte()
		if err != nil {
			return 0, err
		}
		val = ((val + 1) << 7) | uint64(c&0x7f)
	}
	return val, nil
}

// TrackedUnder conta os arquivos rastreados dentro de dir (caminho absoluto).
func (g *GitIndex) TrackedUnder(dir string) (int, string) {
	rel, err := filepath.Rel(g.Root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return 0, ""
	}
	prefix := strings.ToLower(filepath.ToSlash(rel))
	if prefix == "." {
		prefix = ""
	} else {
		prefix += "/"
	}
	i := sort.SearchStrings(g.paths, prefix)
	n := 0
	first := ""
	for j := i; j < len(g.paths) && strings.HasPrefix(g.paths[j], prefix); j++ {
		if n == 0 {
			first = g.paths[j]
		}
		n++
	}
	return n, first
}

// Len informa quantos caminhos foram lidos.
func (g *GitIndex) Len() int { return len(g.paths) }
