package postgres

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/migracoes"
)

func abrir(t *testing.T) *pgxpool.Pool {
	t.Helper()
	conexoes, err := banco.Abrir(t.Context(), ambienteteste.Postgres(t), migracoes.Arquivos)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conexoes.Close)
	return conexoes
}

func TestUsuarios(t *testing.T) {
	usuarios := Usuarios{abrir(t)}
	ana := dominio.Usuario{Nome: "Ana", Email: "ana@exemplo.com", SenhaHash: "hash"}

	criada, err := usuarios.Criar(t.Context(), ana)
	if err != nil {
		t.Fatal(err)
	}
	if criada.ID == "" || criada.CriadoEm.IsZero() {
		t.Errorf("o banco deveria preencher id e data: %+v", criada)
	}
	if _, err := usuarios.Criar(t.Context(), ana); !errors.Is(err, dominio.ErrEmailJaCadastrado) {
		t.Errorf("esperava e-mail já cadastrado, recebeu %v", err)
	}

	lida, err := usuarios.BuscarPorEmail(t.Context(), "ana@exemplo.com")
	if err != nil {
		t.Fatal(err)
	}
	if lida.ID != criada.ID || lida.Nome != "Ana" || lida.SenhaHash != "hash" {
		t.Errorf("leitura diferente da gravação: %+v", lida)
	}
	if _, err := usuarios.BuscarPorEmail(t.Context(), "x@exemplo.com"); !errors.Is(err, dominio.ErrUsuarioNaoEncontrado) {
		t.Errorf("esperava usuário não encontrado, recebeu %v", err)
	}
}

func TestTentativasContamPedidosSimultaneos(t *testing.T) {
	tentativas := Tentativas{abrir(t)}
	var grupo sync.WaitGroup
	for range 10 {
		grupo.Go(func() {
			if _, err := tentativas.Registrar(t.Context(), "a@b.com", "ip", time.Minute); err != nil {
				t.Error(err)
			}
		})
	}
	grupo.Wait()

	if total, err := tentativas.Registrar(t.Context(), "a@b.com", "ip", time.Minute); err != nil || total != 11 {
		t.Errorf("esperava 11, recebeu %d (%v)", total, err)
	}
	if total, err := tentativas.Registrar(t.Context(), "a@b.com", "outro", time.Minute); err != nil || total != 1 {
		t.Errorf("cada origem tem sua contagem: %d (%v)", total, err)
	}
	if err := tentativas.Limpar(t.Context(), "a@b.com", "ip"); err != nil {
		t.Fatal(err)
	}
	if total, err := tentativas.Registrar(t.Context(), "a@b.com", "ip", time.Minute); err != nil || total != 1 {
		t.Errorf("esperava recomeçar em 1, recebeu %d (%v)", total, err)
	}
}

func TestTentativasRecomecamDepoisDaJanela(t *testing.T) {
	tentativas := Tentativas{abrir(t)}
	if _, err := tentativas.Registrar(t.Context(), "a@b.com", "ip", 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	if total, err := tentativas.Registrar(t.Context(), "a@b.com", "ip", time.Minute); err != nil || total != 1 {
		t.Errorf("esperava 1 após a janela, recebeu %d (%v)", total, err)
	}
}
