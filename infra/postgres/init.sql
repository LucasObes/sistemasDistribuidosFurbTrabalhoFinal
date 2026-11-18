-- Um banco (e um usuário) por serviço: nenhum serviço acessa o banco de outro.
-- As tabelas são criadas por cada serviço na própria inicialização.
CREATE USER accounts WITH PASSWORD 'accounts';
CREATE DATABASE accounts OWNER accounts;

CREATE USER video WITH PASSWORD 'video';
CREATE DATABASE video OWNER video;

CREATE USER quota WITH PASSWORD 'quota';
CREATE DATABASE quota OWNER quota;

CREATE USER notification WITH PASSWORD 'notification';
CREATE DATABASE notification OWNER notification;

CREATE USER importer WITH PASSWORD 'importer';
CREATE DATABASE importer OWNER importer;
