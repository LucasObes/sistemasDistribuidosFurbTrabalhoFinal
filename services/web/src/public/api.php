<?php
// Endpoints JSON usados pelo JavaScript das páginas (polling).
require __DIR__ . '/../lib/bootstrap.php';
require __DIR__ . '/../lib/layout.php';

header('Content-Type: application/json');
$user = current_user();
if (!$user) {
    http_response_code(401);
    exit(json_encode(['error' => 'não autenticado']));
}

switch ($_GET['action'] ?? '') {
    case 'my-videos':
        [$status, $videos] = call_service('video', 'GET', '/videos?ownerId=' . $user['id']);
        [, $quota] = call_service('quota', 'GET', '/quotas/' . $user['id'], timeout: 2);
        if ($status !== 200) {
            $html = '<tr><td colspan="4">Serviço de vídeo indisponível no momento.</td></tr>';
        } elseif (!$videos) {
            $html = '<tr><td colspan="4">Nenhum vídeo ainda.</td></tr>';
        } else {
            $html = '';
            foreach ($videos as $v) {
                $link = $v['status'] === 'PUBLISHED'
                    ? '<a href="/stream?id=' . e($v['id']) . '">Assistir</a>' : '';
                $html .= '<tr><td>' . e($v['title']) . '</td><td>' . status_badge($v) . '</td><td>'
                    . e(date('d/m H:i:s', strtotime($v['createdAt']))) . "</td><td>$link</td></tr>";
            }
        }
        echo json_encode([
            'html' => $html,
            'quota' => $quota ? "{$quota['used']} / {$quota['limit']}" : null,
        ]);
        break;

    case 'my-imports':
        [$status, $imports] = call_service('importer', 'GET', '/imports?ownerId=' . $user['id'], timeout: 2);
        if ($status !== 200) {
            $html = '<tr><td colspan="4">Serviço de importação indisponível no momento.</td></tr>';
        } elseif (!$imports) {
            $html = '<tr><td colspan="4">Nenhuma importação ainda.</td></tr>';
        } else {
            $html = '';
            foreach ($imports as $i) {
                $badge = match ($i['status']) {
                    'QUEUED' => '<span class="badge">Na fila</span>',
                    'DOWNLOADING' => '<span class="badge">Baixando ' . round($i['progress']) . '%</span>',
                    'UPLOADING' => '<span class="badge">Enviando para a plataforma</span>',
                    'DONE' => '<span class="badge ok">Importado</span> <small><a href="/home">ver em Meus vídeos</a></small>',
                    'FAILED' => '<span class="badge bad">Falhou</span> <small>' . e($i['error']) . '</small>',
                    default => e($i['status']),
                };
                $html .= '<tr><td><a href="' . e($i['url']) . '" target="_blank" rel="noopener">' . e($i['url']) . '</a></td><td>'
                    . e($i['title'] ?? '—') . "</td><td>$badge</td><td>"
                    . e(date('d/m H:i:s', strtotime($i['createdAt']))) . '</td></tr>';
            }
        }
        echo json_encode(['html' => $html]);
        break;

    default:
        http_response_code(404);
        echo json_encode(['error' => 'ação desconhecida']);
}
