// Loopback browser checks. All writes and hardware-dependent operations use fixtures.
// Usage: pnpm --dir web run test:actions http://127.0.0.1:8080 [screenshot-directory]
const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
const path = require('node:path');
const nodeFixture = require('./node-fixture.cjs');
const origin = new URL(process.argv[2] || 'http://127.0.0.1:8080');
assert(['localhost', '127.0.0.1', '[::1]'].includes(origin.hostname));
const capture = process.argv[3];

function fixtures(boot) {
  const nodes = [0, 1, 2].map((i) =>
    nodeFixture({ id: 'n' + i, remark: '示例线路 ' + i, tag: 'line-' + i, port: 8400 + i, enabled: i !== 2 }),
  );
  const subscriptions = nodes.map((n, i) => ({
    id: 'sub-' + i,
    name: '示例订阅 ' + i,
    enabled: n.enabled,
    token: 'fixture-' + i,
    nodeIds: [n.id],
    cyclePolicy: n.cyclePolicy,
    quotaPerCycleGB: 20,
    usedDownGB: 0,
    usedUpGB: 0,
    ruleIds: [],
    includeIpv6Nodes: false,
  }));
  const host = {
    ...boot.host,
    hostname: 'Demo',
    publicIPv4: '192.0.2.8',
    publicIPv6: '2001:db8::1',
    ipv4IsPrivate: false,
    ipv6Available: true,
    coreRunning: true,
    coreApplyStatus: 'applied',
  };
  const settings = {
    ...boot.settings,
    language: 'zh-CN',
    adminUsername: 'admin',
    twoFactorEnabled: false,
    privateMeshEnabled: true,
    privateMeshToken: 'demo-only',
    twoFactorSecret: '',
    telegramBotToken: '',
    telegramChatId: '',
    webhookUrl: '',
    showMarketplace: true,
    ipv6Enabled: true,
    subscriptionTemplates: [],
  };
  return {
    ...boot,
    host,
    settings,
    nodes,
    subscriptions,
    logs: [],
    apiKeys: [],
    auditLogs: [],
    offers: [],
    providerOrders: [],
    webhookEvents: [],
    provisionedProxies: [
      {
        id: 'p1',
        countryCode: 'JP',
        country: 'Japan',
        city: 'Tokyo',
        outboundTag: 'example-exit',
        exitIp: '192.0.2.20',
        usedGB: 2,
        quotaGB: 100,
        status: 'active',
        expiresAt: '2030-01-01',
      },
    ],
    outbounds: [
      {
        id: 'direct',
        kind: 'direct',
        tag: 'direct',
        name: '本机直连',
        source: 'system',
        status: 'online',
        server: '',
        latencyMs: null,
      },
      {
        id: 'exit',
        source: 'custom',
        kind: 'http',
        tag: 'london',
        name: '伦敦出口',
        region: 'GB',
        server: 'example.invalid:8080',
        status: 'online',
        latencyMs: 12,
      },
    ],
    rules: [
      {
        id: 'r',
        name: '办公网站',
        tier: 'global',
        enabled: true,
        priority: 1,
        targetIds: [],
        matchType: 'domain_suffix',
        matchValues: ['example.org'],
        outboundTag: 'direct',
        hitCount: 0,
      },
    ],
    connections: [
      {
        id: 'live-1',
        nodeId: 'n0',
        entryLabel: '入口',
        network: 'TCP',
        sourceIp: '192.0.2.4',
        targetHost: 'example.org',
        outboundTag: 'direct',
        rateMbps: 0,
        durationSec: 10,
      },
    ],
    certificates: [
      {
        id: 'cert-1',
        domain: 'vpn.example.invalid',
        ca: 'ZeroSSL',
        method: 'acme-http',
        keyType: 'EC-256',
        expiresAt: '2030-01-01',
        daysRemaining: 50,
        status: 'valid',
        usedBy: [],
        autoRenew: true,
      },
    ],
    dnsUpstreams: [
      {
        id: 'dns-1',
        tag: 'demo-dns',
        address: 'https://dns.example.invalid/dns-query',
        strategy: 'prefer_ipv4',
        detour: 'direct',
        enabled: true,
      },
    ],
    hostMappings: [{ id: 'host-1', domain: 'host.example.invalid', ip: '192.0.2.50' }],
    ruleSets: [
      {
        id: 'set-1',
        tag: 'demo-set',
        format: 'binary',
        url: 'https://example.invalid/set.srs',
        ruleCount: 0,
        enabled: true,
      },
    ],
  };
}
async function check(browser, width) {
  const page = await browser.newPage({
    viewport: { width, height: width < 500 ? 760 : 860 },
    isMobile: width < 500,
    hasTouch: width < 500,
    locale: 'zh-CN',
    colorScheme: width === 390 ? 'light' : 'dark',
    acceptDownloads: false,
  });
  const errors = [],
    writes = [];
  let failConfig = true,
    loads = 0,
    socket,
    login = false;
  page.setDefaultTimeout(6000);
  page.on('pageerror', (e) => errors.push(e.message));
  await page.addInitScript(() => {
    localStorage.setItem('openmili-locale', 'zh-CN');
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: async () => {} } });
  });
  await page.routeWebSocket('**/api/v1/telemetry', (ws) => {
    socket = ws;
  });
  await page.route('**/*', async (route) => {
    const req = route.request(),
      url = new URL(req.url());
    if (url.origin !== origin.origin) return route.abort();
    if (req.method() !== 'GET') {
      if (url.pathname.endsWith('/system/uninstall')) {
        assert.deepEqual(req.postDataJSON(), { confirm: true, purgeData: false, erase: '' });
      }
      writes.push([req.method(), url.pathname]);
      return route.fulfill({
        status: url.pathname.endsWith('uninstall') ? 401 : 400,
        json: { error: '测试操作未执行' },
      });
    }
    switch (url.pathname) {
      case '/api/v1/bootstrap': {
        const response = await route.fetch();
        return route.fulfill({ response, json: fixtures(await response.json()) });
      }
      case '/api/v1/auth/status':
        return route.fulfill({
          json: {
            authenticated: !login,
            authRequired: login,
            twoFactorEnabled: login,
            webPath: '/login-ui-test',
          },
        });
      case '/api/v1/system/uninstall':
        return route.fulfill({ json: { available: true } });
      case '/api/v1/system/updates':
        return route.fulfill({
          json: {
            core: { state: 'current', current: 'test' },
            panel: { state: 'current', current: 'test' },
            checking: false,
            managed: false,
            bundledCore: false,
          },
        });
      case '/api/v1/core/config-preview':
        loads++;
        return failConfig
          ? route.fulfill({ status: 503, json: { error: 'offline' } })
          : route.fulfill({ json: { json: '{"log":{"level":"info"}}' } });
      default:
        return url.pathname.startsWith('/api/') ? route.fulfill({ json: [] }) : route.continue();
    }
  });
  const loc = (s) => page.locator(s),
    click = (s) => loc(s).first().click();
  const button = (name) => page.getByRole('button', { name, exact: true }).first();
  const go = async (route) => {
    await page.goto(new URL(route, origin).href);
    await loc('main .om-tab,main .om-routes').first().waitFor();
  };
  const close = async () => {
    await page.keyboard.press('Escape');
    await loc('dialog[open]').waitFor({ state: 'hidden' });
  };
  const guard = async (target, name) => {
    const before = writes.length;
    await target.click();
    const dialog = loc('dialog[open]');
    await dialog.waitFor();
    assert((await dialog.innerText()).includes(name));
    await close();
    assert.equal(writes.length, before, 'cancel must not trigger a write');
  };
  const shot = async (name) => {
    await page.evaluate(() => document.fonts.ready);
    const bad = await page.evaluate(() =>
      [
        ...document.querySelectorAll(
          'main, .om-toolbar, .om-card, .om-modal-body, .om-modal-footer, .om-settings-actions, .om-cert-bindings, .om-node-batch, .om-table-wrapper',
        ),
      ]
        .filter((el) => el.clientWidth && el.scrollWidth > el.clientWidth + 1)
        .map((el) => [el.className, el.scrollWidth - el.clientWidth]),
    );
    assert.deepEqual(bad, [], name + ' at ' + width);
    if (capture)
      await page.screenshot({
        path: path.join(capture, 'actions-' + name + '-' + width + '.png'),
        animations: 'disabled',
      });
  };
  try {
    await go('/');
    for (const [term, id] of [
      ['示例订阅 2', '#sub-name'],
      ['伦敦出口', '#co-name'],
      ['办公网站', '#r-name'],
      ['新增规则', '#r-match-type'],
      ['证书管理', '#panel-cert'],
      ['版本更新', '#check-updates'],
    ]) {
      await click('.om-search');
      const input = loc('dialog[open] input[type=search]');
      await input.waitFor();
      assert(await input.evaluate((el) => el === document.activeElement));
      await input.fill(term);
      await input.press('Enter');
      await loc(id).waitFor();
      if (term === '示例订阅 2') assert.equal(await page.inputValue(id), term);
      if (await loc('dialog[open]').count()) await close();
    }
    await go('/?tab=connections');
    await guard(button('断开全部'), '全部连接');
    for (const [route, form] of [
      ['/nodes', '#node-batch'],
      ['/subscriptions', '#sub-batch'],
    ]) {
      await go(route);
      const boxes = loc('main tbody input[type=checkbox]');
      await boxes.first().check();
      const pick = loc('main thead input[type=checkbox]:visible,.om-card-selection input:visible');
      assert.equal(await pick.count(), 1);
      assert(await pick.evaluate((el) => el.indeterminate));
      await pick.check();
      assert.equal(await loc('tbody input[type=checkbox]:checked').count(), 3);
      await shot(route.slice(1));
      await click('.om-batch-bar button[data-tone=primary]');
      await click(form + ' summary');
      assert.equal(await loc(form + ' li').count(), 3);
      if (form === '#node-batch') {
        await click('#node-batch-action');
        await page.getByRole('option', { name: '切换出站' }).click();
        await loc('#node-batch-exit').waitFor();
        await shot('batch');
      }
      await close();
      await click('.om-batch-bar button[data-tone=ghost]');
      await loc('.om-batch-bar').waitFor({ state: 'hidden' });
      if (route === '/nodes') {
        await click('main .om-more');
        await guard(page.getByRole('menuitem', { name: '清零流量' }), '示例线路 0');
      }
    }
    await go('/subscriptions?action=new');
    for (const value of ['', '0', '1.5', '51', '1']) {
      await page.fill('#sub-quantity', value);
      assert.equal(await loc('[form=sub-editor-form]').isEnabled(), value === '1');
    }
    await go('/outbounds?action=new');
    await page.fill('#co-name', '未保存');
    await click('#add-custom-ob-form button:has-text("导入订阅")');
    await loc('#import-source').waitFor();
    await page.keyboard.press('Escape');
    await loc('#co-name').waitFor();
    assert.equal(await page.inputValue('#co-name'), '未保存');
    await go('/outbounds?tab=paid&view=owned');
    await guard(button('续费'), 'example-exit');
    await guard(button('换 IP'), 'example-exit');
    await go('/settings?tab=network');
    await guard(button('删除 demo-dns'), 'demo-dns');
    await guard(button('删除 host.example.invalid'), 'host.example.invalid');
    await go('/settings?tab=backup');
    await guard(button('重置'), '旧令牌');
    const before = writes.length;
    await loc('input[type=file]').setInputFiles({
      name: 'demo.json',
      mimeType: 'application/json',
      buffer: Buffer.from('{}'),
    });
    await loc('dialog[open]').waitFor();
    assert((await loc('dialog[open]').innerText()).includes('demo.json'));
    await shot('restore');
    await close();
    assert.equal(writes.length, before);
    await go('/settings?tab=core');
    await loc('main [role=alert]').waitFor();
    assert(await loc('#json-copy').isDisabled());
    assert(await loc('#json-download').isDisabled());
    failConfig = false;
    await click('#json-refresh');
    await loc('#json-copy:enabled').waitFor();
    await shot('core');
    const num = loads;
    socket.send(JSON.stringify({ hits: { r: 3 }, nodeUsage: [{ id: 'n0', usedDownGB: 2 }] }));
    await guard(button('删除 demo-set'), 'demo-set');
    assert.equal(loads, num, 'traffic alone must not replace the config preview');
    await go('/settings?tab=certs');
    await shot('certs');
    await click('main .om-tab-actions button');
    await page.fill('#c-domain', 'invalid');
    await click('[form=issue-cert-form]');
    await loc('dialog[open] [role=alert]').waitFor();
    await click('.om-cert-modes button:nth-child(2)');
    assert(await loc('[form=issue-cert-form]').isDisabled());
    await close();
    await go('/settings');
    await click('main button[data-tone=danger]:visible');
    assert.equal(await loc('#uninstall-panel-form input[type=password]').count(), 0);
    assert(await loc('[form=uninstall-panel-form]').isEnabled());
    await click('#uninstall-purge');
    assert(await loc('[form=uninstall-panel-form]').isDisabled());
    await page.fill('#uninstall-erase', 'DELETE');
    assert(await loc('[form=uninstall-panel-form]').isEnabled());
    await click('#uninstall-purge');
    await click('[form=uninstall-panel-form]');
    await loc('#uninstall-panel-form [role=alert]').waitFor();
    assert.equal(await loc('#uninstall-erase').count(), 0);
    await close();
    assert.deepEqual(writes, [
      ['POST', '/api/v1/certs'],
      ['POST', '/api/v1/system/uninstall'],
    ]);
    login = true;
    await page.goto(new URL('/login-ui-test', origin).href);
    await page.fill('#login-pass', 'test-only');
    await page.fill('#login-totp', '12');
    assert(await loc('.om-login-form button[type=submit]').isDisabled());
    await page.fill('#login-totp', '123456');
    assert(await loc('.om-login-form button[type=submit]').isEnabled());
    assert.deepEqual(errors, []);
    console.log('Action and confirmation checks passed at ' + width + 'px');
  } finally {
    await page.close();
  }
}
(async () => {
  const browser = await chromium.launch({
    ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' }),
    headless: true,
    ignoreDefaultArgs: ['--hide-scrollbars'],
  });
  try {
    for (const widths of [
      [320, 1024],
      [390, 1360],
    ])
      await Promise.all(widths.map((w) => check(browser, w)));
  } finally {
    await browser.close();
  }
})();
