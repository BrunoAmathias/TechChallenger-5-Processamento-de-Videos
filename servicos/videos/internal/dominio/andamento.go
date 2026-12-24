package dominio

import (
	"errors"
	"uuid"
)

// Andamento é uma mudança de status informada pelo processador.
type Andamento struct {
	VideoID        uuid.UUID
	Status         Status
	ChaveResultado string
	Imagens        int
	MotivoErro     string
}

// Validar confere se o andamento traz o que o status exige.
func (a Andamento) Validar() error {
	switch a.Status {
	case Processando:
		return nil
	case Concluido:
		if a.ChaveResultado == "" || a.Imagens <= 0 {
			return errors.New("vídeo concluído sem resultado")
		}
		return nil
	case Erro:
		if a.MotivoErro == "" {
			return errors.New("vídeo com erro sem motivo")
		}
		return nil
	}
	return errors.New("status inesperado")
}

// StatusAnteriores diz a partir de quais status a mudança vale. Os eventos podem chegar
// repetidos ou fora de ordem, e um vídeo finalizado não volta atrás.
func (a Andamento) StatusAnteriores() []Status {
	if a.Status == Processando {
		return []Status{NaFila}
	}
	return []Status{NaFila, Processando}
}
