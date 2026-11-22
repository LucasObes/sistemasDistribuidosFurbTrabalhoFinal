<?php

declare(strict_types=1);

namespace app\repositories;

use app\models\User;

interface UserRepositoryInterface
{
    public function findById(int $id): ?User;

    public function findByUsername(string $username): ?User;

    public function create(string $username, string $passwordHash): ?User;

    public function listUsers(): array;
}
