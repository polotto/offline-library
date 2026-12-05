package lab

import (
	"os"

	"golang.org/x/sys/unix"
)

// esquecerCache tira o arquivo do cache de memória, para a próxima
// leitura vir do disco. Sem isso, conferir logo depois de gravar lê a
// cópia em memória e não pega gravação corrompida.
func esquecerCache(caminho string) {
	f, err := os.Open(caminho)
	if err != nil {
		return
	}
	defer f.Close()
	_ = unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED)
}

// esquecerTrecho tira só um trecho do cache, para reler do disco.
func esquecerTrecho(f any, off, n int64) {
	if of, ok := f.(*os.File); ok {
		_ = unix.Fadvise(int(of.Fd()), off, n, unix.FADV_DONTNEED)
	}
}
