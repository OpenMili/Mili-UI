// Browser-only fixtures. Never change the data on the supplied loopback preview.
const { chromium } = require('playwright-core');
const nodeFixture = require('./node-fixture.cjs');
const assert = require('node:assert/strict');
const path = require('node:path');
const base = new URL(process.argv[2] || 'http://127.0.0.1:8080');
assert(['127.0.0.1', 'localhost', '[::1]'].includes(base.hostname));
const capture = process.argv[3];
function fixtures(data) {
  const today = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date());
  const after = (days) => new Date(Date.parse(today) + days * 86400000).toISOString().slice(0, 10);
  Object.assign(data.settings, {
    billingMode: 'unidirectional',
    timezone: 'Asia/Shanghai',
    subscriptionTemplates: [],
  });
  Object.assign(data.host, {
    coreRunning: true,
    coreApplyStatus: 'applied',
    hostname: 'demo',
    publicIPv4: '192.0.2.18',
    publicIPv6: '2001:db8::18',
    ipv4IsPrivate: false,
  });
  data.nodes = ['东京 01', '新加坡 02', '香港 03'].map((remark, i) => ({
    ...nodeFixture(),
    id: 'n' + i,
    remark,
    enabled: i !== 2,
    port: 8100 + i,
  }));
  data.subscriptions = ['研发小组', '体验用户', '客户服务', '设计组', '财务组', '测试设备', '访客网络'].map(
    (name, i) => ({
      id: 's' + i,
      token: 'fixture-only-' + i,
      name,
      group: i < 2 ? '项目 A' : '项目 B',
      enabled: i < 4,
      createdAt: after(-20),
      nodeIds: i === 0 ? ['n0', 'n1'] : i === 3 ? ['n2'] : ['n1'],
      pauseReason: i === 4 ? 'quota' : i === 5 ? 'expired' : '',
      expiresAt: i === 5 ? after(-1) : i === 2 ? '' : after(i === 1 ? 7 : 30),
      quotaPerCycleGB: i === 1 ? 0 : 100,
      usedUpGB: 0,
      usedDownGB: [90, 142.2, 89.99, 10, 100, 28, 36][i],
      ruleIds: [],
      includeIpv6Nodes: false,
      cyclePolicy: {
        enabled: i === 2,
        intervalDays: 30,
        maxCycles: 1,
        currentCycle: 1,
        nextResetAt: i === 2 ? after(7) : null,
        resetTrafficOnCycle: true,
      },
    }),
  );
  data.connections = [0, 1, 2].map((i) => ({
    id: 'c' + i,
    subscriptionId: i === 0 ? 's0' : 's1',
    nodeId: i === 0 ? 'n0' : 'n1',
    entryLabel: '入口 ' + i,
    sourceIp: '192.0.2.' + (5 + i),
    targetHost: 'test' + i + '.example',
    network: 'TCP',
    outboundTag: 'direct',
    rateMbps: 0,
    durationSec: 4,
  }));
  data.rules = ['研发组规则', '其他订阅', '站点规则'].map((name, i) => ({
    id: 'r' + i,
    name,
    tier: i === 2 ? 'node' : 'subscription',
    priority: i + 1,
    enabled: true,
    targetIds: [i === 2 ? 'n0' : 's' + i],
    matchType: 'domain_suffix',
    matchValues: ['demo' + i + '.invalid'],
    outboundTag: 'direct',
    hitCount: 3,
  }));
  data.outbounds = [230, 25, null, null].map((latencyMs, i) => ({
    id: 'ob' + i,
    tag: 'exit-' + i,
    name: '出口 ' + i,
    kind: 'http',
    source: 'custom',
    server: 'example.invalid:900' + i,
    status: ['degraded', 'online', 'unknown', 'offline'][i],
    latencyMs,
    region: 'Test',
  }));
  return data;
}
async function test(browser, width) {
  const page = await browser.newPage({
    locale: 'zh-CN',
    timezoneId: 'America/Los_Angeles',
    colorScheme: width === 390 ? 'light' : 'dark',
    viewport: { width, height: 860 },
    isMobile: width === 390,
  });
  const errors = [];
  page.setDefaultTimeout(5000);
  page.on('pageerror', (err) => errors.push(err.message));
  let socket;
  await page.routeWebSocket('**/api/v1/telemetry', (ws) => {
    socket = ws;
  });
  await page.route('**/api/**', async (route) => {
    if (route.request().method() !== 'GET') return route.abort();
    if (!route.request().url().endsWith('/bootstrap')) return route.continue();
    const response = await route.fetch();
    await route.fulfill({ response, json: fixtures(await response.json()) });
  });
  const go = async (url) => {
    await page.goto(new URL(url, base).href);
    await page.locator('main .om-tab, main .om-routes').first().waitFor();
  };
  const shot = async (name) => {
    await page.evaluate(() => document.fonts.ready);
    assert(
      await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      name + ' page overflow',
    );
    if (capture)
      await page.screenshot({
        path: path.join(capture, name + '-' + width + '.png'),
        animations: 'disabled',
      });
  };
  const option = async (selector, label) => {
    await page.locator(selector).click();
    await page.getByRole('option', { name: label }).click();
  };
  const rowCount = async (n) => {
    await page.waitForFunction(
      (n) => document.querySelectorAll('main tbody tr:not(:has(.om-empty))').length === n,
      n,
    );
  };
  await go('/subscriptions');
  await rowCount(7);
  await shot('list');
  const anchor = await page.locator('main tbody input[type=checkbox]').first().boundingBox();
  for (const [name, n] of [
    [/7 天内到期/, 1],
    [/剩余流量/, 1],
    [/流量用尽/, 1],
    [/已到期/, 1],
    [/手动停用/, 1],
    [/无可用线路/, 1],
    [/有实时连接/, 2],
    [/全部状态/, 7],
  ]) {
    await option('#sub-status', name);
    await page.locator('#sub-status').filter({ hasText: name }).waitFor();
    await rowCount(n);
    await page.locator('main tbody input[type=checkbox]').first().waitFor();
    assert.equal(
      (await page.locator('main tbody input[type=checkbox]').first().boundingBox()).y,
      anchor.y,
      'Filter moved first checkbox',
    );
  }
  await page.locator('a[href*="connections&subscription=s0"]').click();
  await page.getByText('test0.example', { exact: true }).waitFor();
  await rowCount(1);
  assert(await page.locator('main button[data-tone=dangerSubtle]').first().isDisabled());
  socket.send(JSON.stringify({ connections: [] }));
  await page.getByText('没有匹配的结果', { exact: true }).waitFor();
  assert.equal(await page.locator('main tbody tr:has(th)').count(), 0);
  await go('/nodes');
  await page.locator('a[href*="subscriptions?node=n0"]').click();
  await page.locator('#sub-status').waitFor();
  await rowCount(1);
  await page.locator('main a[href*="target=s0"]').click();
  await page.getByText('研发组规则', { exact: true }).waitFor();
  await rowCount(1);
  assert((await page.locator('main tbody tr').first().getAttribute('draggable')) !== 'true');
  await go('/routing');
  await page.locator('main input[type=search]').fill('demo1.invalid');
  await rowCount(1);
  await page.getByText('其他订阅', { exact: true }).waitFor();
  await go('/outbounds');
  await option('#exit-view', /低延迟优先/);
  assert.match(await page.locator('main tbody tr').first().innerText(), /出口 1/);
  await option('#exit-view', /异常出口/);
  await rowCount(2);
  await option('#exit-view', /未测速/);
  await rowCount(1);
  // In this fixture it is already January 1 in Shanghai, while the browser is still on December 31.
  await page.clock.setFixedTime(new Date('2026-12-31T17:30:00Z'));
  await go('/subscriptions?action=new');
  const expiry = page.locator('#sub-expiry');
  await page.locator('.om-date button').click();
  await page.locator('.om-calendar-foot button').last().click();
  assert.equal(await expiry.inputValue(), '2027-01-01', 'Today must match the panel time zone');
  assert(await page.locator('[form=sub-editor-form]').isEnabled());
  await option('#sub-template', /^7 .*5 GB/);
  assert.equal(await expiry.inputValue(), '2027-01-07');
  await expiry.fill('2027-03-01');
  await option('#sub-template', /^7 .*5 GB/);
  assert.equal(await expiry.inputValue(), '2027-01-07', 'Selecting the template again reapplies it');
  await page.fill('#sub-quantity', '8');
  await page.fill('#sub-name', '试用组');
  await shot('create');
  assert(
    await page.evaluate(
      () =>
        document.querySelector('dialog[open]').scrollWidth <=
        document.querySelector('dialog[open]').clientWidth,
    ),
  );
  await page.getByText('存为常用模板', { exact: true }).click();
  await page.fill('#template-name', 'Calendar');
  for (const date of ['2027-02-30', '2027-02-29', '2028-02', '2028-02-29', '']) {
    await expiry.fill(date);
    const valid = date === '2028-02-29' || date === '';
    assert.equal(await page.locator('#template-save').isEnabled(), valid, 'Template date: ' + date);
    assert.equal(await expiry.evaluate((el) => el.validity.valid), valid, 'Input date: ' + date);
  }
  assert.deepEqual(errors, []);
  await page.close();
  console.log('Management filters and cross-page links passed at ' + width + 'px');
}
(async () => {
  const browser = await chromium.launch({
    ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' }),
    headless: true,
    ignoreDefaultArgs: ['--hide-scrollbars'],
  });
  try {
    for (const width of [1360, 390, 1024]) await test(browser, width);
  } finally {
    await browser.close();
  }
})();
