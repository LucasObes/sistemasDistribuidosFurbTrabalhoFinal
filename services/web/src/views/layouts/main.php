<?php

use app\assets\AppAsset;
use yii\helpers\Html;

AppAsset::register($this);
$user = Yii::$app->user->identity;
$unread = $this->params['unreadCount'] ?? 0;
?>
<?php $this->beginPage(); ?>
<!doctype html>
<html lang="<?= Html::encode(Yii::$app->language) ?>" data-theme="light">
<head>
    <meta charset="<?= Html::encode(Yii::$app->charset) ?>">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <link rel="icon" href="data:,">
    <?= Html::csrfMetaTags() ?>
    <title><?= Html::encode($this->title) ?> · StreamHub</title>
    <?php $this->head(); ?>
</head>
<body>
<?php $this->beginBody(); ?>
<header class="container">
    <nav aria-label="Navegação principal">
        <ul>
            <li><?= Html::a('🎬 StreamHub', $user ? ['/video/index'] : ['/auth/login'], ['class' => 'brand']) ?></li>
        </ul>

        <?php if ($user !== null) : ?>
            <ul>
                <li><?= Html::a('Meus vídeos', ['/video/index']) ?></li>
                <li><?= Html::a('Usuários', ['/social/users']) ?></li>
                <li><?= Html::a('Notificações' . ($unread ? " ({$unread})" : ''), ['/social/notifications']) ?></li>

                <?php if ($user->isReviewer) : ?>
                    <li><?= Html::a('Revisão', ['/video/review']) ?></li>
                    <li><?= Html::a('Todos os vídeos', ['/video/all']) ?></li>
                <?php endif; ?>

                <li>
                    <?= Html::beginForm(['/auth/logout'], 'post', ['class' => 'inline-form']) ?>
                    <?= Html::submitButton(Html::encode($user->username) . ' · sair', ['class' => 'link-button']) ?>
                    <?= Html::endForm() ?>
                </li>
            </ul>
        <?php endif; ?>

    </nav>
</header>
<main class="container">

    <?php foreach (Yii::$app->session->getAllFlashes() as $message) : ?>
        <article role="status"><?= Html::encode($message) ?></article>
    <?php endforeach; ?>

    <?= $content ?>
</main>
<?php $this->endBody(); ?>
</body>
</html>
<?php $this->endPage(); ?>
