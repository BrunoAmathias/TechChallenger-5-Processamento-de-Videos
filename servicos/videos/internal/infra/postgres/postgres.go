// Package postgres guarda os vídeos e os eventos a publicar no PostgreSQL.
package postgres

import (
	"context"
	"encoding/json"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/videos/internal/dominio"
)

const eventoVideoEnviado = "video.enviado"

// videoEnviado é o corpo do evento lido pelo processador. O e-mail segue junto para
// que o notificador não precise consultar outro serviço.
type videoEnviado struct {
	VideoID       string    `json:"video_id"`
	UsuarioID     string    `json:"usuario_id"`
	UsuarioEmail  string    `json:"usuario_email"`
	NomeArquivo   string    `json:"nome_arquivo"`
	ChaveOriginal string    `json:"chave_original"`
	EnviadoEm     time.Time `json:"enviado_em"`
}

// Videos implementa aplicacao.Repositorio.
type Videos struct{ Conexoes *pgxpool.Pool }

// Criar grava o vídeo e o evento na mesma transação: ou os dois existem, ou nenhum.
func (v Videos) Criar(ctx context.Context, video dominio.Video) error {
	corpo, err := json.Marshal(videoEnviado{
		VideoID:       video.ID.String(),
		UsuarioID:     video.Dono.ID.String(),
		UsuarioEmail:  video.Dono.Email,
		NomeArquivo:   video.NomeArquivo,
		ChaveOriginal: video.ChaveOriginal(),
		EnviadoEm:     video.CriadoEm,
	})
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, v.Conexoes, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO videos (id, usuario_id, usuario_email, nome_arquivo, tamanho, status, criado_em, atualizado_em)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			video.ID.String(), video.Dono.ID.String(), video.Dono.Email, video.NomeArquivo, video.Tamanho,
			video.Status, video.CriadoEm, video.AtualizadoEm)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO eventos_a_publicar (tipo, corpo) VALUES ($1, $2)`, eventoVideoEnviado, corpo)
		return err
	})
}

// Listar devolve os vídeos do usuário, do mais novo para o mais antigo.
func (v Videos) Listar(ctx context.Context, usuarioID uuid.UUID, limite int) ([]dominio.Video, error) {
	linhas, err := v.Conexoes.Query(ctx,
		`SELECT id::text, usuario_email, nome_arquivo, tamanho, status, coalesce(motivo_erro, ''), criado_em, atualizado_em
		 FROM videos WHERE usuario_id = $1 ORDER BY id DESC LIMIT $2`, usuarioID.String(), limite)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(linhas, func(linha pgx.CollectableRow) (dominio.Video, error) {
		video := dominio.Video{Dono: dominio.Dono{ID: usuarioID}}
		var id string
		err := linha.Scan(&id, &video.Dono.Email, &video.NomeArquivo, &video.Tamanho, &video.Status,
			&video.MotivoErro, &video.CriadoEm, &video.AtualizadoEm)
		if err != nil {
			return dominio.Video{}, err
		}
		video.ID, err = uuid.Parse(id)
		return video, err
	})
}

// Eventos implementa mensageria.Pendentes.
type Eventos struct{ Conexoes *pgxpool.Pool }

// Publicar entrega até limite eventos à função informada, em ordem, e apaga os que
// ela aceitar. Para no primeiro que falhar e devolve quantos foram publicados.
//
// SKIP LOCKED permite que várias cópias do serviço publiquem sem repetir eventos.
func (e Eventos) Publicar(ctx context.Context, limite int, publicar func(tipo string, corpo []byte) error) (int, error) {
	publicados := 0
	var falha error
	err := pgx.BeginFunc(ctx, e.Conexoes, func(tx pgx.Tx) error {
		type evento struct {
			ID    int64
			Tipo  string
			Corpo []byte
		}
		linhas, err := tx.Query(ctx,
			`SELECT id, tipo, corpo FROM eventos_a_publicar ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, limite)
		if err != nil {
			return err
		}
		eventos, err := pgx.CollectRows(linhas, pgx.RowToStructByPos[evento])
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(eventos))
		for _, evento := range eventos {
			if falha = publicar(evento.Tipo, evento.Corpo); falha != nil {
				break
			}
			ids = append(ids, evento.ID)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM eventos_a_publicar WHERE id = ANY($1)`, ids); err != nil {
			return err
		}
		publicados = len(ids)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return publicados, falha
}
