// Package lab implementa o servidor da biblioteca offline.
package lab

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
)

// Config reúne o que muda de uma instalação para outra. Fica em
// DADOS/config/lab.json, fora do repositório.
type Config struct {
	Nome            string   `json:"nome"`
	NomeCatalogo    string   `json:"nome_catalogo"`
	Endereco        string   `json:"endereco"`
	Porta           int      `json:"porta"`
	RedesPermitidas []string `json:"redes_permitidas"`
	Atualizar       bool     `json:"atualizar"`
	HoraAtualizacao int      `json:"hora_atualizacao"`
	MemoriaRotasMB  int      `json:"memoria_rotas_mb"`
	// PortaJellyfin é a porta da central de mídia Jellyfin na mesma máquina.
	PortaJellyfin int `json:"porta_jellyfin"`
	// PortasAntigas redireciona portas de instalações anteriores para um
	// caminho, por exemplo {"8088": "/wiki/"}, para manter favoritos.
	PortasAntigas map[string]string `json:"portas_antigas"`
	// PortaHTTPS, se maior que zero, atende HTTPS com certificado próprio só
	// para mandar de volta ao HTTP. Links compartilhados que viram https://
	// (WhatsApp, iPhone) passam a abrir, com um aviso de certificado.
	PortaHTTPS int `json:"porta_https"`
	// PastaTrabalho recebe os arquivos grandes e temporários da busca de
	// endereços. Num disco USB instável, use uma pasta do disco interno.
	PastaTrabalho string `json:"pasta_trabalho"`
	// OSM é o arquivo .osm.pbf da região da busca de endereços.
	OSM string `json:"osm"`
	// PastaLocal, se definida, guarda no disco interno os programas de
	// apoio desta plataforma e o índice de busca. Serve para servidor fixo
	// cujo disco do acervo grava com defeito; o acervo continua no disco.
	PastaLocal string `json:"pasta_local"`

	Dados string `json:"-"`
	Logs  string `json:"-"`
	redes []*net.IPNet
}

func padrao() Config {
	return Config{
		Nome:            "Biblioteca da casa",
		NomeCatalogo:    "Biblioteca de arquivos",
		Endereco:        "0.0.0.0",
		Porta:           8087,
		Atualizar:       true,
		HoraAtualizacao: 3,
		MemoriaRotasMB:  192,
		PortaJellyfin:   8096,
	}
}

// Carregar lê lab.json se existir. Valores ausentes ficam no padrão.
func Carregar(dados string) (Config, error) {
	c := padrao()
	abs, err := filepath.Abs(dados)
	if err != nil {
		return c, err
	}
	c.Dados = abs
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return c, fmt.Errorf("pasta de dados não encontrada: %s", abs)
	}
	b, err := os.ReadFile(filepath.Join(abs, "config", "lab.json"))
	if err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			return c, fmt.Errorf("config/lab.json inválido: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	if c.PortaJellyfin <= 0 {
		c.PortaJellyfin = 8096
	}
	for _, r := range c.RedesPermitidas {
		_, n, err := net.ParseCIDR(r)
		if err != nil {
			return c, fmt.Errorf("rede inválida em redes_permitidas: %s", r)
		}
		c.redes = append(c.redes, n)
	}
	c.Logs = filepath.Join(abs, "estado", "logs")
	return c, nil
}

// Permitido aceita a própria máquina, redes privadas e a sub-rede das
// interfaces da máquina (o IPv6 doméstico costuma ser público). Com
// redes_permitidas, aceita só as redes listadas e a própria máquina.
func (c *Config) Permitido(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if len(c.redes) > 0 {
		for _, n := range c.redes {
			if n.Contains(ip) {
				return true
			}
		}
		return false
	}
	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || naMesmaRede(ip)
}

// naMesmaRede diz se o endereço está na sub-rede de alguma interface ativa.
func naMesmaRede(ip net.IP) bool {
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() && n.Contains(ip) {
				return true
			}
		}
	}
	return false
}

// Plataforma no formato das pastas de runtime, como linux-amd64.
func Plataforma() string { return runtime.GOOS + "-" + runtime.GOARCH }

func (c *Config) Caminho(partes ...string) string {
	return filepath.Join(append([]string{c.Dados}, partes...)...)
}

// PastaRuntime é onde ficam os programas de apoio de uma plataforma.
func (c *Config) PastaRuntime(plat string) string {
	if c.PastaLocal != "" && plat == Plataforma() {
		return filepath.Join(c.PastaLocal, "runtime", plat)
	}
	return c.Caminho("runtime", plat)
}

// CacheRuntime guarda os pacotes baixados dos programas de apoio.
func (c *Config) CacheRuntime() string {
	if c.PastaLocal != "" {
		return filepath.Join(c.PastaLocal, "downloads", "runtime")
	}
	return c.Caminho("downloads", "runtime")
}

// ArquivoBusca é o índice de endereços em uso.
func (c *Config) ArquivoBusca() string {
	if c.PastaLocal != "" {
		return filepath.Join(c.PastaLocal, "busca.db")
	}
	return c.Caminho("mapas", "busca.db")
}

// ArquivoIndiceLivros guarda o texto de dentro dos livros para a busca.
// É refeito sozinho, por isso fica no disco interno quando há pasta_local.
func (c *Config) ArquivoIndiceLivros() string {
	if c.PastaLocal != "" {
		return filepath.Join(c.PastaLocal, "livros.db")
	}
	return c.Caminho("catalogo-lab", "livros.db")
}

// Trabalho é a pasta dos arquivos grandes e temporários da busca.
func (c *Config) Trabalho() string {
	switch {
	case c.PastaTrabalho != "":
		return c.PastaTrabalho
	case c.PastaLocal != "":
		return filepath.Join(c.PastaLocal, "trabalho")
	}
	return c.Caminho("downloads", "busca")
}
