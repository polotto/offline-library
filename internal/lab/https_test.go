package lab

import "testing"

func TestCertificadoProprioReaproveita(t *testing.T) {
	pasta := t.TempDir()
	a, err := certificadoProprio(pasta)
	if err != nil {
		t.Fatal(err)
	}
	b, err := certificadoProprio(pasta)
	if err != nil {
		t.Fatal(err)
	}
	if string(a.Certificate[0]) != string(b.Certificate[0]) {
		t.Fatal("deveria reaproveitar o certificado salvo")
	}
}
