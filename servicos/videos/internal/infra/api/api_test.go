package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const (
	videoMP4 = "\x00\x00\x00\x20ftypisom conteúdo"
	ana      = "0196f0a0-0000-7000-8000-000000000001"
	bia      = "0196f0a0-0000-7000-8000-000000000002"
)

type memoria struct {
	videos []dominio.Video
	falha  error

	videosDoServico *aplicacao.Videos
}

func (*memoria) Gravar(_ context.Context, _ string, conteudo io.Reader) (int64, error) {
	return io.Copy(io.Discard, conteudo)
}
func (*memoria) Apagar(context.Context, string) error { return nil }
func (m *memoria) Criar(_ context.Context, video dominio.Video) error {
	m.videos = append([]dominio.Video{video}, m.videos...)
	return m.falha
}

func (m *memoria) Listar(_ context.Context, usuarioID uuid.UUID, limite int) ([]dominio.Video, error) {
	var lista []dominio.Video
	for _, video := range m.videos {
		if video.Dono.ID == usuarioID && len(lista) < limite {
			lista = append(lista, video)
		}
	}
	return lista, m.falha
}

func (m *memoria) Buscar(_ context.Context, usuarioID, videoID uuid.UUID) (dominio.Video, error) {
	for _, video := range m.videos {
		if video.ID == videoID && video.Dono.ID == usuarioID {
			return video, nil
		}
	}
	return dominio.Video{}, dominio.ErrVideoNaoEncontrado
}

func (m *memoria) Atualizar(_ context.Context, a dominio.Andamento) (uuid.UUID, bool, error) {
	m.videos[0].Status, m.videos[0].ChaveResultado, m.videos[0].Imagens = a.Status, a.ChaveResultado, a.Imagens
	return m.videos[0].Dono.ID, true, nil
}

func (*memoria) Ler(context.Context, string) (io.ReadSeekCloser, error) {
	return struct {
		io.ReadSeeker
		io.Closer
	}{strings.NewReader("conteúdo do zip"), io.NopCloser(nil)}, nil
}

type semCache struct{}

func (semCache) Ler(context.Context, uuid.UUID, int) ([]dominio.Video, bool, error) {
	return nil, false, nil
}
func (semCache) Gravar(context.Context, uuid.UUID, int, []dominio.Video) error { return nil }
func (semCache) Descartar(context.Context, uuid.UUID) error                    { return nil }

func novaAPI() (*http.ServeMux, *memoria) {
	dados, log := &memoria{}, slog.New(slog.DiscardHandler)
	mux := http.NewServeMux()
	dados.videosDoServico = &aplicacao.Videos{
		Arquivos: dados, Resultados: dados, Repositorio: dados, Cache: semCache{}, Log: log, TamanhoMaximo: 1 << 20, AoCriar: func() {}, Contar: func(dominio.Status) {},
	}
	Nova(dados.videosDoServico, log).Registrar(mux)
	return mux, dados
}

func formulario(t *testing.T, campo, nome, conteudo string) (io.Reader, string) {
	t.Helper()
	var corpo bytes.Buffer
	escritor := multipart.NewWriter(&corpo)
	if err := escritor.WriteField("outro", "campo ignorado"); err != nil {
		t.Fatal(err)
	}
	parte, err := escritor.CreateFormFile(campo, nome)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(parte, conteudo); err != nil {
		t.Fatal(err)
	}
	if err := escritor.Close(); err != nil {
		t.Fatal(err)
	}
	return &corpo, escritor.FormDataContentType()
}

func chamar(mux *http.ServeMux, metodo, caminho, usuario string, corpo io.Reader, tipo string) *httptest.ResponseRecorder {
	requisicao := httptest.NewRequest(metodo, caminho, corpo)
	requisicao.Header.Set("Content-Type", tipo)
	if usuario != "" {
		requisicao.Header.Set("X-Usuario-Id", usuario)
		requisicao.Header.Set("X-Usuario-Email", "alguem@exemplo.com")
	}
	resposta := httptest.NewRecorder()
	mux.ServeHTTP(resposta, requisicao)
	return resposta
}

func TestEnviarEListarSoOsPropriosVideos(t *testing.T) {
	mux, _ := novaAPI()
	corpo, tipo := formulario(t, "video", "praia.mp4", videoMP4)
	if r := chamar(mux, "POST", "/", ana, corpo, tipo); r.Code != http.StatusAccepted || !strings.Contains(r.Body.String(), `"status":"na_fila"`) {
		t.Fatalf("envio: %d %s", r.Code, r.Body)
	}

	for usuario, esperado := range map[string]int{ana: 1, bia: 0} {
		r := chamar(mux, "GET", "/", usuario, nil, "")
		var lista struct{ Videos []videoResposta }
		if err := json.Unmarshal(r.Body.Bytes(), &lista); err != nil {
			t.Fatal(err)
		}
		if lista.Videos == nil || len(lista.Videos) != esperado {
			t.Errorf("%s: esperava %d vídeos: %s", usuario, esperado, r.Body)
		}
	}
}

