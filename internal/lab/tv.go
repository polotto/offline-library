package lab

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Programação da TV a cabo, buscada na internet (mi.tv) a cada pedido.
// Sem internet, responde 503 e a página avisa.

var tvCanais = []string{"telecine-action", "telecine-premium", "telecine-fun", "telecine-touch",
	"telecine-cult", "telecine-pipoca", "hbo", "hbo-2", "hbo-plus", "hbo-signature", "hbo-family",
	"max", "cinemax", "tnt", "space", "tcm", "megapix", "warner-channel", "axn", "sony",
	"studio-universal", "canal-brasil", "investigacao-discovery", "a-e", "tlc"}

var tvCanaisCrime = map[string]bool{"investigacao-discovery": true, "a-e": true}

var (
	tvItemSi = regexp.MustCompile(`(?s)<li class="[^"]*">\s*<a [^>]*>.*?class="time">(\d\d):(\d\d)</span>\s*<h2>(.*?)</h2>(?:\s*<span class="sub-title">([^<]*)</span>)?`)
	tvTag    = regexp.MustCompile(`<[^>]+>`)
	tvNome   = regexp.MustCompile(`<h1>Programação (.*?) <span>`)
	tvSinop  = regexp.MustCompile(`(?s)class="synopsis">(.*?)</p>`)
	tvTerror = regexp.MustCompile(`(?i)horror|terror`)
	tvCrime  = regexp.MustCompile(`(?i)assassin|homicíd|serial killer|crime|criminos|desaparec|forense|matou|morte`)
)

type tvPrograma struct {
	Canal     string    `json:"canal"`
	Titulo    string    `json:"titulo"`
	Genero    string    `json:"genero"`
	Sinopse   string    `json:"sinopse"`
	Inicio    time.Time `json:"inicio"`
	Fim       time.Time `json:"fim"`
	Categoria int       `json:"categoria"` // 0 terror, 1 true crime, 2 outros
}

func tvLimpar(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tvTag.ReplaceAllString(s, " "))), " ")
}

func tvCategoria(slug string, p tvPrograma) int {
	g := strings.ToLower(p.Genero)
	if tvTerror.MatchString(g) {
		return 0
	}
	filme := strings.Contains(g, "/") // filmes trazem "Gênero / ano"
	if tvCanaisCrime[slug] || (!filme && tvCrime.MatchString(p.Titulo+" "+p.Sinopse) &&
		(strings.Contains(g, "temporada") || strings.Contains(g, "document"))) {
		return 1
	}
	return 2
}

func tvBaixarCanal(cli *http.Client, slug string, agora time.Time) []tvPrograma {
	req, _ := http.NewRequest("GET", "https://mi.tv/br/async/channel/"+slug+"/-180", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := cli.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	txt := string(b)
	nome := slug
	if m := tvNome.FindStringSubmatch(txt); m != nil {
		nome = tvLimpar(m[1])
	}
	sp := time.FixedZone("BRT", -3*3600)
	dia := agora.In(sp)
	base := time.Date(dia.Year(), dia.Month(), dia.Day(), 0, 0, 0, 0, sp)
	var lista []tvPrograma
	var anterior time.Time
	partes := strings.Split(txt, `<li class="`)
	for _, parte := range partes[1:] {
		m := tvItemSi.FindStringSubmatch(`<li class="` + parte)
		if m == nil {
			continue
		}
		h, mi := atoi2(m[1]), atoi2(m[2])
		ini := base.Add(time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute)
		if !anterior.IsZero() && ini.Before(anterior) {
			ini = ini.Add(24 * time.Hour)
		}
		anterior = ini
		p := tvPrograma{Canal: nome, Titulo: tvLimpar(m[3]), Genero: tvLimpar(m[4]), Inicio: ini}
		if s := tvSinop.FindStringSubmatch(parte); s != nil {
			p.Sinopse = tvLimpar(s[1])
		}
		lista = append(lista, p)
	}
	for i := range lista {
		if i+1 < len(lista) {
			lista[i].Fim = lista[i+1].Inicio
		} else {
			lista[i].Fim = lista[i].Inicio.Add(2 * time.Hour)
		}
		lista[i].Categoria = tvCategoria(slug, lista[i])
	}
	return lista
}

func atoi2(s string) int { return int(s[0]-'0')*10 + int(s[1]-'0') }

func (s *Servidor) tvProgramacao(w http.ResponseWriter, r *http.Request) {
	horas := 3 * time.Hour
	if v := r.URL.Query().Get("horas"); v != "" {
		if d, err := time.ParseDuration(v + "h"); err == nil && d > 0 && d <= 24*time.Hour {
			horas = d
		}
	}
	agora := time.Now()
	limite := agora.Add(horas)
	cli := &http.Client{Timeout: 15 * time.Second}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var todos []tvPrograma
	fila := make(chan struct{}, 6) // servidor com pouca memória
	for _, c := range tvCanais {
		wg.Add(1)
		go func(c string) {
			defer wg.Done()
			fila <- struct{}{}
			defer func() { <-fila }()
			for _, p := range tvBaixarCanal(cli, c, agora) {
				if p.Fim.After(agora) && p.Inicio.Before(limite) {
					mu.Lock()
					todos = append(todos, p)
					mu.Unlock()
				}
			}
		}(c)
	}
	wg.Wait()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if len(todos) == 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"erro": "Sem internet: não foi possível buscar a programação."})
		return
	}
	sort.Slice(todos, func(i, j int) bool {
		a, b := todos[i], todos[j]
		if a.Categoria != b.Categoria {
			return a.Categoria < b.Categoria
		}
		if !a.Inicio.Equal(b.Inicio) {
			return a.Inicio.Before(b.Inicio)
		}
		return a.Canal < b.Canal
	})
	json.NewEncoder(w).Encode(map[string]any{"agora": agora, "programas": todos})
}
