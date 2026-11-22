<?php

declare(strict_types=1);

namespace app\models;

use app\repositories\UserRepositoryInterface;
use Yii;
use yii\web\IdentityInterface;

final class User implements IdentityInterface
{
    public function __construct(
        public readonly int $id,
        public readonly string $username,
        public readonly string $passwordHash,
        public readonly bool $isReviewer
    ) {
    }

    public static function fromRow(array $row): self
    {
        return new self(
            (int) $row['id'],
            $row['username'],
            $row['password_hash'],
            in_array($row['is_reviewer'], [true, 1, '1', 't'], true)
        );
    }

    public static function findIdentity($id): ?self
    {
        // Ponto de integração estático exigido pelo contrato de identidade do Yii.
        return Yii::$container->get(UserRepositoryInterface::class)->findById((int) $id);
    }

    public static function findIdentityByAccessToken($token, $type = null): ?self
    {
        return null;
    }

    public function getId(): int
    {
        return $this->id;
    }

    public function getAuthKey(): string
    {
        return hash('sha256', $this->passwordHash);
    }

    public function validateAuthKey($authKey): bool
    {
        return is_string($authKey) && hash_equals($this->getAuthKey(), $authKey);
    }

    public function headers(): array
    {
        return ['X-User-Id: ' . $this->id, 'X-User-Name: ' . $this->username];
    }
}
