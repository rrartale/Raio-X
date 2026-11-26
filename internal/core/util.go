package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
)

// FormatBytes formata tamanhos no padrão brasileiro (base 1024, como o Explorador).
func FormatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d bytes", n)
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	v := float64(n)
	i := -1
	for v >= unit && i < len(units)-1 {
		v /= unit
		i++
	}
	s := fmt.Sprintf("%.1f", v)
	if strings.HasSuffix(s, ".0") {
		s = s[:len(s)-2]
	}
	return strings.Replace(s, ".", ",", 1) + " " + units[i]
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Category agrupa extensões para a distribuição por categoria.
type Category struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

var categoryLabels = map[string]string{
	"video":      "Vídeos",
	"foto":       "Fotos e imagens",
	"audio":      "Áudios",
	"documento":  "Documentos",
	"planilha":   "Planilhas",
	"compactado": "Arquivos compactados",
	"instalador": "Instaladores",
	"dev":        "Desenvolvimento",
	"sistema":    "Sistema e programas",
	"disco":      "Imagens de disco e VMs",
	"outros":     "Outros",
}

var extCategory = map[string]string{}

func init() {
	add := func(cat string, exts ...string) {
		for _, e := range exts {
			extCategory[e] = cat
		}
	}
	add("video", ".mp4", ".mkv", ".mov", ".avi", ".wmv", ".webm", ".m4v", ".flv", ".mpg", ".mpeg", ".3gp", ".ts", ".mts", ".m2ts")
	add("foto", ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".tif", ".tiff", ".heic", ".heif", ".webp", ".raw", ".cr2", ".cr3", ".nef", ".arw", ".dng", ".svg", ".psd", ".ico")
	add("audio", ".mp3", ".wav", ".flac", ".m4a", ".aac", ".ogg", ".wma", ".opus")
	add("documento", ".pdf", ".doc", ".docx", ".odt", ".rtf", ".txt", ".md", ".ppt", ".pptx", ".odp", ".epub", ".xps")
	add("planilha", ".xls", ".xlsx", ".xlsm", ".csv", ".ods")
	add("compactado", ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".zst", ".cab")
	add("instalador", ".exe", ".msi", ".msix", ".msixbundle", ".appx", ".appxbundle", ".dmg", ".pkg", ".deb", ".rpm", ".apk")
	add("dev", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".go", ".py", ".pyc", ".java", ".class", ".jar", ".kt", ".rs", ".c", ".cpp", ".h", ".hpp", ".cs", ".rb", ".php", ".json", ".yml", ".yaml", ".toml", ".lock", ".map", ".vue", ".svelte", ".css", ".scss", ".html", ".sql", ".pdb", ".obj", ".o", ".a", ".lib", ".rlib", ".wasm", ".node", ".whl", ".d", ".rmeta", ".pack", ".idx")
	add("sistema", ".dll", ".sys", ".mui", ".cat", ".dat", ".log", ".etl", ".evtx", ".db", ".sqlite", ".tmp", ".bin", ".cache")
	add("disco", ".iso", ".img", ".vhd", ".vhdx", ".vmdk", ".vdi", ".qcow2", ".wim", ".esd")
	// .ts é ambíguo (vídeo MPEG-TS e TypeScript); por padrão consideramos código.
	extCategory[".ts"] = "dev"
}

// CategoryOf devolve a categoria a partir da extensão.
func CategoryOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if c, ok := extCategory[ext]; ok {
		return c
	}
	return "outros"
}

// CategoryLabel devolve o nome amigável da categoria.
func CategoryLabel(key string) string {
	if l, ok := categoryLabels[key]; ok {
		return l
	}
	return "Outros"
}

// TypeLabel descreve o tipo do arquivo para exibição.
func TypeLabel(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return "Arquivo"
	}
	known := map[string]string{
		".pdf": "Documento PDF", ".docx": "Documento do Word", ".doc": "Documento do Word",
		".xlsx": "Planilha do Excel", ".xls": "Planilha do Excel", ".csv": "Planilha CSV",
		".pptx": "Apresentação", ".txt": "Texto", ".jpg": "Imagem JPEG", ".jpeg": "Imagem JPEG",
		".png": "Imagem PNG", ".heic": "Foto HEIC", ".gif": "Imagem GIF", ".mp4": "Vídeo MP4",
		".mkv": "Vídeo MKV", ".mov": "Vídeo MOV", ".mp3": "Áudio MP3", ".zip": "Arquivo ZIP",
		".rar": "Arquivo RAR", ".7z": "Arquivo 7-Zip", ".exe": "Aplicativo/instalador",
		".msi": "Instalador do Windows", ".iso": "Imagem de disco", ".xml": "Arquivo XML",
	}
	if l, ok := known[ext]; ok {
		return l
	}
	return "Arquivo " + strings.ToUpper(strings.TrimPrefix(ext, "."))
}
