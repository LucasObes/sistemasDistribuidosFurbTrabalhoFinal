<?php
// Cabeçalho/rodapé comum. Uso: page_start('Título'); ...html... page_end();

function page_start(string $title, bool $withPlayer = false): void
{
    $user = current_user();
    $unread = $user ? unread_notifications($user) : 0;
    $flash = flash();
    ?>
<!doctype html>
<html lang="pt-br" data-theme="light">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title><?= e($title) ?> · StreamHub</title>
    <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/@picocss/pico@2/css/pico.min.css">
    <?php if ($withPlayer): ?>
        <link rel="stylesheet" href="https://vjs.zencdn.net/8.10.0/video-js.css">
        <script src="https://vjs.zencdn.net/8.10.0/video.min.js"></script>
    <?php endif; ?>
    <style>
        .badge { padding: .1rem .5rem; border-radius: 1rem; font-size: .8rem; background: #e5e7eb; white-space: nowrap; }
        .badge.ok { background: #bbf7d0; } .badge.bad { background: #fecaca; }
        .video-js { width: 100%; aspect-ratio: 16 / 9; height: auto; }
        nav .brand { font-weight: bold; }
    </style>
</head>
<body>
<header class="container">
    <nav>
        <ul><li><a href="<?= $user ? '/home' : '/' ?>" class="brand">🎬 StreamHub</a></li></ul>
        <?php if ($user): ?>
            <ul>
                <li><a href="/home">Meus vídeos</a></li>
                <li><a href="/users">Usuários</a></li>
                <li><a href="/notifications">Notificações<?= $unread ? " ($unread)" : '' ?></a></li>
                <?php if ($user['is_reviewer']): ?>
                    <li><a href="/review">Revisão</a></li>
                    <li><a href="/videos">Todos os vídeos</a></li>
                <?php endif; ?>
                <li><a href="/logout" class="secondary"><?= e($user['username']) ?> · sair</a></li>
            </ul>
        <?php endif; ?>
    </nav>
</header>
<main class="container">
    <?php if ($flash): ?><article><?= e($flash) ?></article><?php endif; ?>
<?php
}

function page_end(): void
{
    echo "</main></body></html>";
}

function status_badge(array $video): string
{
    [$label, $class] = STATUS_LABELS[$video['status']] ?? [$video['status'], ''];
    $html = '<span class="badge ' . $class . '">' . e($label) . '</span>';
    if (!empty($video['reason'])) {
        $reason = REASON_LABELS[$video['reason']] ?? $video['reason'];
        $detail = !empty($video['detail']) ? ': ' . $video['detail'] : '';
        $html .= ' <small>' . e($reason . $detail) . '</small>';
    }
    return $html;
}
