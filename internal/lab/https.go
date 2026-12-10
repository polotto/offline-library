package lab

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// redirecionarHTTPS atende https:// com certificado próprio e devolve ao
// endereço http:// equivalente.
func (s *Servidor) redirecionarHTTPS(ctx context.Context) {
	if s.cfg.PortaHTTPS <= 0 {
		return
	}
	pasta := s.cfg.PastaLocal
	if pasta == "" {
		pasta = filepath.Join(s.cfg.Dados, "config")
	}
	cert, err := certificadoProprio(filepath.Join(pasta, "https"))
	if err != nil {
		log.Printf("https: %v", err)
		return
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		destino := "http://" + comPorta(host, s.cfg.Porta) + r.URL.RequestURI()
		http.Redirect(w, r, destino, http.StatusMovedPermanently)
	})
	srv := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", s.cfg.Endereco, s.cfg.PortaHTTPS),
		Handler:           s.filtro(h),
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}},
		ErrorLog:          log.New(silencioso{}, "", 0), // celulares recusam o certificado: não poluir o log
	}
	go func() {
		if err := srv.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("https: %v", err)
		}
	}()
	go func() { <-ctx.Done(); _ = srv.Close() }()
}

type silencioso struct{}

func (silencioso) Write(p []byte) (int, error) { return len(p), nil }

// certificadoProprio lê ou cria um certificado autoassinado de 10 anos
// para o nome da máquina (nome, nome.local) e seus endereços.
func certificadoProprio(pasta string) (tls.Certificate, error) {
	crt, key := filepath.Join(pasta, "cert.pem"), filepath.Join(pasta, "chave.pem")
	if c, err := tls.LoadX509KeyPair(crt, key); err == nil {
		return c, nil
	}
	if err := os.MkdirAll(pasta, 0o755); err != nil {
		return tls.Certificate{}, err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	nome, _ := os.Hostname()
	nome = strings.TrimSuffix(nome, ".local")
	modelo := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: nome + ".local", Organization: []string{"Biblioteca offline"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{nome, nome + ".local", "localhost"},
	}
	if ends, err := net.InterfaceAddrs(); err == nil {
		for _, e := range ends {
			if ip, ok := e.(*net.IPNet); ok {
				modelo.IPAddresses = append(modelo.IPAddresses, ip.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &modelo, &modelo, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	kb, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.LoadX509KeyPair(crt, key)
}
