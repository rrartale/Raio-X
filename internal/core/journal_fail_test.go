package core

import "testing"

// Um passo que não pôde ser gravado tem que avisar, e uma vez só por operação.
func TestJournalWriteErrorIsReported(t *testing.T) {
	j, err := NewJournal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	var gotID string
	j.OnWriteError(func(id string, err error) {
		calls++
		gotID = id
		if err == nil {
			t.Error("o aviso veio sem o motivo")
		}
	})
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: "x", Description: "teste"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(OpEntry{Kind: "trash", From: "a"}); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("gravação que deu certo não avisa")
	}
	w.f.Close() // daqui em diante a gravação falha
	for i := 0; i < 3; i++ {
		if err := w.Append(OpEntry{Kind: "trash", From: "b"}); err == nil {
			t.Fatal("gravar em arquivo fechado tinha que dar erro")
		}
	}
	if calls != 1 || gotID != w.ID {
		t.Fatalf("esperava 1 aviso da operação %s, vieram %d (%s)", w.ID, calls, gotID)
	}
	// o que foi gravado antes continua legível
	if _, entries, err := j.Load(w.ID); err != nil || len(entries) != 1 {
		t.Fatalf("esperava 1 passo gravado: %d, %v", len(entries), err)
	}
}
