// Package api expõe os casos de uso de vídeos por HTTP.
package api

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/api"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/registro"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const (
	campoDoArquivo = "video"
	folgaDoCorpo   = 1 << 20 // cabeçalhos do formulário, além do arquivo
	// Quanto do restante é lido após uma recusa. Fechar a conexão no meio do envio faria
	// o navegador perder a resposta que explica o motivo.
	leituraAposRecusa = 64 << 20

	limitePadrao = 50
	limiteMaximo = 500
)

var errArquivoAusente = errors.New("arquivo ausente")

// API atende as rotas do serviço de vídeos.
type API struct {
	videos *aplicacao.Videos
	log    *slog.Logger
}

// Nova monta a API.
func Nova(videos *aplicacao.Videos, log *slog.Logger) *API {
	return &API{videos, log}
}

// Registrar adiciona as rotas ao mux.
func (a *API) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("POST /{$}", a.enviar)
	mux.HandleFunc("GET /{$}", a.listar)
	mux.HandleFunc("GET /{id}/zip", a.baixar)
}

type videoResposta struct {
	ID           string         `json:"id"`
	NomeArquivo  string         `json:"nome_arquivo"`
	Tamanho      int64          `json:"tamanho"`
	Status       dominio.Status `json:"status"`
	MotivoErro   string         `json:"motivo_erro,omitempty"`
	Imagens      int            `json:"imagens,omitempty"`
	CriadoEm     time.Time      `json:"criado_em"`
	AtualizadoEm time.Time      `json:"atualizado_em"`
}

func paraResposta(v dominio.Video) videoResposta {
	return videoResposta{v.ID.String(), v.NomeArquivo, v.Tamanho, v.Status, v.MotivoErro, v.Imagens, v.CriadoEm, v.AtualizadoEm}
}

func (a *API) enviar(w http.ResponseWriter, r *http.Request) {
	dono, ok := identificar(w, r)
	if !ok {
		return
	}
	corpo := http.MaxBytesReader(w, r.Body, a.videos.TamanhoMaximo+folgaDoCorpo)
	r.Body = corpo
	video, err := a.receber(r, dono)
	if err != nil {
		if r.Context().Err() != nil {
			a.log.InfoContext(r.Context(), "envio interrompido pelo cliente", "usuario_id", dono.ID)
			return
		}
		_, _ = io.CopyN(io.Discard, corpo, leituraAposRecusa)
		a.falhar(w, r, err)
		return
	}
	api.Responder(w, http.StatusAccepted, paraResposta(video))
}

// receber repassa o arquivo ao caso de uso à medida que ele chega, sem gravá-lo em disco.
func (a *API) receber(r *http.Request, dono dominio.Dono) (dominio.Video, error) {
	partes, err := r.MultipartReader()
	if err != nil {
		return dominio.Video{}, errArquivoAusente
	}
	for {
		parte, err := partes.NextPart()
		if errors.Is(err, io.EOF) {
			return dominio.Video{}, errArquivoAusente
		}
		if err != nil {
			return dominio.Video{}, err
		}
		if ehOArquivo(parte) {
			return a.videos.Enviar(r.Context(), dono, parte.FileName(), parte)
		}
	}
}

func ehOArquivo(parte *multipart.Part) bool {
	return parte.FormName() == campoDoArquivo && parte.FileName() != ""
}

func (a *API) listar(w http.ResponseWriter, r *http.Request) {
	dono, ok := identificar(w, r)
	if !ok {
		return
	}
	limite := limitePadrao
	if texto := r.URL.Query().Get("limite"); texto != "" {
		valor, err := strconv.Atoi(texto)
		if err != nil || valor < 1 || valor > limiteMaximo {
			api.ResponderErro(w, http.StatusBadRequest, api.Erro{
				Codigo: "limite_invalido", Mensagem: "Use um limite entre 1 e 500.",
			})
			return
		}
		limite = valor
	}
	videos, err := a.videos.Listar(r.Context(), dono.ID, limite)
	if err != nil {
		a.falhar(w, r, err)
		return
	}
	resposta := struct {
		Videos        []videoResposta `json:"videos"`
		TamanhoMaximo int64           `json:"tamanho_maximo"`
	}{make([]videoResposta, 0, len(videos)), a.videos.TamanhoMaximo}
	for _, video := range videos {
		resposta.Videos = append(resposta.Videos, paraResposta(video))
	}
	api.Responder(w, http.StatusOK, resposta)
}

