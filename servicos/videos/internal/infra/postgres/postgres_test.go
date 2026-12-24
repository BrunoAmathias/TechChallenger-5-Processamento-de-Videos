package postgres

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/ambienteteste"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/migracoes"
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

func criar(t *testing.T, conexoes *pgxpool.Pool, dono dominio.Dono, nome string) dominio.Video {
	t.Helper()
	video, err := dominio.NovoVideo(dono, nome, []byte("FLV"), time.Now().UTC().Truncate(time.Microsecond))
	if err != nil {
		t.Fatal(err)
	}
	video.Tamanho = 3
	if err := (Videos{conexoes}).Criar(t.Context(), video); err != nil {
		t.Fatal(err)
	}
	return video
}

func TestListarDevolveSoOsVideosDoUsuarioDoMaisNovoAoMaisAntigo(t *testing.T) {
	conexoes := abrir(t)
	ana, bia := dominio.Dono{ID: uuid.New(), Email: "ana@x.com"}, dominio.Dono{ID: uuid.New(), Email: "bia@x.com"}
	antigo := criar(t, conexoes, ana, "1.flv")
	criar(t, conexoes, bia, "da-bia.flv")
	novo := criar(t, conexoes, ana, "2.flv")

	videos, err := Videos{conexoes}.Listar(t.Context(), ana.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 2 || videos[0].ID != novo.ID || videos[1].ID != antigo.ID {
		t.Fatalf("lista inesperada: %+v", videos)
	}
	if v := videos[0]; v.NomeArquivo != "2.flv" || v.Status != dominio.NaFila || v.Tamanho != 3 || !v.CriadoEm.Equal(novo.CriadoEm) {
		t.Errorf("leitura diferente da gravação: %+v", v)
	}
	if videos, err = (Videos{conexoes}).Listar(t.Context(), ana.ID, 1); err != nil || len(videos) != 1 {
		t.Errorf("o limite deveria valer: %v (%v)", videos, err)
	}
}

func TestCriarNaoDeixaEventoSemVideo(t *testing.T) {
	conexoes := abrir(t)
	video := criar(t, conexoes, dominio.Dono{ID: uuid.New()}, "a.flv")
	if err := (Videos{conexoes}).Criar(t.Context(), video); err == nil {
		t.Fatal("esperava erro com id repetido")
	}
	if total := contarEventos(t, conexoes); total != 1 {
		t.Errorf("esperava só o evento do primeiro envio, há %d", total)
	}
}

func contarEventos(t *testing.T, conexoes *pgxpool.Pool) (total int) {
	t.Helper()
	if err := conexoes.QueryRow(t.Context(), `SELECT count(*) FROM eventos_a_publicar`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	return total
}

func TestPublicarMantemOsEventosQueFalharam(t *testing.T) {
	conexoes := abrir(t)
	dono := dominio.Dono{ID: uuid.New(), Email: "ana@x.com"}
	primeiro := criar(t, conexoes, dono, "1.flv")
	criar(t, conexoes, dono, "2.flv")
	criar(t, conexoes, dono, "3.flv")

	falha := errors.New("fila fora do ar")
	var recebidos []videoEnviado
	publicados, err := Eventos{conexoes}.Publicar(t.Context(), 10, func(tipo string, corpo []byte) error {
		if len(recebidos) == 1 {
			return falha
		}
		var evento videoEnviado
		if tipo != eventoVideoEnviado {
			t.Errorf("tipo inesperado: %s", tipo)
		}
		if err := json.Unmarshal(corpo, &evento); err != nil {
			t.Error(err)
		}
		recebidos = append(recebidos, evento)
		return nil
	})
	if publicados != 1 || !errors.Is(err, falha) {
		t.Fatalf("esperava 1 publicado e a falha, recebeu %d e %v", publicados, err)
	}
	if e := recebidos[0]; e.VideoID != primeiro.ID.String() || e.UsuarioEmail != "ana@x.com" || e.ChaveOriginal != primeiro.ChaveOriginal() {
		t.Errorf("evento incompleto: %+v", e)
	}
	if total := contarEventos(t, conexoes); total != 2 {
		t.Errorf("os 2 não publicados deveriam continuar, há %d", total)
	}
}

func TestPublicarNaoRepeteEntreCopias(t *testing.T) {
	conexoes := abrir(t)
	for range 20 {
		criar(t, conexoes, dominio.Dono{ID: uuid.New()}, "a.flv")
	}
	var (
		trava  sync.Mutex
		vistos = map[string]int{}
		grupo  sync.WaitGroup
	)
	for range 4 {
		grupo.Go(func() {
			for range 20 {
				_, err := Eventos{conexoes}.Publicar(t.Context(), 3, func(_ string, corpo []byte) error {
					trava.Lock()
					defer trava.Unlock()
					vistos[string(corpo)]++
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	grupo.Wait()
	if len(vistos) != 20 {
		t.Errorf("esperava 20 eventos, recebeu %d", len(vistos))
	}
	for corpo, vezes := range vistos {
		if vezes != 1 {
			t.Errorf("evento publicado %d vezes: %s", vezes, corpo)
		}
	}
}

func TestAtualizarNaoVoltaAtras(t *testing.T) {
	conexoes := abrir(t)
	dono := dominio.Dono{ID: uuid.New(), Email: "ana@x.com"}
	video := criar(t, conexoes, dono, "a.flv")
	repositorio := Videos{conexoes}
	processando := dominio.Andamento{VideoID: video.ID, Status: dominio.Processando}
	concluido := dominio.Andamento{VideoID: video.ID, Status: dominio.Concluido, ChaveResultado: "a.zip", Imagens: 3}
	falhou := dominio.Andamento{VideoID: video.ID, Status: dominio.Erro, MotivoErro: "corrompido"}

	for i, passo := range []struct {
		andamento dominio.Andamento
		muda      bool
	}{{processando, true}, {processando, false}, {concluido, true}, {concluido, false}, {falhou, false}, {processando, false}} {
		usuario, mudou, err := repositorio.Atualizar(t.Context(), passo.andamento)
		if err != nil || mudou != passo.muda || (mudou && usuario != dono.ID) {
			t.Fatalf("passo %d: mudou=%v, dono=%v (%v)", i, mudou, usuario, err)
		}
	}
	lido, err := repositorio.Buscar(t.Context(), dono.ID, video.ID)
	if err != nil || lido.Status != dominio.Concluido || lido.ChaveResultado != "a.zip" || lido.Imagens != 3 || lido.MotivoErro != "" {
		t.Errorf("vídeo inesperado: %+v (%v)", lido, err)
	}
	if _, mudou, err := repositorio.Atualizar(t.Context(), dominio.Andamento{VideoID: uuid.New(), Status: dominio.Processando}); mudou || err != nil {
		t.Errorf("vídeo desconhecido: mudou=%v (%v)", mudou, err)
	}
}

func TestAtualizarAceitaOResultadoAntesDoInicio(t *testing.T) {
	conexoes := abrir(t)
	dono := dominio.Dono{ID: uuid.New()}
	video := criar(t, conexoes, dono, "a.flv")
	falhou := dominio.Andamento{VideoID: video.ID, Status: dominio.Erro, MotivoErro: "corrompido"}
	if _, mudou, err := (Videos{conexoes}).Atualizar(t.Context(), falhou); !mudou || err != nil {
		t.Fatalf("mudou=%v (%v)", mudou, err)
	}
	if lido, err := (Videos{conexoes}).Buscar(t.Context(), dono.ID, video.ID); err != nil || lido.MotivoErro != "corrompido" {
		t.Errorf("vídeo inesperado: %+v (%v)", lido, err)
	}
}

func TestBuscarNaoMostraOVideoDeOutroUsuario(t *testing.T) {
	conexoes := abrir(t)
	video := criar(t, conexoes, dominio.Dono{ID: uuid.New()}, "a.flv")
	if _, err := (Videos{conexoes}).Buscar(t.Context(), uuid.New(), video.ID); !errors.Is(err, dominio.ErrVideoNaoEncontrado) {
		t.Errorf("esperava não encontrado, recebeu %v", err)
	}
}
