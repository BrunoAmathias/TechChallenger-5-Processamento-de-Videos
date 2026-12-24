// Comando acesso: cadastro, login e emissão do token de acesso.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/banco"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/config"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/saude"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/internal/plataforma/servico"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/aplicacao"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/infra/api"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/infra/postgres"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/infra/seguranca"
	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/migracoes"
)

func main() {
	servico.Principal("acesso", montar)
}

func montar(ctx context.Context, log *slog.Logger, cfg *config.Leitor) (servico.Partes, error) {
	bancoURL := cfg.Obrigatoria("BANCO_URL")
	chave := cfg.Obrigatoria("TOKEN_CHAVE")
	validadeTexto := cfg.Opcional("TOKEN_VALIDADE", "1h")
	// Só o ambiente local, sem HTTPS, deve usar "nao".
	cookieSeguro := cfg.Opcional("COOKIE_SEGURO", "sim") != "nao"
	if err := cfg.Erro(); err != nil {
		return servico.Partes{}, err
	}

	validade, err := time.ParseDuration(validadeTexto)
	if err != nil || validade <= 0 {
		return servico.Partes{}, fmt.Errorf("TOKEN_VALIDADE inválida: %q", validadeTexto)
	}
	tokens, err := seguranca.NovoJWT(chave, validade)
	if err != nil {
		return servico.Partes{}, err
	}
	conexoes, err := banco.Abrir(ctx, bancoURL, migracoes.Arquivos)
	if err != nil {
		return servico.Partes{}, err
	}
	acesso, err := aplicacao.NovoAcesso(
		postgres.Usuarios{Conexoes: conexoes},
		postgres.Tentativas{Conexoes: conexoes},
		seguranca.Bcrypt{Custo: bcrypt.DefaultCost + 2},
		tokens,
	)
	if err != nil {
		conexoes.Close()
		return servico.Partes{}, err
	}

	return servico.Partes{
		Rotas:        api.Nova(acesso, log, cookieSeguro).Registrar,
		Verificacoes: map[string]saude.Verificacao{"banco": conexoes.Ping},
		Encerrar:     conexoes.Close,
	}, nil
}
