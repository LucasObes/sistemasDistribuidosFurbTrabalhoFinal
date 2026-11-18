<?php
// Healthcheck do container web: verifica o banco de contas.
require __DIR__ . '/../lib/bootstrap.php';

header('Content-Type: application/json');
try {
    db()->query('SELECT 1');
    echo json_encode(['status' => 'ok', 'service' => 'web']);
} catch (Throwable $e) {
    http_response_code(503);
    echo json_encode(['status' => 'unhealthy', 'error' => $e->getMessage()]);
}
