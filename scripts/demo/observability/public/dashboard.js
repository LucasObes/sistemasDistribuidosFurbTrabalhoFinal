(function () {
    'use strict';

    var last = null;
    var paused = false;
    var byId = function (id) { return document.getElementById(id); };

    var escape = function (value) {
        return String(value === null || value === undefined ? '—' : value).replace(/[&<>"']/g, function (char) {
            return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char];
        });
    };

    function table(headers, rows) {
        return '<div class="scroll"><table><thead><tr>' + headers.map(function (h) { return '<th>' + escape(h) + '</th>'; }).join('')
            + '</tr></thead><tbody>' + rows.map(function (r) {
                return '<tr>' + r.map(function (cell) { return '<td>' + escape(cell) + '</td>'; }).join('') + '</tr>';
            }).join('') + '</tbody></table></div>';
    }

    function group(name) {
        return last.groups[name] || {};
    }

    function data(name, fallback) {
        return group(name).data || fallback;
    }

    function stamp(name) {
        var current = group(name);

        if (current.error) {
            return '<p class="stale">Leitura indisponível. ' + (current.at ? 'Último sucesso: ' + escape(new Date(current.at).toLocaleTimeString()) + '. ' : '') + escape(current.error) + '</p>';
        }

        return current.at ? '' : '<p class="muted">Aguardando coleta…</p>';
    }

    function renderEvents() {
        var search = byId('filter').value.toLowerCase().trim();
        var problems = byId('problems').checked;
        var events = last.events.filter(function (e) {
            return (!problems || e.level === 'warning' || e.level === 'error')
                && (!search || JSON.stringify(e).toLowerCase().includes(search));
        });
        byId('events').innerHTML = events.map(function (e) {
            return '<div class="event"><time>' + escape(new Date(e.at).toLocaleTimeString()) + '</time><span class="' + escape(e.level) + '">'
                + escape(e.source) + '</span><p>' + escape(e.message) + (e.videoId ? '<br><code>' + escape(e.videoId) + '</code>' : '') + '</p></div>';
        }).join('') || '<p class="muted">Nenhum evento corresponde ao filtro. Execute um roteiro em outro terminal.</p>';
        var videos = data('videos', { recent: [] }).recent.filter(function (v) {
            return !search || JSON.stringify(v).toLowerCase().includes(search);
        });
        byId('videos').innerHTML = stamp('videos') + table(['Vídeo / ID', 'Título', 'Usuário', 'Estado', 'Motivo', 'Atualização'], videos.map(function (v) {
            return [v.id, v.title, v.owner_id, v.status, v.reason, new Date(v.updated_at).toLocaleTimeString()];
        }));
    }

    function renderChart() {
        var samples = last.samples;
        var keys = ['ready', 'active', 'dlq'];
        var colors = ['#78b4ff', '#f1c576', '#ff8b96'];
        var max = Math.max(1, ...samples.flatMap(function (s) { return keys.map(function (k) { return s[k] || 0; }); }));
        var paths = keys.map(function (key, i) {
            var path = '';
            var gap = true;
            samples.forEach(function (sample, index) {
                if (sample[key] === null) {
                    gap = true;
                    return;
                }

                path += (gap ? ' M ' : ' L ') + (index * 600 / Math.max(1, samples.length - 1)) + ' ' + (90 - sample[key] / max * 80);
                gap = false;
            });
            return '<path fill="none" stroke="' + colors[i] + '" stroke-width="2" d="' + path + '" />';
        }).join('');
        byId('chart').innerHTML = '<svg viewBox="0 0 600 100" role="img" aria-label="Histórico amostral das filas"><text x="0" y="10" fill="#a3b2c9" font-size="10">máximo ' + max + '</text>' + paths + '</svg>';
    }

    function render() {
        var health = data('health', []);
        var containers = data('containers', []);
        var queues = data('queues', []);
        var messaging = data('messaging', []);
        var stale = Object.keys(last.groups).filter(function (key) { return group(key).error; });
        var pending = messaging.some(function (m) { return m.error; }) ? 'parcial' : messaging.reduce(function (n, m) { return n + m.pending; }, 0);
        var metrics = [['APIs saudáveis', group('health').error ? 'sem leitura' : group('health').at ? health.filter(function (h) { return h.ok; }).length + '/5' : '—'],
            ['Scanners ativos', group('containers').error ? 'sem leitura' : !group('containers').at ? '—' : containers.filter(function (c) { return c.service === 'scanner' && c.running && !c.paused; }).length],
            ['Mensagens prontas', group('queues').error ? 'sem leitura' : !group('queues').at ? '—' : queues.reduce(function (n, q) { return n + q.ready; }, 0)],
            ['Mensagens na DLQ', group('queues').error ? 'sem leitura' : !group('queues').at ? '—' : queues.reduce(function (n, q) { return n + q.dlq; }, 0)],
            ['Outbox pendente', group('messaging').error ? 'sem leitura' : !group('messaging').at ? '—' : pending]];
        byId('metrics').innerHTML = metrics.map(function (m) { return '<div class="metric"><span>' + escape(m[0]) + '</span><strong>' + escape(m[1]) + '</strong></div>'; }).join('');
        byId('connection').textContent = stale.length ? 'Leitura parcial · ' + stale.length + ' fonte(s) indisponível(is)' : '● Monitorando';
        byId('updated').textContent = 'Última consulta: ' + new Date(last.at).toLocaleTimeString();
        byId('mode').textContent = last.mode + ' · coleta alvo ' + last.interval + 's · cada fonte tem seu próprio horário';
        byId('services').innerHTML = ['web', 'video', 'scanner', 'quota', 'notification', 'importer'].map(function (service) {
            var h = health.find(function (row) { return row.service === service; });
            var rows = containers.filter(function (row) { return row.service === service; });
            var ecs = data('ecs', []).find(function (row) { return row.service === service; });
            var bad = rows.some(function (r) { return r.paused || !r.running; });
            var known = service === 'scanner' ? rows.length > 0 : Boolean(h);
            var ok = service === 'scanner' ? rows.some(function (r) { return r.running && !r.paused && r.health === 'healthy'; }) : h && h.ok;
            var state = !known ? 'aguardando' : bad ? 'alteração detectada' : ok ? 'saudável' : 'indisponível';
            return '<article class="service"><h3>' + service + '<span class="badge ' + (!known ? 'muted' : bad ? 'warning' : ok ? 'ok' : 'error') + '">' + state + '</span></h3>'
                + (h ? '<p>HTTP: ' + (h.ok ? '200 · ' + h.ms + ' ms' : escape(h.error)) + '</p>' : '<p>Saúde via Docker</p>')
                + (ecs ? '<p>ECS: ' + ecs.running + ' executando / ' + ecs.desired + ' desejada(s) · ' + ecs.pending + ' pendente(s)</p>' : '')
                + rows.map(function (r) {
                    return '<p><code>' + escape(r.id) + '</code> · ' + escape(r.paused ? 'PAUSADO' : r.health) + '</p><small>'
                        + escape(Object.entries(r.options).map(function (item) { return item.join('='); }).join(' · ')) + '</small>';
                }).join('') + '</article>';
        }).join('');
        var infrastructure = containers.filter(function (r) { return ['ministack', 'postgres', 'rabbitmq', 'autoscaler'].includes(r.service); });
        byId('services').insertAdjacentHTML('beforeend', stamp('health') + stamp('containers') + stamp('ecs') + '<div class="infrastructure">'
            + infrastructure.map(function (r) { return '<p><strong>' + escape(r.service) + '</strong> · ' + escape(r.paused ? 'PAUSADO' : r.health) + ' · rede: ' + escape(r.networks.join(', ') || 'SEM REDE') + '</p>'; }).join('') + '</div>');
        byId('queues').innerHTML = stamp('queues') + table(['Fila', 'Prontas', 'Em processo', 'DLQ'], queues.map(function (q) { return [q.name, q.ready, q.active, q.dlq]; }));
        byId('messaging').innerHTML = stamp('messaging') + table(['Banco', 'Outbox pendente', 'Inbox total'], messaging.map(function (m) { return [m.database, m.error || m.pending, m.error ? 'sem leitura' : m.inbox]; }));
        var storage = data('storage', {});
        byId('storage').innerHTML = stamp('storage') + '<div class="storage">' + (storage.mode ? escape(storage.mode) : ['staging', 'videos'].map(function (b) {
            return '<p><strong>' + b + '</strong><br>' + (storage[b] ? storage[b].count + (storage[b].limited ? '+' : '') + ' objeto(s) · ' + Math.round(storage[b].bytes / 1024) + ' KiB' : 'aguardando');
        }).join('')) + '</div>';
        var effects = data('effects', {});
        var notifications = Array.isArray(effects.notification) ? effects.notification : [];
        var quotaDetails = byId('effects').querySelector('details');
        var quotaOpen = quotaDetails && quotaDetails.open;
        byId('effects').innerHTML = stamp('effects') + '<h3>Notificações recentes</h3>' + notifications.slice(0, 4).map(function (n) {
            return '<p><small>Usuário ' + n.user_id + '</small><br>' + escape(n.message) + '</p>';
        }).join('') + (effects.notification && effects.notification.error ? '<p class="stale">' + escape(effects.notification.error) + '</p>' : '')
            + '<details' + (quotaOpen ? ' open' : '') + '><summary>Cotas dos autores dos últimos 20 vídeos</summary>'
            + (Array.isArray(effects.quota) ? table(['Usuário', 'Usada', 'Limite'], effects.quota.map(function (q) { return [q.user_id, q.used, q.quota_limit]; })) : escape(effects.quota && effects.quota.error)) + '</details>';
        byId('cpu').innerHTML = stamp('cpu') + table(['Contêiner', 'CPU', 'Memória', 'Rede', 'I/O disco'], data('cpu', []).map(function (c) { return [c.Name, c.CPUPerc, c.MemUsage, c.NetIO, c.BlockIO]; }));
        renderChart();
        renderEvents();
    }

    async function poll() {
        if (!paused) {
            try {
                var response = await fetch('/api/snapshot', { cache: 'no-store' });

                if (!response.ok) {
                    throw new Error('HTTP ' + response.status);
                }

                last = await response.json();
                render();
            } catch (error) {
                byId('connection').textContent = 'Monitor desconectado';
                byId('updated').textContent = 'Dados exibidos não estão sendo atualizados: ' + error.message;
            }
        }

        window.setTimeout(poll, 2000);
    }

    byId('pause').addEventListener('click', function () {
        paused = !paused;
        this.textContent = paused ? 'Retomar exibição' : 'Pausar exibição';

        if (paused) {
            byId('connection').textContent = 'Exibição pausada · coleta continua';
        }
    });
    ['filter', 'problems'].forEach(function (id) {
        byId(id).addEventListener('input', function () {
            if (last) {
                renderEvents();
            }
        });
    });
    var scenarios = [
        ['F1 · Compensação', 'SCANNER_FAIL_RATE=1 → SCANNING → REJECTED / SCAN_ERROR; cota devolvida, objeto removido e notificação.'],
        ['F2 · Consumidor morto', 'Contêiner para, outra réplica assume a mensagem e o vídeo chega a IN_REVIEW uma vez.'],
        ['F3 · Duplicatas', 'Logs duplicate / ignored; uma notificação e um registro inbox para o mesmo messageId.'],
        ['F4 · Veneno', 'Tentativas e erros nos logs; aumento de DLQ; mensagem válida continua processando.'],
        ['F5 · Concorrência', 'Pico nas filas e no consumo; cota no limite, demais vídeos em REJECTED_QUOTA.'],
        ['F6 · Broker fora', 'Erros de publicação e outbox pendente; após reconexão, drenagem e compensação. S3 também é afetado no MiniStack.'],
        ['F7 · Resposta tardia', 'Scanner PAUSADO, timeout e rejeição; depois, log de resultado tardio descartado.'],
        ['F8 · Escala horizontal', 'ECS desiredCount muda; réplicas dividem scans. O roteiro faz escala manual, não comprova autoscaling sozinho.']
    ];
    byId('scenarios').innerHTML = scenarios.map(function (s) { return '<p class="scenario"><strong>' + s[0] + '</strong><br>' + s[1] + '</p>'; }).join('');
    poll();
}());
