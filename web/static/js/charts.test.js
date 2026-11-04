const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

test('chart scale settings persist and zoom, pan, and measure stay usable', () => {
    const listeners = new Map();
    const labels = [];
    const stored = new Map();
    const now = Date.now();
    stored.set('timeBankGuestData_v1', JSON.stringify({ timeBank: 7200, mode: 'idle' }));
    stored.set('timeBankGuestHistory_v1', JSON.stringify([
        { t: now - 3600000, b: 3600, m: 'working' },
        { t: now, b: 7200, m: 'idle' },
    ]));

    function element(id) {
        return {
            id, style: {}, hidden: false, textContent: '', value: '', attributes: new Map(),
            classList: { add() {}, remove() {} },
            addEventListener(type, handler) { listeners.set(`${id}:${type}`, handler); },
            setAttribute(name, value) { this.attributes.set(name, value); },
            getAttribute(name) { return this.attributes.get(name); },
        };
    }

    const ids = ['balanceChart', 'chartTooltip', 'selectionChange', 'currentBalance',
        'chartStatus', 'chartStatusLabel', 'viewChange', 'chartUnit', 'chartStyle', 'measureButton',
        'resetViewButton', 'chartSummary'];
    const elements = Object.fromEntries(ids.map(id => [id, element(id)]));
    const canvas = elements.balanceChart;
    canvas.clientWidth = 800;
    canvas.getBoundingClientRect = () => ({ left: 0, top: 0, width: 800, height: 420 });
    canvas.getContext = () => new Proxy({ fillText(value) { labels.push(value); } }, {
        get(target, key) { return key in target ? target[key] : () => {}; },
    });
    const ranges = ['quarterHour', 'hour', 'sixHours', 'day', 'week', 'month', 'year', 'all']
        .map(range => Object.assign(element(range), { dataset: { range } }));
    const document = {
        visibilityState: 'visible', documentElement: {},
        getElementById: id => elements[id],
        querySelectorAll: () => ranges,
        addEventListener(type, handler) { listeners.set(`document:${type}`, handler); },
    };
    const window = {
        devicePixelRatio: 1,
        addEventListener(type, handler) { listeners.set(`window:${type}`, handler); },
    };
    const context = {
        document, window, Date, Intl, Math,
        localStorage: {
            getItem: key => stored.get(key) ?? null,
            setItem: (key, value) => stored.set(key, value),
        },
        getComputedStyle: () => ({ getPropertyValue: () => '#aaaaaa' }),
        setInterval: () => 1,
        clearInterval() {},
    };
    const source = fs.readFileSync(path.join(__dirname, 'charts.js'), 'utf8');
    vm.runInNewContext(source, context);

    assert.equal(elements.chartUnit.value, 'auto');
    assert.ok(labels.some(label => /^[-\d,.]+h$/.test(label)), 'auto scale uses hours for this balance');
    labels.length = 0;
    elements.chartUnit.value = 'minutes';
    listeners.get('chartUnit:change')();
    assert.equal(JSON.parse(stored.get('timeBankChartSettings_v1')).unit, 'minutes');
    assert.ok(labels.some(label => /^[-\d,.]+m$/.test(label)), 'axis switches to minutes');

    elements.chartStyle.value = 'area';
    listeners.get('chartStyle:change')();
    assert.equal(JSON.parse(stored.get('timeBankChartSettings_v1')).style, 'area');
    listeners.get('quarterHour:click')();
    listeners.get('balanceChart:pointerdown')({ clientX: 400, clientY: 200, pointerId: 1,
        preventDefault() {} });
    listeners.get('balanceChart:pointermove')({ clientX: 480, clientY: 200, pointerId: 1 });
    listeners.get('balanceChart:pointerup')({ clientX: 480, clientY: 200, pointerId: 1 });

    let prevented = false;
    listeners.get('balanceChart:wheel')({ clientX: 400, deltaY: -1, ctrlKey: false,
        preventDefault() { prevented = true; } });
    assert.equal(prevented, true);
    listeners.get('measureButton:click')();
    assert.equal(elements.measureButton.getAttribute('aria-pressed'), 'true');
    listeners.get('resetViewButton:click')();
    assert.match(elements.chartSummary.textContent, /Scale minutes/);
});
