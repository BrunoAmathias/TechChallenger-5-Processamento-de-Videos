#!/bin/sh
# Cria um banco e um usuário por serviço. Cada usuário só acessa o próprio banco.
# Executado pela imagem oficial do PostgreSQL na primeira inicialização.
set -eu

criar_banco() {
    psql -v ON_ERROR_STOP=1 -v nome="$1" -v senha="$2" --username "$POSTGRES_USER" --dbname postgres <<-'SQL'
		CREATE ROLE :"nome" LOGIN PASSWORD :'senha';
		CREATE DATABASE :"nome" OWNER :"nome";
		REVOKE ALL ON DATABASE :"nome" FROM PUBLIC;
	SQL
}

criar_banco acesso "$ACESSO_BANCO_SENHA"
criar_banco videos "$VIDEOS_BANCO_SENHA"
criar_banco notificador "$NOTIFICADOR_BANCO_SENHA"
