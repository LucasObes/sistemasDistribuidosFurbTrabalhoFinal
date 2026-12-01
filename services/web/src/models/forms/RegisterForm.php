<?php

declare(strict_types=1);

namespace app\models\forms;

final class RegisterForm extends LoginForm
{
    public function rules(): array
    {
        return array_merge(parent::rules(), [
            ['username', 'match', 'pattern' => '/^[a-zA-Z0-9_.-]{3,30}$/',
                'message' => 'Usuário deve ter 3 a 30 caracteres (letras, números, _ . -).'],
            ['password', 'string', 'min' => 4],
        ]);
    }
}
