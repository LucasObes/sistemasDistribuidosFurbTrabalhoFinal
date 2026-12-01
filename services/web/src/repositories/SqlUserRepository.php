<?php

declare(strict_types=1);

namespace app\repositories;

use app\models\User;
use yii\db\Connection;
use yii\db\IntegrityException;
use yii\db\Query;

final class SqlUserRepository implements UserRepositoryInterface
{
    public function __construct(private Connection $db)
    {
    }

    public function findById(int $id): ?User
    {
        return $this->find(['id' => $id]);
    }

    public function findByUsername(string $username): ?User
    {
        return $this->find(['username' => $username]);
    }

    public function create(string $username, string $passwordHash): ?User
    {
        try {
            $this->db->createCommand()->insert('users', [
                'username' => $username,
                'password_hash' => $passwordHash,
            ])->execute();
        } catch (IntegrityException $exception) {
            if ($this->findByUsername($username) !== null) {
                return null;
            }

            throw $exception;
        }

        return $this->findByUsername($username);
    }

    public function listUsers(): array
    {
        return (new Query())->select(['id', 'username'])->from('users')->orderBy('username')->all($this->db);
    }

    private function find(array $condition): ?User
    {
        $row = (new Query())->from('users')->where($condition)->one($this->db);

        return $row === false ? null : User::fromRow($row);
    }
}
