<?php
// Migração do banco "accounts": tabela de usuários + avaliador padrão (admin/admin).
require __DIR__ . '/lib/bootstrap.php';

for ($attempt = 1; ; $attempt++) {
    try {
        $pdo = db();
        break;
    } catch (PDOException $e) {
        fwrite(STDERR, "accounts db not ready ({$e->getMessage()}), retry $attempt\n");
        if ($attempt >= 30) exit(1);
        sleep(2);
    }
}

$pdo->exec(<<<SQL
    CREATE TABLE IF NOT EXISTS users (
        id            BIGSERIAL PRIMARY KEY,
        username      TEXT NOT NULL UNIQUE,
        password_hash TEXT NOT NULL,
        is_reviewer   BOOLEAN NOT NULL DEFAULT false,
        created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
    )
SQL);

$stmt = $pdo->prepare(
    "INSERT INTO users (username, password_hash, is_reviewer) VALUES ('admin', :hash, true)
     ON CONFLICT (username) DO NOTHING"
);
$stmt->execute(['hash' => password_hash('admin', PASSWORD_DEFAULT)]);

echo "accounts migrated\n";
