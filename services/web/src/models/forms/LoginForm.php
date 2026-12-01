<?php

declare(strict_types=1);

namespace app\models\forms;

use yii\base\Model;

class LoginForm extends Model
{
    public $username = '';
    public $password = '';

    public function rules(): array
    {
        return [
            ['username', 'trim'],
            [['username', 'password'], 'required'],
            [['username', 'password'], 'string'],
        ];
    }

    public function attributeLabels(): array
    {
        return ['username' => 'Usuário', 'password' => 'Senha'];
    }
}
