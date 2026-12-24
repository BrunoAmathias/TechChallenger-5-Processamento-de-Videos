// Package aplicacao contém os casos de uso do serviço de acesso.
package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
)

const (
	limiteDeTentativas = 5
	janelaDeTentativas = 15 * time.Minute
)

// Usuarios guarda os usuários cadastrados.
type Usuarios interface {
	// Criar devolve dominio.ErrEmailJaCadastrado se o e-mail já existir.
	Criar(ctx context.Context, usuario dominio.Usuario) (dominio.Usuario, error)
	// BuscarPorEmail devolve dominio.ErrUsuarioNaoEncontrado se não houver cadastro.
	BuscarPorEmail(ctx context.Context, email string) (dominio.Usuario, error)
}

// Tentativas conta os logins recentes para conter a adivinhação de senhas.
type Tentativas interface {
	// Registrar soma uma tentativa e devolve o total na janela atual.
	Registrar(ctx context.Context, email, origem string, janela time.Duration) (int, error)
	Limpar(ctx context.Context, email, origem string) error
}

// Senhas gera e confere os hashes de senha.
type Senhas interface {
	Gerar(senha string) (string, error)
	Conferir(hash, senha string) bool
}

// Token é a credencial entregue após o login.
type Token struct {
	Valor    string
	ExpiraEm time.Time
}

// Tokens emite e valida os tokens de acesso.
type Tokens interface {
	Emitir(usuario dominio.Usuario) (Token, error)
	// Validar devolve dominio.ErrTokenInvalido se o token não puder ser aceito.
	Validar(valor string) (dominio.Usuario, error)
}

// Acesso reúne os casos de uso de cadastro e login.
type Acesso struct {
	usuarios   Usuarios
	tentativas Tentativas
	senhas     Senhas
	tokens     Tokens
	// hashFicticio iguala o tempo de resposta quando o e-mail não existe.
	hashFicticio string
}

// NovoAcesso monta os casos de uso com suas dependências.
func NovoAcesso(usuarios Usuarios, tentativas Tentativas, senhas Senhas, tokens Tokens) (*Acesso, error) {
	hashFicticio, err := senhas.Gerar("senha-que-ninguem-usa")
	if err != nil {
		return nil, fmt.Errorf("preparar a conferência de senhas: %w", err)
	}
	return &Acesso{usuarios, tentativas, senhas, tokens, hashFicticio}, nil
}

// Cadastrar cria um usuário novo.
func (a *Acesso) Cadastrar(ctx context.Context, nome, email, senha string) (dominio.Usuario, error) {
	usuario, err := dominio.NovoUsuario(nome, email, senha)
	if err != nil {
		return dominio.Usuario{}, err
	}
	if usuario.SenhaHash, err = a.senhas.Gerar(senha); err != nil {
		return dominio.Usuario{}, fmt.Errorf("gerar o hash da senha: %w", err)
	}
	return a.usuarios.Criar(ctx, usuario)
}

// Entrar confere as credenciais e emite um token. A origem é o endereço de quem
// tenta entrar: o limite vale para o par e-mail e origem, para que ninguém bloqueie
// a conta de outra pessoa.
func (a *Acesso) Entrar(ctx context.Context, email, senha, origem string) (dominio.Usuario, Token, error) {
	email = dominio.NormalizarEmail(email)
	if !dominio.EmailValido(email) {
		// Nenhum cadastro tem um e-mail assim, então não há o que contar nem buscar.
		return dominio.Usuario{}, Token{}, dominio.ErrCredenciaisInvalidas
	}

	// A tentativa é contada antes da conferência, para que pedidos simultâneos não
	// passem do limite.
	total, err := a.tentativas.Registrar(ctx, email, origem, janelaDeTentativas)
	if err != nil {
		return dominio.Usuario{}, Token{}, fmt.Errorf("registrar a tentativa: %w", err)
	}
	if total > limiteDeTentativas {
		return dominio.Usuario{}, Token{}, dominio.ErrMuitasTentativas
	}

	usuario, err := a.usuarios.BuscarPorEmail(ctx, email)
	if errors.Is(err, dominio.ErrUsuarioNaoEncontrado) {
		a.senhas.Conferir(a.hashFicticio, senha)
		return dominio.Usuario{}, Token{}, dominio.ErrCredenciaisInvalidas
	}
	if err != nil {
		return dominio.Usuario{}, Token{}, fmt.Errorf("buscar o usuário: %w", err)
	}
	if !a.senhas.Conferir(usuario.SenhaHash, senha) {
		return dominio.Usuario{}, Token{}, dominio.ErrCredenciaisInvalidas
	}

	if err := a.tentativas.Limpar(ctx, email, origem); err != nil {
		return dominio.Usuario{}, Token{}, fmt.Errorf("limpar as tentativas: %w", err)
	}
	token, err := a.tokens.Emitir(usuario)
	if err != nil {
		return dominio.Usuario{}, Token{}, fmt.Errorf("emitir o token: %w", err)
	}
	return usuario, token, nil
}

// Identificar devolve o usuário dono do token.
func (a *Acesso) Identificar(token string) (dominio.Usuario, error) {
	return a.tokens.Validar(token)
}
