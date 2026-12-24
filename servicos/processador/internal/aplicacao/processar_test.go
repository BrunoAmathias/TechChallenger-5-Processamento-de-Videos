package aplicacao

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/BrunoAmathias/TechChallenger-5-Processamento-de-Videos/servicos/processador/internal/dominio"
)

var (
	errRede = errors.New("rede fora do ar")
	pedido  = dominio.Pedido{VideoID: "v1", UsuarioID: "u1", ChaveOriginal: "u1/v1"}
)

type arquivosFalsos struct {
	conteudo    map[string][]byte
	prontos     map[string]dominio.Resultado
	falhaBaixar error
	falhaGravar error
}

func (a *arquivosFalsos) Baixar(_ context.Context, _, destino string) error {
	if a.falhaBaixar != nil {
		return a.falhaBaixar
	}
	return os.WriteFile(destino, []byte("vídeo"), 0o600)
}

func (a *arquivosFalsos) Gravar(_ context.Context, chave string, imagens int, escrever func(io.Writer) error) (dominio.Resultado, error) {
	if a.falhaGravar != nil {
		return dominio.Resultado{}, a.falhaGravar
	}
	var destino bytes.Buffer
	if err := escrever(&destino); err != nil {
		return dominio.Resultado{}, err
	}
	a.conteudo[chave] = destino.Bytes()
	a.prontos[chave] = dominio.Resultado{Chave: chave, Tamanho: int64(destino.Len()), Imagens: imagens}
	return a.prontos[chave], nil
}

func (a *arquivosFalsos) Resultado(_ context.Context, chave string) (dominio.Resultado, bool, error) {
	resultado, existe := a.prontos[chave]
	return resultado, existe, nil
}

type extratorFalso func(ctx context.Context, video, pasta string) ([]string, error)

func (e extratorFalso) Extrair(ctx context.Context, video, pasta string) ([]string, error) {
	return e(ctx, video, pasta)
}

func duasImagens(_ context.Context, video, pasta string) ([]string, error) {
	if _, err := os.Stat(video); err != nil {
		return nil, err
	}
	var caminhos []string
	for n := range 2 {
		caminho := filepath.Join(pasta, fmt.Sprintf("frame_%d.png", n+1))
		if err := os.WriteFile(caminho, []byte{byte(n)}, 0o600); err != nil {
			return nil, err
		}
		caminhos = append(caminhos, caminho)
	}
	return caminhos, nil
}

// eventosFalsos anota os eventos na ordem em que são publicados.
type eventosFalsos struct {
	publicados     []string
	falhaConcluido error
	medidos        int
}

func (e *eventosFalsos) Processando(context.Context, dominio.Pedido) error {
	e.publicados = append(e.publicados, "processando")
	return nil
}

func (e *eventosFalsos) Concluido(_ context.Context, _ dominio.Pedido, r dominio.Resultado) error {
	if e.falhaConcluido != nil {
		return e.falhaConcluido
	}
	e.publicados = append(e.publicados, fmt.Sprintf("concluido:%d", r.Imagens))
	return nil
}

func (e *eventosFalsos) Falhou(_ context.Context, _ dominio.Pedido, explicacao dominio.Explicacao) error {
	e.publicados = append(e.publicados, "falhou:"+explicacao.Motivo)
	return nil
}

func novo(t *testing.T, extrair extratorFalso) (*Processador, *arquivosFalsos, *eventosFalsos) {
	t.Helper()
	arquivos := &arquivosFalsos{conteudo: map[string][]byte{}, prontos: map[string]dominio.Resultado{}}
	eventos := &eventosFalsos{}
	p := &Processador{
		Arquivos: arquivos, Extrator: extrair, Eventos: eventos,
		Log: slog.New(slog.DiscardHandler), Pasta: t.TempDir(), TempoMaximo: time.Minute,
		Medir: func(time.Duration) { eventos.medidos++ },
	}
	t.Cleanup(func() {
		if sobras, err := os.ReadDir(p.Pasta); err != nil || len(sobras) != 0 {
			t.Errorf("sobraram arquivos temporários: %v (%v)", sobras, err)
		}
	})
	return p, arquivos, eventos
}

func conferirEventos(t *testing.T, eventos *eventosFalsos, esperados ...string) {
	t.Helper()
	if !slices.Equal(eventos.publicados, esperados) {
		t.Errorf("esperava os eventos %v, recebeu %v", esperados, eventos.publicados)
	}
}

