package aplicacao

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/acesso/internal/dominio"
)

type usuariosEmMemoria map[string]dominio.Usuario

func (u usuariosEmMemoria) Criar(_ context.Context, usuario dominio.Usuario) (dominio.Usuario, error) {
	if _, existe := u[usuario.Email]; existe {
		return dominio.Usuario{}, dominio.ErrEmailJaCadastrado
	}
	usuario.ID = "id-" + usuario.Email
	u[usuario.Email] = usuario
	return usuario, nil
}

func (u usuariosEmMemoria) BuscarPorEmail(_ context.Context, email string) (dominio.Usuario, error) {
	usuario, existe := u[email]
	if !existe {
		return dominio.Usuario{}, dominio.ErrUsuarioNaoEncontrado
	}
	return usuario, nil
}

type tentativasEmMemoria map[string]int

func (t tentativasEmMemoria) Registrar(_ context.Context, email, origem string, _ time.Duration) (int, error) {
	t[email+origem]++
	return t[email+origem], nil
}

func (t tentativasEmMemoria) Limpar(_ context.Context, email, origem string) error {
	delete(t, email+origem)
	return nil
}

// senhasFalsas registra quantas conferências foram feitas.
type senhasFalsas struct{ conferencias int }

func (*senhasFalsas) Gerar(senha string) (string, error) { return "hash:" + senha, nil }
func (s *senhasFalsas) Conferir(hash, senha string) bool {
	s.conferencias++
	return hash == "hash:"+senha
}

type tokensFalsos struct{}

func (tokensFalsos) Emitir(u dominio.Usuario) (Token, error) {
	return Token{Valor: "token:" + u.ID}, nil
}
func (tokensFalsos) Validar(string) (dominio.Usuario, error) {
	return dominio.Usuario{}, dominio.ErrTokenInvalido
}

func novoAcesso(t *testing.T) (*Acesso, usuariosEmMemoria, *senhasFalsas) {
	t.Helper()
	usuarios, senhas := usuariosEmMemoria{}, &senhasFalsas{}
	acesso, err := NovoAcesso(usuarios, tentativasEmMemoria{}, senhas, tokensFalsos{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acesso.Cadastrar(t.Context(), "Ana", "ana@exemplo.com", "senha-boa"); err != nil {
		t.Fatal(err)
	}
	return acesso, usuarios, senhas
}

func TestCadastrarGuardaSoOHashDaSenha(t *testing.T) {
	_, usuarios, _ := novoAcesso(t)
	if got := usuarios["ana@exemplo.com"].SenhaHash; got != "hash:senha-boa" {
		t.Errorf("esperava o hash, recebeu %q", got)
	}
}

func TestCadastrarRecusaEmailRepetido(t *testing.T) {
	acesso, _, _ := novoAcesso(t)
	_, err := acesso.Cadastrar(t.Context(), "Outra Ana", "ANA@exemplo.com", "outra-senha")
	if !errors.Is(err, dominio.ErrEmailJaCadastrado) {
		t.Errorf("esperava e-mail já cadastrado, recebeu %v", err)
	}
}

func TestEntrarEmiteToken(t *testing.T) {
	acesso, _, _ := novoAcesso(t)
	usuario, token, err := acesso.Entrar(t.Context(), " Ana@Exemplo.com ", "senha-boa", "10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if usuario.Nome != "Ana" || token.Valor != "token:id-ana@exemplo.com" {
		t.Errorf("resposta inesperada: %+v %+v", usuario, token)
	}
}

func TestEntrarNaoRevelaSeOEmailExiste(t *testing.T) {
	acesso, _, senhas := novoAcesso(t)
	for _, email := range []string{"ana@exemplo.com", "ninguem@exemplo.com"} {
		antes := senhas.conferencias
		_, _, err := acesso.Entrar(t.Context(), email, "senha-errada", "10.0.0.1")
		if !errors.Is(err, dominio.ErrCredenciaisInvalidas) {
			t.Errorf("%s: esperava credenciais inválidas, recebeu %v", email, err)
		}
		if senhas.conferencias != antes+1 {
			t.Errorf("%s: a conferência da senha deveria ocorrer nos dois casos", email)
		}
	}
}

func TestEntrarBloqueiaAposMuitasTentativas(t *testing.T) {
	acesso, _, _ := novoAcesso(t)
	for range limiteDeTentativas {
		if _, _, err := acesso.Entrar(t.Context(), "ana@exemplo.com", "errada", "10.0.0.1"); !errors.Is(err, dominio.ErrCredenciaisInvalidas) {
			t.Fatalf("esperava credenciais inválidas, recebeu %v", err)
		}
	}
	if _, _, err := acesso.Entrar(t.Context(), "ana@exemplo.com", "senha-boa", "10.0.0.1"); !errors.Is(err, dominio.ErrMuitasTentativas) {
		t.Errorf("esperava bloqueio, recebeu %v", err)
	}
	if _, _, err := acesso.Entrar(t.Context(), "ana@exemplo.com", "senha-boa", "10.0.0.2"); err != nil {
		t.Errorf("outra origem não deveria ser bloqueada: %v", err)
	}
}

func TestEntrarZeraAsTentativasAposSucesso(t *testing.T) {
	acesso, _, _ := novoAcesso(t)
	for range 3 {
		for range limiteDeTentativas - 1 {
			_, _, _ = acesso.Entrar(t.Context(), "ana@exemplo.com", "errada", "10.0.0.1")
		}
		if _, _, err := acesso.Entrar(t.Context(), "ana@exemplo.com", "senha-boa", "10.0.0.1"); err != nil {
			t.Fatalf("não esperava erro: %v", err)
		}
	}
}
