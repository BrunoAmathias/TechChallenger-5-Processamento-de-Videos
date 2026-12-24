// Package config lê a configuração dos serviços a partir de variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// Leitor acumula os erros de leitura para que o serviço informe, de uma só vez,
// todas as variáveis que faltam.
type Leitor struct {
	erros []error
}

// Obrigatoria devolve o valor da variável e registra um erro se ela estiver vazia.
func (l *Leitor) Obrigatoria(nome string) string {
	valor := os.Getenv(nome)
	if valor == "" {
		l.erros = append(l.erros, fmt.Errorf("variável de ambiente obrigatória ausente: %s", nome))
	}
	return valor
}

// Opcional devolve o valor da variável ou o padrão informado.
func (l *Leitor) Opcional(nome, padrao string) string {
	if valor := os.Getenv(nome); valor != "" {
		return valor
	}
	return padrao
}

// Numero devolve o valor inteiro da variável ou o padrão informado. Registra um erro se
// o valor não for um número maior que zero.
func (l *Leitor) Numero(nome string, padrao int) int {
	texto := os.Getenv(nome)
	if texto == "" {
		return padrao
	}
	valor, err := strconv.Atoi(texto)
	if err != nil || valor <= 0 {
		l.erros = append(l.erros, fmt.Errorf("%s precisa ser um número maior que zero", nome))
	}
	return valor
}

// Erro devolve todos os erros acumulados, ou nil.
func (l *Leitor) Erro() error {
	return errors.Join(l.erros...)
}
