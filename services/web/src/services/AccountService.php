<?php

declare(strict_types=1);

namespace app\services;

use app\models\User;
use app\repositories\UserRepositoryInterface;
use yii\base\Security;

final class AccountService
{
    public function __construct(private UserRepositoryInterface $users, private Security $security)
    {
    }

    public function authenticate(string $username, string $password): ?User
    {
        $user = $this->users->findByUsername($username);

        return $user !== null && $this->security->validatePassword($password, $user->passwordHash) ? $user : null;
    }

    public function register(string $username, string $password): ?User
    {
        return $this->users->create($username, $this->security->generatePasswordHash($password));
    }
}
