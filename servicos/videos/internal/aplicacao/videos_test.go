package aplicacao

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const inicioMP4 = "\x00\x00\x00\x20ftypisom"

var errFalha = errors.New("fora do ar")

type arquivosEmMemoria map[string]string

func (a arquivosEmMemoria) Gravar(_ context.Context, chave string, conteudo io.Reader) (int64, error) {
	lido, err := io.ReadAll(conteudo)
	if err != nil {
		return 0, err
	}
	a[chave] = string(lido)
	return int64(len(lido)), nil
}

func (a arquivosEmMemoria) Apagar(ctx context.Context, chave string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	delete(a, chave)
	return nil
}

type repositorioEmMemoria struct {
	videos    []dominio.Video
	falha     error
	consultas int
}

func (r *repositorioEmMemoria) Criar(_ context.Context, video dominio.Video) error {
	if r.falha == nil {
		r.videos = append(r.videos, video)
	}
	return r.falha
}

func (r *repositorioEmMemoria) Listar(context.Context, uuid.UUID, int) ([]dominio.Video, error) {
	r.consultas++
	return r.videos, r.falha
}

type cacheEmMemoria struct {
	videos []dominio.Video
	existe bool
	falha  error
}

func (c *cacheEmMemoria) Ler(context.Context, uuid.UUID, int) ([]dominio.Video, bool, error) {
	return c.videos, c.existe && c.falha == nil, c.falha
}

func (c *cacheEmMemoria) Gravar(_ context.Context, _ uuid.UUID, _ int, videos []dominio.Video) error {
	c.videos, c.existe = videos, true
	return c.falha
}

func (c *cacheEmMemoria) Descartar(context.Context, uuid.UUID) error {
	c.existe = false
	return c.falha
}

type cenario struct {
	*Videos
	arquivos    arquivosEmMemoria
	repositorio *repositorioEmMemoria
	cache       *cacheEmMemoria
	avisos      int
}

func novoCenario() *cenario {
	c := &cenario{arquivos: arquivosEmMemoria{}, repositorio: &repositorioEmMemoria{}, cache: &cacheEmMemoria{}}
	c.Videos = &Videos{
		Arquivos: c.arquivos, Repositorio: c.repositorio, Cache: c.cache,
		Log: slog.New(slog.DiscardHandler), TamanhoMaximo: 100, AoCriar: func() { c.avisos++ },
	}
	return c
}

func TestEnviarGuardaOArquivoInteiroERegistraOPedido(t *testing.T) {
	c := novoCenario()
	dono := dominio.Dono{ID: uuid.New(), Email: "ana@exemplo.com"}
	conteudo := inicioMP4 + "resto do vídeo"

	video, err := c.Enviar(t.Context(), dono, "praia.mp4", strings.NewReader(conteudo))
	if err != nil {
		t.Fatal(err)
	}
	if c.arquivos[video.ChaveOriginal()] != conteudo || video.Tamanho != int64(len(conteudo)) {
		t.Errorf("arquivo gravado diferente do enviado: %q", c.arquivos)
	}
	if len(c.repositorio.videos) != 1 || c.repositorio.videos[0] != video || c.avisos != 1 {
		t.Errorf("pedido não registrado: %+v, avisos %d", c.repositorio.videos, c.avisos)
	}
}

func TestEnviarRespeitaOTamanhoMaximo(t *testing.T) {
	c := novoCenario()
	noLimite := inicioMP4 + strings.Repeat("a", 100-len(inicioMP4))
	if _, err := c.Enviar(t.Context(), dominio.Dono{}, "a.mp4", strings.NewReader(noLimite)); err != nil {
		t.Errorf("o tamanho exato deveria ser aceito: %v", err)
	}
	if _, err := c.Enviar(t.Context(), dominio.Dono{}, "a.mp4", strings.NewReader(noLimite+"a")); !errors.Is(err, dominio.ErrArquivoGrande) {
		t.Errorf("esperava arquivo grande, recebeu %v", err)
	}
}

func TestEnviarApagaOArquivoSeORegistroFalhar(t *testing.T) {
	c := novoCenario()
	c.repositorio.falha = errFalha
	ctx, cancelar := context.WithCancel(t.Context())
	cancelar() // o usuário também desistiu

	if _, err := c.Enviar(ctx, dominio.Dono{}, "a.mp4", strings.NewReader(inicioMP4)); !errors.Is(err, errFalha) {
		t.Fatalf("esperava a falha do repositório, recebeu %v", err)
	}
	if len(c.arquivos) != 0 || c.avisos != 0 {
		t.Errorf("não deveria sobrar arquivo nem pedido: %v, avisos %d", c.arquivos, c.avisos)
	}
}

func TestListarUsaOCacheAteOProximoEnvio(t *testing.T) {
	c := novoCenario()
	for range 3 {
		if _, err := c.Listar(t.Context(), uuid.UUID{}, 10); err != nil {
			t.Fatal(err)
		}
	}
	if c.repositorio.consultas != 1 {
		t.Errorf("esperava 1 consulta ao banco, houve %d", c.repositorio.consultas)
	}
	if _, err := c.Enviar(t.Context(), dominio.Dono{}, "a.mp4", strings.NewReader(inicioMP4)); err != nil {
		t.Fatal(err)
	}
	if videos, err := c.Listar(t.Context(), uuid.UUID{}, 10); err != nil || len(videos) != 1 {
		t.Errorf("o vídeo novo deveria aparecer: %v (%v)", videos, err)
	}
}

func TestFalhaDoCacheNaoImpedeEnvioNemListagem(t *testing.T) {
	c := novoCenario()
	c.cache.falha = errFalha
	if _, err := c.Enviar(t.Context(), dominio.Dono{}, "a.mp4", strings.NewReader(inicioMP4)); err != nil {
		t.Errorf("envio: %v", err)
	}
	if videos, err := c.Listar(t.Context(), uuid.UUID{}, 10); err != nil || len(videos) != 1 {
		t.Errorf("listagem: %v (%v)", videos, err)
	}
}
