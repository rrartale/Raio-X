package core

// Envio à Lixeira de muitos itens de uma vez. Pedir ao Windows um item por
// vez custa perto de 70 ms cada, e conferir a Lixeira da unidade, mais 90 ms.
// Aqui a Lixeira é conferida uma vez por unidade e os itens vão em lotes
// numa só chamada do Shell (perto de 18 ms por item). Depois de cada lote,
// cada item é conferido: o que ficou no lugar é tentado sozinho, para o
// motivo certo aparecer.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// recycleBatchSize é quantos itens vão em cada chamada do Shell.
const recycleBatchSize = 200

// errVanished: o item sumiu antes do envio (outro programa o apagou); ele
// não passou pela Lixeira e não pode ser contado como enviado.
var errVanished = errors.New("o item sumiu antes do envio (outro programa o apagou); não passou pela Lixeira")

// recycleVols confere a Lixeira de cada unidade uma vez só por operação e
// soma o que já foi reservado para caber nela.
type recycleVols struct {
	m map[string]*recycleVolState
}

type recycleVolState struct {
	recycleVol
	bin     RecycleBinInfo
	binRead bool
	extra   int64
}

func newRecycleVols() *recycleVols { return &recycleVols{m: map[string]*recycleVolState{}} }

func (r *recycleVols) get(path string) *recycleVolState {
	k := strings.ToUpper(filepath.VolumeName(path))
	v := r.m[k]
	if v == nil {
		v = &recycleVolState{recycleVol: recycleVolumeInfo(path)}
		r.m[k] = v
	}
	return v
}

// check faz o mesmo que RecycleCheck, sem consultar o Windows de novo.
func (r *recycleVols) check(path string, size int64) (bool, string) {
	return r.get(path).fits(size)
}

// reserve diz se o item ainda cabe na Lixeira junto com o que já foi
// reservado nesta operação (sem fazer o Windows apagar os itens mais antigos
// dela) e, se couber, reserva o espaço.
func (r *recycleVols) reserve(path string, size int64, margin float64) (bool, RecycleBinInfo) {
	v := r.get(path)
	if !v.binRead {
		v.bin, v.binRead = RecycleBinStatus(path), true
	}
	if v.bin.Max > 0 && float64(v.bin.Used+v.extra+size) > float64(v.bin.Max)*margin {
		return false, v.bin
	}
	v.extra += size
	return true, v.bin
}

// stillThere: o item continua no lugar (um erro que não seja "não existe"
// também conta como "continua", por segurança).
func stillThere(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// recycleBatch manda os caminhos para a Lixeira em lotes e devolve, para cada
// um, nil (foi para a Lixeira), errVanished (já não existia logo antes do
// envio) ou o motivo de ter ficado.
func recycleBatch(paths []string) []error {
	errs := make([]error, len(paths))
	for start := 0; start < len(paths); start += recycleBatchSize {
		end := min(start+recycleBatchSize, len(paths))
		var pending []int
		for i := start; i < end; i++ {
			if !stillThere(paths[i]) {
				errs[i] = errVanished
				continue
			}
			// pasta crítica do Windows: o item fica e leva o motivo
			if err := guardModify(paths[i]); err != nil {
				errs[i] = err
				continue
			}
			pending = append(pending, i)
		}
		// Se um item der erro, o Shell pode parar no meio: manda de novo o
		// que ficou, enquanto houver progresso (no máximo 3 vezes).
		aborted := false
		for round := 0; round < 3 && len(pending) > 0; round++ {
			list := make([]string, len(pending))
			for k, i := range pending {
				list[k] = paths[i]
			}
			err := shellRecycleMany(list)
			var left []int
			for _, i := range pending {
				if stillThere(paths[i]) {
					left = append(left, i)
				}
			}
			if err != nil && strings.Contains(err.Error(), "cancelada") {
				aborted = true
			}
			progress := len(left) < len(pending)
			pending = left
			if aborted || !progress {
				break
			}
		}
		for _, i := range pending {
			if aborted {
				errs[i] = errors.New("operação cancelada no aviso do Windows; o item foi preservado")
				continue
			}
			errs[i] = shellRecycle(paths[i])
		}
	}
	return errs
}