func TestProcessarGeraOZipComAsImagens(t *testing.T) {
	p, arquivos, eventos := novo(t, duasImagens)
	if err := p.Processar(t.Context(), pedido); err != nil {
		t.Fatal(err)
	}
	conferirEventos(t, eventos, "processando", "concluido:2")

	conteudo := arquivos.conteudo["u1/v1.zip"]
	compactado, err := zip.NewReader(bytes.NewReader(conteudo), int64(len(conteudo)))
	if err != nil {
		t.Fatal(err)
	}
	if len(compactado.File) != 2 || compactado.File[0].Name != "frame_1.png" {
		t.Errorf("conteúdo inesperado: %v", compactado.File)
	}
}

func TestPedidoRepetidoNaoProcessaDeNovo(t *testing.T) {
	extracoes := 0
	p, _, eventos := novo(t, func(ctx context.Context, video, pasta string) ([]string, error) {
		extracoes++
		return duasImagens(ctx, video, pasta)
	})
	for range 2 {
		if err := p.Processar(t.Context(), pedido); err != nil {
			t.Fatal(err)
		}
	}
	if extracoes != 1 {
		t.Errorf("esperava uma extração, houve %d", extracoes)
	}
	conferirEventos(t, eventos, "processando", "concluido:2", "concluido:2")
	if eventos.medidos != 1 {
		t.Errorf("esperava uma medida, houve %d", eventos.medidos)
	}
}

func TestFalhaDefinitivaEInformadaSemRepetir(t *testing.T) {
	ilegivel, _ := dominio.ExplicarDefinitiva(dominio.ErrVideoIlegivel)
	demorado, _ := dominio.ExplicarDefinitiva(dominio.ErrTempoEsgotado)

	p, _, eventos := novo(t, func(context.Context, string, string) ([]string, error) { return nil, dominio.ErrVideoIlegivel })
	if err := p.Processar(t.Context(), pedido); err != nil {
		t.Errorf("não deveria repetir: %v", err)
	}
	conferirEventos(t, eventos, "processando", "falhou:"+ilegivel.Motivo)

	p, _, eventos = novo(t, func(ctx context.Context, _, _ string) ([]string, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	p.TempoMaximo = time.Millisecond
	if err := p.Processar(t.Context(), pedido); err != nil {
		t.Errorf("não deveria repetir: %v", err)
	}
	conferirEventos(t, eventos, "processando", "falhou:"+demorado.Motivo)
}

func TestFalhaPassageiraDevolveOPedido(t *testing.T) {
	p, arquivos, eventos := novo(t, duasImagens)
	arquivos.falhaBaixar = errRede
	if err := p.Processar(t.Context(), pedido); !errors.Is(err, errRede) {
		t.Errorf("baixar: esperava a falha da rede, recebeu %v", err)
	}
	arquivos.falhaBaixar, arquivos.falhaGravar = nil, errRede
	if err := p.Processar(t.Context(), pedido); !errors.Is(err, errRede) {
		t.Errorf("gravar: esperava a falha da rede, recebeu %v", err)
	}
	conferirEventos(t, eventos, "processando", "processando")
}

func TestEncerramentoNaoContaComoVideoDemorado(t *testing.T) {
	ctx, cancelar := context.WithCancel(t.Context())
	p, _, eventos := novo(t, func(ctx context.Context, _, _ string) ([]string, error) {
		cancelar()
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if err := p.Processar(ctx, pedido); !errors.Is(err, context.Canceled) {
		t.Errorf("esperava o cancelamento, recebeu %v", err)
	}
	conferirEventos(t, eventos, "processando")
}

func TestDesistir(t *testing.T) {
	p, _, eventos := novo(t, duasImagens)
	if err := p.Desistir(t.Context(), pedido); err != nil {
		t.Fatal(err)
	}
	conferirEventos(t, eventos, "falhou:"+dominio.TentativasEsgotadas.Motivo)

	// O .zip ficou pronto, mas o aviso falhou em todas as tentativas.
	p, _, eventos = novo(t, duasImagens)
	eventos.falhaConcluido = errRede
	if err := p.Processar(t.Context(), pedido); !errors.Is(err, errRede) {
		t.Fatalf("esperava a falha do aviso, recebeu %v", err)
	}
	eventos.falhaConcluido = nil
	if err := p.Desistir(t.Context(), pedido); err != nil {
		t.Fatal(err)
	}
	conferirEventos(t, eventos, "processando", "concluido:2")
}
