package core

import (
	"errors"
	"path/filepath"
	"sort"
)

// TreeNode é um bloco do mapa visual da análise: uma pasta, os arquivos
// soltos de uma pasta ou os itens pequenos demais para ter bloco próprio.
type TreeNode struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"` // pasta do bloco; nos agrupados, a pasta que os contém
	Size     int64      `json:"size"`
	Files    int64      `json:"files"`
	Kind     string     `json:"kind"`  // dir | files | other
	Count    int        `json:"count"` // other: quantas pastas foram agrupadas
	Denied   bool       `json:"denied"`
	Children []TreeNode `json:"children"`
	// Protected: pasta crítica do Windows (ou dentro de uma): nome dela.
	Protected string `json:"protected"`
}

const (
	treeDepth   = 3    // níveis de pasta desenhados abaixo da pasta exibida
	treeParts   = 1500 // o que ocupa menos de 1/1500 do mapa é agrupado
	treeMaxKids = 80   // blocos por pasta, antes de agrupar o resto
)

// Treemap devolve a pasta analisada em forma de árvore, pronta para o mapa:
// três níveis de pastas, com os arquivos soltos de cada uma e o que é pequeno
// demais somado num bloco só. A soma dos filhos é sempre o tamanho do pai.
func (s *Scan) Treemap(path string) (TreeNode, error) {
	if !s.Done() {
		return TreeNode{}, errors.New("a análise ainda está em andamento")
	}
	n := s.find(path)
	if n == nil {
		return TreeNode{}, errors.New("pasta não encontrada nesta análise")
	}
	if path == "" {
		path = s.Root
	}
	min := n.size / treeParts
	if min < 1 {
		min = 1
	}
	t := treeBuild(n, path, treeDepth, min)
	t.Name = path
	return t, nil
}

func treeBuild(n *dirNode, path string, depth int, min int64) TreeNode {
	t := TreeNode{Name: n.name, Path: path, Size: n.size, Files: n.subFiles, Kind: "dir", Denied: n.denied}
	if d, ok := SystemProtection().Find(path); ok {
		t.Protected = d.Label
	}
	if depth == 0 || len(n.children) == 0 {
		return t
	}
	kids := append([]*dirNode(nil), n.children...)
	sort.Slice(kids, func(i, j int) bool { return kids[i].size > kids[j].size })
	other := TreeNode{Name: "Itens pequenos", Path: path, Kind: "other"}
	for _, c := range kids {
		if c.size >= min && len(t.Children) < treeMaxKids {
			t.Children = append(t.Children, treeBuild(c, filepath.Join(path, c.name), depth-1, min))
			continue
		}
		other.Size += c.size
		other.Files += c.subFiles
		other.Count++
	}
	if n.ownSize >= min {
		t.Children = append(t.Children, TreeNode{Name: "Arquivos soltos", Path: path, Size: n.ownSize, Files: n.files, Kind: "files"})
	} else {
		other.Size += n.ownSize
		other.Files += n.files
	}
	if other.Size > 0 {
		t.Children = append(t.Children, other)
	}
	sort.SliceStable(t.Children, func(i, j int) bool { return t.Children[i].Size > t.Children[j].Size })
	return t
}
