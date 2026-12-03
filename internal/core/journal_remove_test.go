package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeJournalBin troca a Lixeira por uma pasta de teste e devolve a lista do
// que foi "enviado" para ela.
func fakeJournalBin(t *testing.T) *[]string {
	t.Helper()
	bin := t.TempDir()
	var sent []string
	old := journalRecycle
	journalRecycle = func(p string) error {
		sent = append(sent, p)
		return os.Rename(p, filepath.Join(bin, filepath.Base(p)))
	}
	t.Cleanup(func() { journalRecycle = old })
	return &sent
}

// journalOp grava uma operação de limpeza com um item na Lixeira.
func journalOp(t *testing.T, j *Journal, desc, item string) string {
	t.Helper()
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: `D:\Projetos`, Description: desc})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(OpEntry{Kind: "trash", From: item, Size: 10}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.ID
}

func TestJournalRemoveOneByOne(t *testing.T) {
	sent := fakeJournalBin(t)
	data := t.TempDir()
	j, err := NewJournal(filepath.Join(data, "operacoes"))
	if err != nil {
		t.Fatal(err)
	}
	// o que a operação deixou para trás e não pode ser tocado
	backup := filepath.Join(data, "registro", "copia.reg")
	item := filepath.Join(data, "item-do-usuario.txt")
	_ = os.MkdirAll(filepath.Dir(backup), 0o700)
	for _, p := range []string{backup, item} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := journalOp(t, j, "primeira", item)
	b := journalOp(t, j, "segunda", item)
	if n := len(j.List()); n != 2 {
		t.Fatalf("esperava 2 registros, vieram %d", n)
	}

	if err := j.Remove(a); err != nil {
		t.Fatal(err)
	}
	left := j.List()
	if len(left) != 1 || left[0].ID != b {
		t.Fatalf("só o primeiro registro devia sair: %+v", left)
	}
	if len(*sent) != 1 || (*sent)[0] != filepath.Join(j.Dir(), a+".jsonl") {
		t.Fatalf("foi para a Lixeira: %v", *sent)
	}
	for _, p := range []string{backup, item} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s não podia ser tocado: %v", p, err)
		}
	}
	// de novo o mesmo: já não está no Histórico, e nada mais sai
	if err := j.Remove(a); err == nil || !strings.Contains(err.Error(), "não está mais") {
		t.Fatalf("remover duas vezes: %v", err)
	}
	if len(*sent) != 1 || len(j.List()) != 1 {
		t.Fatal("a segunda tentativa não podia remover nada")
	}
}

func TestJournalRemoveRefusesWhatIsNotARecord(t *testing.T) {
	sent := fakeJournalBin(t)
	root := t.TempDir()
	j, err := NewJournal(filepath.Join(root, "operacoes"))
	if err != nil {
		t.Fatal(err)
	}
	keep := journalOp(t, j, "fica", `D:\x`)
	// arquivos que não são registros, dentro e fora da pasta
	outside := filepath.Join(root, "fora.jsonl")
	noHeader := filepath.Join(j.Dir(), "semcabecalho.jsonl")
	other := filepath.Join(j.Dir(), "notas.txt")
	for _, p := range []string{outside, noHeader, other} {
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"", `..\fora`, "../fora", "notas.txt", "notas", "semcabecalho", `C:\Windows\win`, keep + ".jsonl", "nao-existe"} {
		if err := j.Remove(id); err == nil {
			t.Errorf("%q devia ser recusado", id)
		}
	}
	if len(*sent) != 0 {
		t.Fatalf("nada podia ir para a Lixeira: %v", *sent)
	}
	for _, p := range []string{outside, noHeader, other, filepath.Join(j.Dir(), keep+".jsonl")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s sumiu: %v", p, err)
		}
	}
}

// Operação ainda gravando os passos não sai do Histórico.
func TestJournalRemoveRefusesRunningOperation(t *testing.T) {
	sent := fakeJournalBin(t)
	j, err := NewJournal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: "x", Description: "em andamento"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(OpEntry{Kind: "trash", From: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := j.Remove(w.ID); err == nil || !strings.Contains(err.Error(), "em andamento") {
		t.Fatalf("operação aberta devia ser recusada: %v", err)
	}
	if len(*sent) != 0 {
		t.Fatal("o registro aberto não podia ir para a Lixeira")
	}
	// os passos seguintes continuam sendo gravados
	if err := w.Append(OpEntry{Kind: "trash", From: "b"}); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if _, entries, err := j.Load(w.ID); err != nil || len(entries) != 2 {
		t.Fatalf("esperava 2 passos: %d, %v", len(entries), err)
	}
	if err := j.Remove(w.ID); err != nil {
		t.Fatalf("depois de terminada, a operação pode sair: %v", err)
	}
}

// Se a Lixeira recusar, o registro fica onde está e o erro aparece.
func TestJournalRemoveKeepsRecordWhenRecycleFails(t *testing.T) {
	old := journalRecycle
	journalRecycle = func(string) error { return errors.New("lixeira recusou") }
	t.Cleanup(func() { journalRecycle = old })
	j, err := NewJournal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := journalOp(t, j, "fica", `D:\x`)
	if err := j.Remove(id); err == nil || !strings.Contains(err.Error(), "lixeira recusou") {
		t.Fatalf("esperava o erro da Lixeira: %v", err)
	}
	if len(j.List()) != 1 {
		t.Fatal("o registro tinha que continuar no Histórico")
	}
}

// Com a Lixeira de verdade: o arquivo do registro sai da pasta.
func TestJournalRemoveUsesRecycleBin(t *testing.T) {
	j, err := NewJournal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := journalOp(t, j, "vai para a Lixeira", `D:\x`)
	p := filepath.Join(j.Dir(), id+".jsonl")
	if ok, reason := RecycleCheck(p, 1); !ok {
		t.Skip("sem Lixeira nesta unidade: " + reason)
	}
	if err := j.Remove(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p); err == nil {
		t.Fatal("o registro continua na pasta")
	}
	if len(j.List()) != 0 {
		t.Fatal("o registro continua na lista")
	}
}
