package banco_test

import (
	"sync"
	"testing"
	"testing/fstest"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
)

func TestAbrirAplicaCadaMigracaoUmaVezMesmoComVariasCopias(t *testing.T) {
	url := ambienteteste.Postgres(t)
	migracoes := fstest.MapFS{
		"0001.sql": {Data: []byte("CREATE TABLE itens (id int)")},
		"0002.sql": {Data: []byte("INSERT INTO itens VALUES (1)")},
	}

	var grupo sync.WaitGroup
	for range 4 {
		grupo.Go(func() {
			conexoes, err := banco.Abrir(t.Context(), url, migracoes)
			if err != nil {
				t.Errorf("abrir: %v", err)
				return
			}
			conexoes.Close()
		})
	}
	grupo.Wait()

	conexoes, err := banco.Abrir(t.Context(), url, migracoes)
	if err != nil {
		t.Fatal(err)
	}
	defer conexoes.Close()
	var total int
	if err := conexoes.QueryRow(t.Context(), "SELECT count(*) FROM itens").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Errorf("a migração deveria rodar uma vez, rodou %d", total)
	}
}

func TestAbrirDesfazTudoQuandoUmaMigracaoFalha(t *testing.T) {
	url := ambienteteste.Postgres(t)
	_, err := banco.Abrir(t.Context(), url, fstest.MapFS{
		"0001.sql": {Data: []byte("CREATE TABLE itens (id int)")},
		"0002.sql": {Data: []byte("SQL INVÁLIDO")},
	})
	if err == nil {
		t.Fatal("esperava erro")
	}

	conexoes, err := banco.Abrir(t.Context(), url, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer conexoes.Close()
	var existe bool
	if err := conexoes.QueryRow(t.Context(), "SELECT to_regclass('itens') IS NOT NULL").Scan(&existe); err != nil {
		t.Fatal(err)
	}
	if existe {
		t.Error("a primeira migração deveria ter sido desfeita")
	}
}
