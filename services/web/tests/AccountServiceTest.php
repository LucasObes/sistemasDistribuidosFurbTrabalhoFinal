<?php

declare(strict_types=1);

namespace tests;

use app\models\User;
use app\services\AccountService;
use Yii;

final class AccountServiceTest extends WebTestCase
{
    public function testExistingHashesAndDuplicateRegistration(): void
    {
        $service = Yii::$container->get(AccountService::class);
        $user = $service->register('alice', 'secret');
        self::assertNotNull($user);
        self::assertNotSame('secret', $user->passwordHash);
        self::assertSame($user->id, $service->authenticate('alice', 'secret')->id);
        self::assertNull($service->authenticate('alice', 'wrong'));
        self::assertNull($service->register('alice', 'another-password'));
        self::assertSame($user->id, User::findIdentity($user->id)->id);
    }

    public function testPostgresBooleanValuesAreNotTreatedAsTruthyStrings(): void
    {
        $row = ['id' => 1, 'username' => 'alice', 'password_hash' => 'hash', 'is_reviewer' => 'f'];
        self::assertFalse(User::fromRow($row)->isReviewer);
        $row['is_reviewer'] = 't';
        self::assertTrue(User::fromRow($row)->isReviewer);
    }
}
