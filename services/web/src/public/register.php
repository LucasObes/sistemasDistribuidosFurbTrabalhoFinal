<?php
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

if (current_user()) redirect('/home');

$error = null;
if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $username = trim($_POST['username'] ?? '');
    $password = $_POST['password'] ?? '';
    if (!preg_match('/^[a-zA-Z0-9_.-]{3,30}$/', $username)) {
        $error = 'Usuário deve ter 3 a 30 caracteres (letras, números, _ . -).';
    } elseif (strlen($password) < 4) {
        $error = 'Senha deve ter pelo menos 4 caracteres.';
    } else {
        $stmt = db()->prepare(
            'INSERT INTO users (username, password_hash) VALUES (:u, :h)
             ON CONFLICT (username) DO NOTHING RETURNING *'
        );
        $stmt->execute(['u' => $username, 'h' => password_hash($password, PASSWORD_DEFAULT)]);
        $row = $stmt->fetch();
        if ($row) {
            login($row);
            flash('Conta criada. Bem-vindo!');
            redirect('/home');
        }
        $error = 'Esse usuário já existe.';
    }
}

page_start('Cadastro');
?>
<article style="max-width: 420px; margin: 3rem auto;">
    <h2>Criar conta</h2>
    <?php if ($error): ?><p><mark><?= e($error) ?></mark></p><?php endif; ?>
    <form method="post">
        <input name="username" placeholder="Usuário" required autofocus value="<?= e($_POST['username'] ?? '') ?>">
        <input name="password" type="password" placeholder="Senha" required>
        <small>Não há recuperação de senha, guarde-a bem.</small>
        <button type="submit">Cadastrar</button>
    </form>
    <p>Já tem conta? <a href="/">Entrar</a></p>
</article>
<?php page_end();
