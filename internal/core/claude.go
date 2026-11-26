package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Config guarda as preferências do aplicativo em %APPDATA%\RaioXDoDisco.
type Config struct {
	ClaudeKeyEnc string `json:"claudeKeyEnc,omitempty"` // protegido pela DPAPI do Windows
	ClaudeModel  string `json:"claudeModel,omitempty"`
}

// ConfigStore lê e grava a configuração.
type ConfigStore struct {
	path string
	mu   sync.Mutex
}

// NewConfigStore usa o arquivo informado.
func NewConfigStore(path string) *ConfigStore { return &ConfigStore{path: path} }

func (s *ConfigStore) load() Config {
	var c Config
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (s *ConfigStore) save(c Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// DefaultClaudeModel é o modelo usado quando nenhum é escolhido.
const DefaultClaudeModel = "claude-haiku-5-5"

// ClaudeStatus descreve a integração (sem expor a chave).
type ClaudeStatus struct {
	Configured bool   `json:"configured"`
	Model      string `json:"model"`
	KeyHint    string `json:"keyHint"`
}

// ClaudeStatus devolve o estado da integração.
func (s *ConfigStore) ClaudeStatus() ClaudeStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.load()
	st := ClaudeStatus{Model: c.ClaudeModel}
	if st.Model == "" {
		st.Model = DefaultClaudeModel
	}
	if key, err := s.keyLocked(c); err == nil && key != "" {
		st.Configured = true
		if len(key) > 8 {
			st.KeyHint = key[:7] + "…" + key[len(key)-4:]
		}
	}
	return st
}

func (s *ConfigStore) keyLocked(c Config) (string, error) {
	if c.ClaudeKeyEnc == "" {
		return "", nil
	}
	enc, err := base64.StdEncoding.DecodeString(c.ClaudeKeyEnc)
	if err != nil {
		return "", err
	}
	plain, err := unprotectData(enc)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// SaveClaude grava a chave de API protegida pela DPAPI.
func (s *ConfigStore) SaveClaude(key, model string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.load()
	key = strings.TrimSpace(key)
	if key != "" {
		if !strings.HasPrefix(key, "sk-ant-") {
			return errors.New("a chave de API da Anthropic começa com \"sk-ant-\"; crie uma em console.anthropic.com > API Keys")
		}
		enc, err := protectData([]byte(key))
		if err != nil {
			return fmt.Errorf("não foi possível proteger a chave com a DPAPI do Windows: %v", err)
		}
		c.ClaudeKeyEnc = base64.StdEncoding.EncodeToString(enc)
	}
	c.ClaudeModel = strings.TrimSpace(model)
	return s.save(c)
}

// ClearClaude remove a chave.
func (s *ConfigStore) ClearClaude() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.load()
	c.ClaudeKeyEnc = ""
	return s.save(c)
}

func (s *ConfigStore) claudeCreds() (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.load()
	key, err := s.keyLocked(c)
	if err != nil || key == "" {
		return "", "", errors.New("a integração com o Claude não está configurada")
	}
	m := c.ClaudeModel
	if m == "" {
		m = DefaultClaudeModel
	}
	return key, m, nil
}

// ClaudeProgress informa o andamento das sugestões.
type ClaudeProgress struct {
	PlanID  string `json:"planId"`
	Batch   int    `json:"batch"`
	Batches int    `json:"batches"`
	Files   int    `json:"files"`
	Message string `json:"message"`
	Done    bool   `json:"done"`
}

const claudeBatch = 150

// SuggestWithClaude envia somente nomes e tipos de arquivo para a API oficial
// da Anthropic e devolve a pasta sugerida para cada índice.
func (s *ConfigStore) SuggestWithClaude(ctx context.Context, files []OrgFile, progress func(ClaudeProgress)) (map[int]string, error) {
	key, model, err := s.claudeCreds()
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	batches := (len(files) + claudeBatch - 1) / claudeBatch
	client := &http.Client{Timeout: 120 * time.Second}
	for b := 0; b < batches; b++ {
		if ctx.Err() != nil {
			return out, errors.New("sugestões canceladas")
		}
		start := b * claudeBatch
		end := start + claudeBatch
		if end > len(files) {
			end = len(files)
		}
		progress(ClaudeProgress{Batch: b + 1, Batches: batches, Files: len(files), Message: fmt.Sprintf("Enviando lote %d de %d (%d nomes)", b+1, batches, end-start)})
		var list strings.Builder
		for i := start; i < end; i++ {
			fmt.Fprintf(&list, "%d\t%s\t%s\n", i, files[i].Name, files[i].Type)
		}
		got, err := callClaude(ctx, client, key, model, list.String())
		if err != nil {
			return out, err
		}
		for i, folder := range got {
			if i >= start && i < end {
				out[i] = folder
			}
		}
	}
	progress(ClaudeProgress{Batch: batches, Batches: batches, Files: len(files), Message: "Sugestões recebidas", Done: true})
	return out, nil
}

const claudePrompt = `Você ajuda a organizar uma pasta de arquivos no Windows. Você recebe apenas o nome e o tipo de cada arquivo (sem conteúdo).
Sugira uma subpasta curta em português do Brasil para cada arquivo, por exemplo: Boletos, Notas fiscais, Comprovantes, Prints, Planilhas, Instaladores, Fotos, Vídeos, Documentos, Contratos, Currículos, Apresentações, Compactados.
Reutilize os mesmos nomes de pasta para arquivos parecidos. Use "" quando não houver uma pasta adequada (o arquivo fica onde está).
Responda SOMENTE com JSON no formato {"sugestoes":[{"i":0,"pasta":"Boletos"}]}, usando o índice da primeira coluna.

Arquivos (índice, nome, tipo):
`

func callClaude(ctx context.Context, client *http.Client, key, model, list string) (map[int]string, error) {
	body := map[string]interface{}{
		"model":      model,
		"max_tokens": 8000,
		"messages":   []map[string]interface{}{{"role": "user", "content": claudePrompt + list}},
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("sugestões canceladas")
		}
		return nil, fmt.Errorf("sem conexão com a API do Claude: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != 200 {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		switch resp.StatusCode {
		case 401:
			return nil, errors.New("a chave de API foi recusada (401). Confira a chave em Configurações")
		case 404:
			return nil, fmt.Errorf("modelo \"%s\" não encontrado (404). Escolha outro modelo em Configurações", model)
		case 429:
			return nil, errors.New("limite de uso da API atingido (429). Tente novamente em alguns minutos")
		}
		return nil, fmt.Errorf("a API do Claude respondeu %d: %s", resp.StatusCode, e.Error.Message)
	}
	var mr struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &mr); err != nil {
		return nil, errors.New("resposta inesperada da API do Claude")
	}
	var text strings.Builder
	for _, c := range mr.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	return parseSuggestions(text.String())
}

func parseSuggestions(t string) (map[int]string, error) {
	i, j := strings.Index(t, "{"), strings.LastIndex(t, "}")
	if i < 0 || j <= i {
		return nil, errors.New("o Claude não devolveu sugestões em formato reconhecível")
	}
	var r struct {
		Sugestoes []struct {
			I     int    `json:"i"`
			Pasta string `json:"pasta"`
		} `json:"sugestoes"`
	}
	if err := json.Unmarshal([]byte(t[i:j+1]), &r); err != nil {
		return nil, errors.New("o Claude não devolveu sugestões em formato reconhecível")
	}
	out := map[int]string{}
	for _, s := range r.Sugestoes {
		if strings.TrimSpace(s.Pasta) != "" {
			out[s.I] = s.Pasta
		}
	}
	return out, nil
}
