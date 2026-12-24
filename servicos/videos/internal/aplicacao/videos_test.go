package aplicacao

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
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

func (r *repositorioEmMemoria) Buscar(_ context.Context, usuarioID, videoID uuid.UUID) (dominio.Video, error) {
	for _, video := range r.videos {
		if video.ID == videoID && video.Dono.ID == usuarioID {
			return video, nil
		}
	}
	return dominio.Video{}, dominio.ErrVideoNaoEncontrado
}

func (r *repositorioEmMemoria) Atualizar(_ context.Context, a dominio.Andamento) (uuid.UUID, bool, error) {
	for i := range r.videos {
		if video := &r.videos[i]; video.ID == a.VideoID && video.Status != a.Status {
			video.Status, video.ChaveResultado, video.Imagens = a.Status, a.ChaveResultado, a.Imagens
			return video.Dono.ID, true, r.falha
		}
	}
	return uuid.UUID{}, false, r.falha
}

type resultadosEmMemoria map[string]string

func (r resultadosEmMemoria) Ler(_ context.Context, chave string) (io.ReadSeekCloser, error) {
	conteudo, existe := r[chave]
	if !existe {
		return nil, errFalha
	}
	return struct {
		io.ReadSeeker
		io.Closer
	}{strings.NewReader(conteudo), io.NopCloser(nil)}, nil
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
	contados    []dominio.Status
}

func novoCenario() *cenario {
	c := &cenario{arquivos: arquivosEmMemoria{}, repositorio: &repositorioEmMemoria{}, cache: &cacheEmMemoria{}}
	c.Videos = &Videos{
		Arquivos: c.arquivos, Resultados: resultadosEmMemoria{"a.zip": "imagens"}, Repositorio: c.repositorio, Cache: c.cache,
		Log: slog.New(slog.DiscardHandler), TamanhoMaximo: 100, AoCriar: func() { c.avisos++ },
		Contar: func(status dominio.Status) { c.contados = append(c.contados, status) },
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

func TestAtualizarLiberaODownloadSoParaODono(t *testing.T) {
	c := novoCenario()
	dono := dominio.Dono{ID: uuid.New()}
	video, err := c.Enviar(t.Context(), dono, "a.mp4", strings.NewReader(inicioMP4))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Baixar(t.Context(), dono.ID, video.ID); !errors.Is(err, dominio.ErrSemResultado) {
		t.Errorf("antes de concluir: esperava sem resultado, recebeu %v", err)
	}
	if _, err := c.Listar(t.Context(), dono.ID, 10); err != nil { // enche o cache
		t.Fatal(err)
	}

	concluido := dominio.Andamento{VideoID: video.ID, Status: dominio.Concluido, ChaveResultado: "a.zip", Imagens: 2}
	for range 2 { // o evento pode chegar repetido
		if err := c.Atualizar(t.Context(), concluido); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(c.contados, []dominio.Status{dominio.NaFila, dominio.Concluido}) {
		t.Errorf("cada mudança deveria ser contada uma vez: %v", c.contados)
	}
	if videos, err := c.Listar(t.Context(), dono.ID, 10); err != nil || videos[0].Status != dominio.Concluido {
		t.Errorf("a lista deveria mostrar a mudança: %+v (%v)", videos, err)
	}

	if _, _, err := c.Baixar(t.Context(), uuid.New(), video.ID); !errors.Is(err, dominio.ErrVideoNaoEncontrado) {
		t.Errorf("outro usuário: esperava não encontrado, recebeu %v", err)
	}
	_, conteudo, err := c.Baixar(t.Context(), dono.ID, video.ID)
	if err != nil {
		t.Fatal(err)
	}
	if lido, err := io.ReadAll(conteudo); err != nil || string(lido) != "imagens" {
		t.Errorf("conteúdo inesperado: %q (%v)", lido, err)
	}

	c.repositorio.falha = errFalha
	if err := c.Atualizar(t.Context(), concluido); !errors.Is(err, errFalha) {
		t.Errorf("esperava a falha do banco, recebeu %v", err)
	}
}
