(function () {
    'use strict';

    const services = ['web', 'video', 'quota', 'notification', 'importer', 'scanner'];
    const colors = ['#8d6cc2', '#4475cf', '#b78316', '#ce6488', '#688896', '#008575'];
    const element = (id) => document.getElementById(id);
    const number = (value, digits = 0) => Number(value || 0).toLocaleString('pt-BR', { maximumFractionDigits: digits });

    const bytes = (value) => value < 1048576 ? number(value / 1024, 1) + ' KiB' : number(value / 1048576, 1) + ' MiB';
    let latest = null;
    let actionError = '';

    function message(text) {
        element('error').textContent = text;
        element('error').hidden = !text;
    }

    function cell(row, value) {
        const td = document.createElement('td');
        td.textContent = value;
        row.appendChild(td);
    }

    function tableRows(id, rows) {
        const fragment = document.createDocumentFragment();

        rows.forEach((values) => {
            const row = document.createElement('tr');
            values.forEach((value) => cell(row, value));
            fragment.appendChild(row);
        });

        element(id).replaceChildren(fragment);
    }

    function profile() {
        return Object.fromEntries([...new FormData(element('profile')).entries()].map(([key, value]) => [key, Number(value)]));
    }

    function estimate() {
        const config = profile();
        let count = 0;
        let seconds = 0;

        if (config.step > 0 && config.startRate > 0 && config.maxRate <= 20) {
            for (let rate = config.startRate; rate <= config.maxRate; rate += config.step) {
                count += rate * config.stageSeconds;
                seconds += config.stageSeconds;
            }
        }

        element('estimate').textContent = `${number(count)} uploads planejados em ${number(seconds)} s, seguidos de acompanhamento do processamento e da redução de escala. Limites: 1.500 uploads e 600 s de envio.`;
    }

    function chart(id, history, series) {
        const canvas = element(id);
        const width = canvas.clientWidth;
        const height = canvas.clientHeight;
        const ratio = window.devicePixelRatio || 1;
        canvas.width = width * ratio;
        canvas.height = height * ratio;
        const ctx = canvas.getContext('2d');
        ctx.scale(ratio, ratio);
        const left = 38, right = width - 12, top = 12, bottom = height - 26;
        const start = history.length ? Date.parse(history[0].time) : Date.now();
        const end = history.length ? Math.max(start + 1000, Date.parse(history[history.length - 1].time)) : start + 1000;
        let max = 1;

        series.forEach((line) => history.forEach((sample) => {
            const value = line.value(sample);

            if (Number.isFinite(value)) {
                max = Math.max(max, value);
            }
        }));

        max = Math.ceil(max * 1.15);
        ctx.font = '10px system-ui';
        ctx.lineWidth = 1;

        for (let i = 0; i <= 4; i++) {
            const y = bottom - (bottom - top) * i / 4;
            ctx.strokeStyle = '#e7eef2';
            ctx.beginPath();
            ctx.moveTo(left, y);
            ctx.lineTo(right, y);
            ctx.stroke();
            ctx.fillStyle = '#687c8b';
            ctx.fillText(number(max * i / 4, 1), 1, y + 3);
        }

        series.forEach((line) => {
            ctx.strokeStyle = line.color;
            ctx.lineWidth = 2;
            ctx.beginPath();
            let connected = false;

            history.forEach((sample) => {
                const value = line.value(sample);

                if (!Number.isFinite(value)) {
                    connected = false;
                    return;
                }

                const x = left + (right - left) * (Date.parse(sample.time) - start) / (end - start);
                const y = bottom - (bottom - top) * value / max;

                if (connected) {
                    ctx.lineTo(x, y);
                } else {
                    ctx.moveTo(x, y);
                }

                connected = true;
            });

            ctx.stroke();
        });

        ctx.fillStyle = '#687c8b';
        ctx.fillText(new Date(start).toLocaleTimeString('pt-BR'), left, height - 6);
        ctx.textAlign = 'right';
        ctx.fillText(new Date(end).toLocaleTimeString('pt-BR'), right, height - 6);
    }

    function renderCharts(state) {
        const history = state.history || [];
        const scanner = (sample) => (sample.services || []).find((service) => service.name === 'scanner');
        chart('rates-chart', history, [
            { color: '#008575', value: (sample) => sample.targetRate },
            { color: '#4475cf', value: (sample) => sample.actualRate },
            { color: '#b78316', value: (sample) => sample.acceptedRate }
        ]);
        chart('queue-chart', history, [
            { color: '#008575', value: (sample) => sample.queueValid ? sample.queue.waiting : null },
            { color: '#b78316', value: (sample) => sample.queueValid ? sample.queue.inFlight : null }
        ]);
        chart('tasks-chart', history, [
            { color: '#008575', value: (sample) => scanner(sample)?.running },
            { color: '#4475cf', value: (sample) => scanner(sample)?.desired }
        ]);
        chart('resources-chart', history, services.map((service, i) => ({
            color: colors[i],
            value: (sample) => {
                const resource = sample.resources[service];
                return resource ? (element('resource').value === 'cpu' ? resource.cpu : resource.memory / 1048576) : null;
            }
        })));
    }

    function render(state) {
        latest = state;
        const run = state.run || {};

        const sample = state.sample;
        const resources = sample.resources || {};

        const scanner = (sample.services || []).find((service) => service.name === 'scanner');
        element('phase').textContent = run.phase || 'Em espera';
        element('sent').textContent = number(run.sent);
        element('accepted').textContent = number(run.accepted);
        element('processed').textContent = number(run.processed);
        element('pending').textContent = `${number(run.pending)} aguardando resultado`;
        element('failures').textContent = number((run.failed || 0) + (run.businessFailed || 0));
        element('failure-detail').textContent = `HTTP ${number(run.failed)} · processamento ${number(run.businessFailed)}`;
        element('skipped').textContent = `${number(run.skipped)} não enviados por limite`;
        element('tasks').textContent = scanner ? number(scanner.running) : '—';
        element('desired').textContent = scanner ? `desejadas ${number(scanner.desired)} · pendentes ${number(scanner.pending)}` : 'ECS indisponível';
        element('queue').textContent = sample.queueValid ? number(sample.queue.waiting) : '—';
        element('inflight').textContent = sample.queueValid ? `em processamento ${number(sample.queue.inFlight)}` : 'SQS indisponível';
        element('dlq').textContent = `DLQ ${number(sample.queue.dlq)}`;
        element('http-latency').textContent = `HTTP p95 ${number(run.httpP95)} ms`;
        element('pipeline-latency').textContent = `Fluxo p95 ${number(run.pipelineP95 / 1000, 1)} s`;
        const active = ['enviando', 'processando'].includes(run.phase);
        element('start').disabled = active || run.pending > 0 || !sample.queueValid || (state.errors || []).length > 0;
        element('stop').disabled = run.phase !== 'enviando';
        const age = (Date.now() - Date.parse(sample.time)) / 1000;
        element('connection').textContent = age < 20 ? '● Ao vivo' : '● Coleta atrasada';
        element('updated').textContent = 'Coleta: ' + new Date(sample.time).toLocaleTimeString('pt-BR');
        message([actionError, ...(state.errors || []), run.lastError ? 'Último erro do teste: ' + run.lastError : ''].filter(Boolean).join('\n'));
        tableRows('services', services.map((name) => {
            const service = (sample.services || []).find((entry) => entry.name === name);
            const resource = resources[name];
            return [name, service ? `${service.running} / ${service.desired}` : '—', resource ? number(resource.cpu, 1) + '%' : '—', resource ? bytes(resource.memory) : '—', service ? (service.running === service.desired ? 'Estável' : 'Escalonando') : 'Indisponível'];
        }));

        tableRows('containers', (state.containers || []).map((container) => [container.name, container.error ? '—' : number(container.cpu, 1) + '%', container.error ? container.error : bytes(container.memory), `${bytes(container.networkRX)} / ${bytes(container.networkTX)}`]));
        const events = document.createDocumentFragment();

        (state.events || []).slice().reverse().forEach((event) => {
            const li = document.createElement('li');
            const time = document.createElement('time');
            time.textContent = new Date(event.time).toLocaleTimeString('pt-BR');
            li.append(time, document.createTextNode(event.message));
            events.append(li);
        });

        element('events').replaceChildren(events);
        renderCharts(state);
    }

    async function action(path, body) {
        try {
            const response = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Loadtest-Request': '1' }, body: JSON.stringify(body) });

            const result = await response.json();

            if (!response.ok) {
                throw new Error(result.error || 'Falha na operação');
            }

            actionError = '';
        } catch (error) {
            actionError = error.message;
            message(actionError);
        }
    }

    async function refresh() {
        try {
            const response = await fetch('/api/state');

            if (!response.ok) {
                throw new Error('Não foi possível consultar o painel');
            }

            render(await response.json());
        } catch (error) {
            element('connection').textContent = '● Sem conexão';
            message(error.message);
        }

        window.setTimeout(refresh, 2000);
    }

    element('profile').addEventListener('submit', async (event) => {
        event.preventDefault();
        element('start').disabled = true;
        await action('/api/start', profile());
    });

    element('stop').addEventListener('click', () => action('/api/stop', {}));

    element('profile').addEventListener('input', estimate);
    element('resource').addEventListener('change', () => latest && renderCharts(latest));
    window.addEventListener('resize', () => latest && renderCharts(latest));
    services.forEach((service, i) => {
        const span = document.createElement('span');
        span.textContent = service;
        span.style.color = colors[i];
        element('resource-legend').append(span);
    });

    estimate();
    refresh();
}());
