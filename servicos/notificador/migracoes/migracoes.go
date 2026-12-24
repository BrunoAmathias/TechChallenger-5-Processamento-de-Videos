// Package migracoes contém os scripts SQL do banco do serviço notificador.
package migracoes

import "embed"

// Arquivos são aplicados em ordem de nome quando o serviço inicia.
//
//go:embed *.sql
var Arquivos embed.FS
