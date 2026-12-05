package lab

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBaixarPorPedacosRefazSoOQueEstragou(t *testing.T) {
	const tam = 1 << 16
	dados := make([]byte, 10*tam+123)
	_, _ = rand.Read(dados)
	var hashes []string
	for i := 0; i < len(dados); i += tam {
		h := sha1.Sum(dados[i:min(i+tam, len(dados))])
		hashes = append(hashes, hex.EncodeToString(h[:]))
	}
	total := sha256.Sum256(dados)
	pedidos := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedidos++
		http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader(dados))
	}))
	defer srv.Close()

	// Parcial como o do aria2: começo certo, um buraco e um pedaço corrompido.
	parcial := filepath.Join(t.TempDir(), "x.lab-parcial")
	p := make([]byte, len(dados))
	copy(p, dados[:6*tam])
	p[2*tam+5] ^= 0xff
	if err := os.WriteFile(parcial, p[:7*tam], 0o644); err != nil {
		t.Fatal(err)
	}
	a := &Atualizador{http: srv.Client(), baixando: map[string]*andamento{}}
	err := a.baixarPorPedacos(context.Background(), srv.URL, parcial, "x", int64(len(dados)), hex.EncodeToString(total[:]), tam, hashes)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(parcial)
	if !bytes.Equal(b, dados) {
		t.Fatal("arquivo final diferente da origem")
	}
	// Pedaço 2 sozinho e pedaços 6 a 10 juntos: dois pedidos.
	if pedidos != 2 {
		t.Fatalf("esperava 2 pedidos com faixa de bytes, vieram %d", pedidos)
	}
}

// leitorInstavel devolve bytes trocados na primeira leitura de cada trecho,
// como a ponte USB do Backup 0.
type leitorInstavel struct {
	dados      []byte
	lidos      map[int64]bool
	sempreRuim int64
}

func (l *leitorInstavel) ReadAt(b []byte, off int64) (int, error) {
	n := copy(b, l.dados[off:])
	if off == l.sempreRuim || !l.lidos[off] {
		l.lidos[off] = true
		b[0] ^= 0xff
	}
	return n, nil
}

func TestConferirPedacosReleLeituraInstavel(t *testing.T) {
	const tam = 1 << 12
	dados := make([]byte, 5*tam+7)
	_, _ = rand.Read(dados)
	var hashes []string
	for i := 0; i < len(dados); i += tam {
		h := sha1.Sum(dados[i:min(i+tam, len(dados))])
		hashes = append(hashes, hex.EncodeToString(h[:]))
	}
	total := sha256.Sum256(dados)
	a := &Atualizador{baixando: map[string]*andamento{}}
	l := &leitorInstavel{dados: dados, lidos: map[int64]bool{}, sempreRuim: -1}
	ruins, soma, err := a.conferirPedacos(context.Background(), l, "x", int64(len(dados)), tam, hashes)
	if err != nil {
		t.Fatal(err)
	}
	if len(ruins) != 0 {
		t.Fatalf("leitura instável virou pedaço ruim: %v", ruins)
	}
	if soma != hex.EncodeToString(total[:]) {
		t.Fatal("SHA-256 final diferente com releitura")
	}
}

func TestConferirPedacosMantemPedacoSempreRuim(t *testing.T) {
	const tam = 1 << 12
	dados := make([]byte, 3*tam)
	_, _ = rand.Read(dados)
	var hashes []string
	for i := 0; i < len(dados); i += tam {
		h := sha1.Sum(dados[i : i+tam])
		hashes = append(hashes, hex.EncodeToString(h[:]))
	}
	a := &Atualizador{baixando: map[string]*andamento{}}
	l := &leitorInstavel{dados: dados, lidos: map[int64]bool{}, sempreRuim: tam}
	ruins, _, err := a.conferirPedacos(context.Background(), l, "x", int64(len(dados)), tam, hashes)
	if err != nil {
		t.Fatal(err)
	}
	if len(ruins) != 1 || ruins[0] != 1 {
		t.Fatalf("esperava só o pedaço 1 ruim, veio %v", ruins)
	}
}