func (a *API) baixar(w http.ResponseWriter, r *http.Request) {
	dono, ok := identificar(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.falhar(w, r, dominio.ErrVideoNaoEncontrado)
		return
	}
	r = r.WithContext(registro.ComVideo(r.Context(), id.String()))
	video, conteudo, err := a.videos.Baixar(r.Context(), dono.ID, id)
	if err != nil {
		a.falhar(w, r, err)
		return
	}
	defer conteudo.Close() //nolint:errcheck // aberto só para leitura
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": video.NomeResultado()}))
	w.Header().Set("Cache-Control", "private, no-store")
	// ServeContent atende também a retomada de um download interrompido.
	http.ServeContent(w, r, "", video.AtualizadoEm, conteudo)
}

func (a *API) falhar(w http.ResponseWriter, r *http.Request, err error) {
	var corpoGrande *http.MaxBytesError
	switch {
	case errors.Is(err, errArquivoAusente):
		api.ResponderErro(w, http.StatusBadRequest, api.Erro{
			Codigo: "arquivo_ausente", Mensagem: "Envie o vídeo no campo \"video\" de um formulário.",
		})
	case errors.Is(err, dominio.ErrArquivoVazio):
		api.ResponderErro(w, http.StatusUnprocessableEntity, api.Erro{
			Codigo: "arquivo_vazio", Mensagem: "O arquivo está vazio.",
		})
	case errors.Is(err, dominio.ErrFormatoNaoSuportado):
		api.ResponderErro(w, http.StatusUnsupportedMediaType, api.Erro{
			Codigo: "formato_nao_suportado", Mensagem: "Este arquivo não é um vídeo aceito. Use mp4, mov, avi, mkv, webm, wmv ou flv.",
		})
	case errors.Is(err, dominio.ErrArquivoGrande), errors.As(err, &corpoGrande):
		api.ResponderErro(w, http.StatusRequestEntityTooLarge, api.Erro{
			Codigo: "arquivo_grande", Mensagem: "O vídeo passa do limite de " + emMB(a.videos.TamanhoMaximo) + ".",
		})
	case errors.Is(err, dominio.ErrVideoNaoEncontrado):
		api.ResponderErro(w, http.StatusNotFound, api.Erro{
			Codigo: "video_nao_encontrado", Mensagem: "Vídeo não encontrado.",
		})
	case errors.Is(err, dominio.ErrSemResultado):
		api.ResponderErro(w, http.StatusConflict, api.Erro{
			Codigo: "sem_resultado", Mensagem: "Este vídeo não tem imagens para baixar.",
		})
	default:
		a.log.ErrorContext(r.Context(), "falha inesperada", "erro", err)
		api.ResponderErro(w, http.StatusInternalServerError, api.Erro{
			Codigo: "erro_interno", Mensagem: "Algo deu errado. Tente de novo em instantes.",
		})
	}
}

func emMB(tamanho int64) string { return strconv.FormatInt(tamanho>>20, 10) + " MB" }

// identificar lê o usuário informado pelo gateway, que já conferiu o token.
func identificar(w http.ResponseWriter, r *http.Request) (dominio.Dono, bool) {
	id, err := uuid.Parse(r.Header.Get("X-Usuario-Id"))
	email := r.Header.Get("X-Usuario-Email")
	if err != nil || email == "" {
		api.ResponderErro(w, http.StatusUnauthorized, api.Erro{
			Codigo: "nao_autenticado", Mensagem: "Entre com seu e-mail e senha para continuar.",
		})
		return dominio.Dono{}, false
	}
	return dominio.Dono{ID: id, Email: email}, true
}
