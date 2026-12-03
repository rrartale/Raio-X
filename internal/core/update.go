package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// UpdateRepo é o repositório onde as versões do Raio-X são publicadas.
const UpdateRepo = "rrartale/Raio-X"

// UpdateInfo diz se há uma versão mais nova que a deste executável.
type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Newer     bool   `json:"newer"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Notes     string `json:"notes"`
	Published int64  `json:"published"` // ms
	Source    string `json:"source"`    // "web" ou "gh"
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	Assets      []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

// errNoAccess: o GitHub não mostrou a versão sem login (repositório privado).
var errNoAccess = errors.New("sem acesso")

// CheckUpdate consulta a última versão publicada no GitHub. Só lê: nada é
// baixado nem instalado. Primeiro tenta a consulta aberta; se o repositório
// não aparecer (privado), usa o programa "gh" do GitHub, quando ele está
// instalado e com login feito.
func CheckUpdate(ctx context.Context, current string) (UpdateInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r, err := fetchReleaseWeb(ctx)
	src := "web"
	if errors.Is(err, errNoAccess) {
		r, err = fetchReleaseGh(ctx)
		src = "gh"
	}
	if err != nil {
		return UpdateInfo{Current: current}, err
	}
	return releaseInfo(current, r, src), nil
}

func releaseInfo(current string, r ghRelease, src string) UpdateInfo {
	latest := strings.TrimPrefix(strings.TrimSpace(r.TagName), "v")
	info := UpdateInfo{Current: current, Latest: latest, Name: r.Name, URL: r.HTMLURL,
		Notes: strings.TrimSpace(r.Body), Source: src, Newer: compareVersions(latest, current) > 0}
	if !r.PublishedAt.IsZero() {
		info.Published = r.PublishedAt.UnixMilli()
	}
	return info
}

func fetchReleaseWeb(ctx context.Context) (ghRelease, error) {
	var r ghRelease
	url := "https://api.github.com/repos/" + UpdateRepo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Raio-X-do-Disco")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return r, errors.New("não foi possível falar com o GitHub (sem internet?)")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		return r, errNoAccess
	default:
		return r, fmt.Errorf("o GitHub respondeu com erro %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return r, errors.New("resposta inesperada do GitHub")
	}
	return r, nil
}

func fetchReleaseGh(ctx context.Context) (ghRelease, error) {
	var r ghRelease
	gh, err := exec.LookPath("gh")
	if err != nil {
		return r, errors.New("as versões ficam num repositório privado do GitHub; para consultar, instale o programa “gh” do GitHub e faça login nele")
	}
	out, err := hiddenCmd(ctx, gh, "api", "repos/"+UpdateRepo+"/releases/latest").Output()
	if err != nil {
		return r, errors.New("o programa “gh” não conseguiu consultar as versões; confira se o login nele está feito (gh auth status)")
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return r, errors.New("resposta inesperada do GitHub")
	}
	return r, nil
}

// compareVersions compara "2.4.0" com "2.10.1" número a número
// (-1: a < b, 0: iguais, 1: a > b). Sufixos como "-beta" são ignorados.
func compareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}
