<?php

use yii\helpers\Html;

$this->title = 'Entrar';
?>
<article class="auth-card">
    <h2>Entrar</h2>
    <?= Html::errorSummary($model, ['class' => 'form-errors', 'header' => '', 'role' => 'alert']) ?>
    <?= Html::beginForm('', 'post') ?>
        <?= Html::label('Usuário', 'username') ?>
        <?= Html::textInput('username', $model->username, [
            'id' => 'username', 'required' => true, 'autofocus' => true, 'autocomplete' => 'username',
        ]) ?>
        <?= Html::label('Senha', 'password') ?>
        <?= Html::passwordInput('password', '', [
            'id' => 'password', 'required' => true, 'autocomplete' => 'current-password',
        ]) ?>
        <?= Html::submitButton('Entrar') ?>
    <?= Html::endForm() ?>
    <p>Não tem conta? <?= Html::a('Cadastre-se', ['/auth/register']) ?></p>
</article>
