<?php

use yii\helpers\Html;

$this->title = 'Cadastro';
?>
<article class="auth-card">
    <h2>Criar conta</h2>
    <?= Html::errorSummary($model, ['class' => 'form-errors', 'header' => '', 'role' => 'alert']) ?>
    <?= Html::beginForm('', 'post') ?>
        <?= Html::label('Usuário', 'username') ?>
        <?= Html::textInput('username', $model->username, [
            'id' => 'username', 'required' => true, 'autofocus' => true, 'autocomplete' => 'username',
            'minlength' => 3, 'maxlength' => 30,
        ]) ?>
        <?= Html::label('Senha', 'password') ?>
        <?= Html::passwordInput('password', '', [
            'id' => 'password', 'required' => true, 'minlength' => 4, 'autocomplete' => 'new-password',
        ]) ?>
        <small>Não há recuperação de senha, guarde-a bem.</small>
        <?= Html::submitButton('Cadastrar') ?>
    <?= Html::endForm() ?>
    <p>Já tem conta? <?= Html::a('Entrar', ['/auth/login']) ?></p>
</article>