func TestEnviarExplicaARecusa(t *testing.T) {
	casos := map[string]struct {
		campo, nome, conteudo string
		situacao              int
		codigo                string
	}{
		"campo errado":             {"arquivo", "a.mp4", videoMP4, http.StatusBadRequest, "arquivo_ausente"},
		"vazio":                    {"video", "a.mp4", "", http.StatusUnprocessableEntity, "arquivo_vazio"},
		"não é vídeo":              {"video", "a.mp4", "texto comum aqui", http.StatusUnsupportedMediaType, "formato_nao_suportado"},
		"acima do limite":          {"video", "a.mp4", videoMP4 + strings.Repeat("a", 1<<20), http.StatusRequestEntityTooLarge, "arquivo_grande"},
		"muito acima, em 1ª parte": {"arquivo", "a.mp4", strings.Repeat("a", 3<<20), http.StatusRequestEntityTooLarge, "arquivo_grande"},
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			mux, dados := novaAPI()
			corpo, tipo := formulario(t, caso.campo, caso.nome, caso.conteudo)
			r := chamar(mux, "POST", "/", ana, corpo, tipo)
			if r.Code != caso.situacao || !strings.Contains(r.Body.String(), caso.codigo) {
				t.Errorf("esperava %d %s, recebeu %d %s", caso.situacao, caso.codigo, r.Code, r.Body)
			}
			if len(dados.videos) != 0 {
				t.Error("nenhum vídeo deveria ser registrado")
			}
		})
	}
	mux, _ := novaAPI()
	if r := chamar(mux, "POST", "/", ana, strings.NewReader("{}"), "application/json"); r.Code != http.StatusBadRequest {
		t.Errorf("sem formulário: esperava 400, recebeu %d", r.Code)
	}
}

func TestSemIdentificacaoDoGateway(t *testing.T) {
	mux, _ := novaAPI()
	for _, metodo := range []string{"GET", "POST"} {
		if r := chamar(mux, metodo, "/", "", nil, ""); r.Code != http.StatusUnauthorized {
			t.Errorf("%s: esperava 401, recebeu %d", metodo, r.Code)
		}
	}
}

func TestLimiteInvalidoEFalhaInterna(t *testing.T) {
	mux, dados := novaAPI()
	for _, limite := range []string{"0", "501", "abc"} {
		if r := chamar(mux, "GET", "/?limite="+limite, ana, nil, ""); r.Code != http.StatusBadRequest {
			t.Errorf("limite %s: esperava 400, recebeu %d", limite, r.Code)
		}
	}
	dados.falha = errors.New("detalhe interno")
	if r := chamar(mux, "GET", "/?limite=10", ana, nil, ""); r.Code != http.StatusInternalServerError || strings.Contains(r.Body.String(), "detalhe") {
		t.Errorf("esperava 500 sem detalhes: %d %s", r.Code, r.Body)
	}
}

func TestBaixarSoOProprioResultado(t *testing.T) {
	mux, dados := novaAPI()
	corpo, tipo := formulario(t, "video", "férias na praia.mp4", videoMP4)
	if r := chamar(mux, "POST", "/", ana, corpo, tipo); r.Code != http.StatusAccepted {
		t.Fatalf("envio: %d %s", r.Code, r.Body)
	}
	caminho := "/" + dados.videos[0].ID.String() + "/zip"
	if r := chamar(mux, "GET", caminho, ana, nil, ""); r.Code != http.StatusConflict {
		t.Errorf("antes de concluir: esperava 409, recebeu %d", r.Code)
	}
	concluido := dominio.Andamento{VideoID: dados.videos[0].ID, Status: dominio.Concluido, ChaveResultado: "a.zip", Imagens: 2}
	if err := dados.videosDoServico.Atualizar(t.Context(), concluido); err != nil {
		t.Fatal(err)
	}

	r := chamar(mux, "GET", caminho, ana, nil, "")
	if r.Code != http.StatusOK || r.Body.String() != "conteúdo do zip" || r.Header().Get("Content-Type") != "application/zip" {
		t.Errorf("download: %d %s", r.Code, r.Body)
	}
	_, parametros, err := mime.ParseMediaType(r.Header().Get("Content-Disposition"))
	if err != nil || parametros["filename"] != "férias na praia.zip" {
		t.Errorf("nome inesperado: %v (%v)", parametros, err)
	}

	for descricao, situacao := range map[string]int{
		"outro usuário": chamar(mux, "GET", caminho, bia, nil, "").Code,
		"id inválido":   chamar(mux, "GET", "/abc/zip", ana, nil, "").Code,
	} {
		if situacao != http.StatusNotFound {
			t.Errorf("%s: esperava 404, recebeu %d", descricao, situacao)
		}
	}
	if r := chamar(mux, "GET", caminho, "", nil, ""); r.Code != http.StatusUnauthorized {
		t.Errorf("sem identificação: esperava 401, recebeu %d", r.Code)
	}
}
