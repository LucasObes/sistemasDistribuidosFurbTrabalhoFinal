<?php
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

// Landing page = login.
if (current_user()) redirect('/home');

$next = $_GET['next'] ?? '/home';
if (!str_starts_with($next, '/') || str_starts_with($next, '//')) $next = '/home';

$error = null;
if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    $stmt = db()->prepare('SELECT * FROM users WHERE username = :u');
    $stmt->execute(['u' => trim($_POST['username'] ?? '')]);
    $row = $stmt->fetch();
    if ($row && password_verify($_POST['password'] ?? '', $row['password_hash'])) {
        login($row);
        redirect($next);
    }
    $error = 'Usuário ou senha inválidos.';
}

page_start('Entrar');
?>
<article style="max-width: 420px; margin: 3rem auto;">
    <h2>Entrar</h2>
    <?php if ($error): ?><p><mark><?= e($error) ?></mark></p><?php endif; ?>
    <form method="post">
        <input name="username" placeholder="Usuário" required autofocus>
        <input name="password" type="password" placeholder="Senha" required>
        <button type="submit">Entrar</button>
    </form>
    <p>Não tem conta? <a href="/register">Cadastre-se</a></p>
</article>
<?php page_end();
