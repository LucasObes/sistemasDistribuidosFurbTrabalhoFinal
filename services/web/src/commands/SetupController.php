<?php

declare(strict_types=1);

namespace app\commands;

use Throwable;
use Yii;
use yii\console\Controller;
use yii\db\Connection;
use yii\helpers\FileHelper;

final class SetupController extends Controller
{
    public function __construct($id, $module, private Connection $db, $config = [])
    {
        parent::__construct($id, $module, $config);
    }

    public function actionInit(): int
    {
        $runtime = Yii::getAlias('@runtime');
        FileHelper::createDirectory($runtime . '/sessions');
        $keyFile = $runtime . '/cookie-validation-key';

        if (!is_file($keyFile)) {
            file_put_contents($keyFile, bin2hex(random_bytes(32)), LOCK_EX);
            chmod($keyFile, 0600);
        }

        for ($attempt = 1; $attempt <= 30; $attempt++) {
            try {
                $this->db->open();
                break;
            } catch (Throwable $exception) {
                $this->stderr("Accounts database not ready, attempt {$attempt}: {$exception->getMessage()}\n");

                if ($attempt === 30) {
                    return self::EXIT_CODE_ERROR;
                }

                sleep(2);
            }
        }

        $this->db->createCommand(<<<SQL
            CREATE TABLE IF NOT EXISTS users (
                id BIGSERIAL PRIMARY KEY,
                username TEXT NOT NULL UNIQUE,
                password_hash TEXT NOT NULL,
                is_reviewer BOOLEAN NOT NULL DEFAULT false,
                created_at TIMESTAMPTZ NOT NULL DEFAULT now()
            )
            SQL)->execute();
        $this->db->createCommand(<<<SQL
            INSERT INTO users (username, password_hash, is_reviewer)
            VALUES ('admin', :hash, true) ON CONFLICT (username) DO NOTHING
            SQL, [':hash' => Yii::$app->security->generatePasswordHash('admin')])->execute();
        $this->stdout("Accounts schema ready\n");

        return self::EXIT_CODE_NORMAL;
    }
}
