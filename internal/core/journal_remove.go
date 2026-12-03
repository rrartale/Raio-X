package core

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// journalRecycle envia o arquivo de um registro à Lixeira. Os testes trocam
// esta função para não depender da Lixeira de verdade.
var journalRecycle = shellRecycle

// Remove tira uma operação do Histórico, uma de cada vez. Só o arquivo do
// registro sai, e vai para a Lixeira do Windows: restaurado por ela, volta a
// aparecer na lista. Nada da operação em si é tocado: os itens que ela mandou
// para a Lixeira continuam lá e as cópias de segurança (.reg/.xml) continuam
// guardadas. Sem Lixeira na unidade, o registro é preservado.
func (j *Journal) Remove(id string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	// Load recusa identificadores com barra, ponto ou dois-pontos e arquivos
	// que não são um registro: só sai daqui o que a lista mostraria.
	if _, _, err := j.Load(id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("este registro não está mais no Histórico")
		}
		return err
	}
	p := filepath.Join(j.dir, id+".jsonl")
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return errors.New("o registro não é um arquivo comum; ele foi preservado")
	}
	if fileInUse(p) {
		return errors.New("esta operação ainda está em andamento; espere ela terminar para tirá-la do Histórico")
	}
	if ok, reason := RecycleCheck(p, fi.Size()); !ok {
		return errors.New("o registro foi preservado: " + reason)
	}
	return journalRecycle(p)
}

// fileInUse diz se alguém está com o arquivo aberto (uma operação ainda
// gravando seus passos): pede acesso exclusivo e vê se o Windows recusa.
func fileInUse(p string) bool {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
	}
	windows.CloseHandle(h)
	return false
}
