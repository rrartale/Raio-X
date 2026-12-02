package core

// Relatórios da Auditoria do Windows Installer: CSV (para o Excel em
// português: separador ";" e BOM UTF-8) e JSON (com tudo: fontes, cobertura,
// indicadores e as evidências de cada item).

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// csvCell escreve uma célula do CSV. Textos que começam com = + - @ levam um
// apóstrofo, para o Excel não os tratar como fórmula.
func csvCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		v = "'" + v
	}
	if strings.ContainsAny(v, ";\"\r\n") {
		return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	}
	return v
}

func csvDate(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("02/01/2006 15:04")
}

// MsiReportCSV gera a planilha com uma linha por item.
func MsiReportCSV(r MsiAuditResult) string {
	var b strings.Builder
	b.WriteString(string(rune(0xFEFF))) // BOM: o Excel entende os acentos
	head := []string{"Classificação", "Nome do arquivo", "Extensão", "Tamanho (bytes)", "Tamanho", "Arquivos", "Produto relacionado", "Fabricante", "Versão", "Data de modificação", "Evidência encontrada", "Motivo da classificação", "Caminho completo"}
	b.WriteString(strings.Join(head, ";") + "\r\n")
	for _, e := range r.Entries {
		size, human := strconv.FormatInt(e.Size, 10), FormatBytes(e.Size)
		if e.Class == MsiMissing {
			size, human = "", ""
		}
		row := []string{e.Label, e.Name, e.Ext, size, human, strconv.FormatInt(e.Files, 10), msiProductNames(e), e.Publisher, e.Version, csvDate(e.ModTime),
			strings.Join(e.Evidence, " | "), e.Reason, e.Path}
		for i, c := range row {
			row[i] = csvCell(c)
		}
		b.WriteString(strings.Join(row, ";") + "\r\n")
	}
	return b.String()
}

// msiProductNames junta os nomes dos produtos de um item, sem repetir.
func msiProductNames(e MsiEntry) string {
	var names []string
	seen := map[string]bool{}
	for _, p := range e.Products {
		n := p.Name
		if n == "" {
			n = p.Code
		}
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return e.Product
	}
	return strings.Join(names, ", ")
}

// msiReportDoc é o formato do relatório JSON.
type msiReportDoc struct {
	Report      string            `json:"relatorio"`
	Generated   string            `json:"geradoEm"`
	AppVersion  string            `json:"versaoDoRaioX"`
	Dir         string            `json:"pasta"`
	ReadOnly    bool              `json:"somenteLeitura"`
	Elevated    bool              `json:"comAdministrador"`
	Conclusive  bool              `json:"analiseConclusiva"`
	Coverage    MsiCoverage       `json:"cobertura"`
	Sources     []MsiSourceStatus `json:"fontes"`
	Limits      []string          `json:"limitacoes"`
	Totals      MsiTotals         `json:"indicadores"`
	ByClass     []MsiStat         `json:"porClassificacao"`
	ByExt       []MsiStat         `json:"porExtensao"`
	Products    []MsiProductUse   `json:"produtos"`
	Entries     []MsiEntry        `json:"itens"`
	DurationMs  int64             `json:"duracaoMs"`
	Cancelled   bool              `json:"cancelada"`
	Explanation string            `json:"aviso"`
}

// MsiReportJSON gera o relatório completo em JSON.
func MsiReportJSON(r MsiAuditResult, appVersion string) (string, error) {
	doc := msiReportDoc{
		Report: "Raio-X do Disco: Auditoria do Windows Installer", Generated: time.UnixMilli(r.FinishedAt).Format(time.RFC3339), AppVersion: appVersion,
		Dir: r.Dir, ReadOnly: true, Elevated: r.Elevated, Conclusive: r.Coverage.Conclusive && !r.Partial, Coverage: r.Coverage, Sources: r.Sources,
		Limits: r.Limits, Totals: r.Totals, ByClass: r.ByClass, ByExt: r.ByExt, Products: r.Products, Entries: r.Entries, DurationMs: r.DurationMs, Cancelled: r.Cancelled,
		Explanation: "Diagnóstico somente leitura. Nenhum item desta pasta deve ser apagado manualmente: um arquivo sem referência identificada não é, por isso, seguro para excluir.",
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}
