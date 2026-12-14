// Read-only browser regression suite. HTTP writes and telemetry are intercepted on loopback.
const assert = require('node:assert/strict');
const { chromium } = require('playwright-core');
const nodeFixture = require('./node-fixture.cjs');
const path = require('node:path');
const base = new URL(process.argv[2] || 'http://127.0.0.1:8080');
assert(['127.0.0.1', 'localhost', '[::1]'].includes(base.hostname));
const folder = process.argv[3];
const entries = [
  { id: 'e', module: 'sing-box', time: '10:25:10', level: 'ERROR', message: '配置检查失败，端口已占用。' },
  { id: 'w', module: 'scheduler', time: '10:24:59', level: 'WARN', message: '等待下一次重试。' },
  { id: 'i', module: 'sing-box', time: '10:24:57', level: 'INFO', message: '配置已载入。' },
];
async function verify(browser, width, theme, locale = 'zh-CN') {
  const page = await browser.newPage({
    locale,
    colorScheme: theme,
    viewport: { width, height: width === 1555 ? 1345 : 880 },
    isMobile: width < 600,
  });
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.setDefaultTimeout(5600);
  await page.addInitScript((lang) => localStorage.setItem('openmili-locale', lang), locale);
  let socket,
    host,
    logs = entries,
    clears = 0,
    reads = 0,
    bad = false;
  const go = async (url) => {
    await page.goto(new URL(url, base).href);
    await page.locator('main .om-tab, main .om-routes').first().waitFor();
  };
  const shot = async (id) => {
    await page.evaluate(() => document.fonts.ready);
    const wide = await page.evaluate(() =>
      [
        ...document.querySelectorAll(
          'body,dialog[open],dialog[open] .om-modal-body,.om-logs,.om-log-entries,.om-log-toolbar,.om-library,.om-cycle,.om-cycle-switch,.om-node-period,.om-node-days,.om-target-summary,.om-route-form',
        ),
      ]
        .filter((el) => el.scrollWidth > el.clientWidth + 1)
        .map((el) => [el.className, el.scrollWidth, el.clientWidth]),
    );
    if (folder && locale === 'zh-CN')
      await page.screenshot({
        path: path.join(folder, id + '-' + width + '-' + theme + '.png'),
        animations: 'disabled',
      });
    assert.deepEqual(wide, [], id + ' overflow at ' + width + ' ' + locale + ' ' + JSON.stringify(wide));
    assert.equal(await page.locator('.om-status,.om-topbar .om-core-state').count(), 0);
  };
  const visible = (selector) => page.locator(selector).first().waitFor();
  const click = (selector) => page.locator(selector).first().click();
  await page.routeWebSocket('**/api/v1/telemetry', (ws) => {
    socket = ws;
  });
  await page.route('**/api/**', async (route) => {
    const request = route.request(),
      url = new URL(request.url());
    if (url.pathname === '/api/v1/logs') {
      if (request.method() === 'DELETE') {
        logs = [];
        clears++;
        return route.fulfill({ json: { ok: true } });
      }
      reads++;
      return bad ? route.fulfill({ status: 503, json: { error: 'test' } }) : route.fulfill({ json: logs });
    }
    if (request.method() !== 'GET') return route.abort();
    if (url.pathname !== '/api/v1/bootstrap') return route.continue();
    const response = await route.fetch(),
      json = await response.json();
    host = Object.assign(json.host, {
      hostname: 'Demo-PC',
      coreRunning: false,
      coreBinaryFound: false,
      coreApplyStatus: 'dry-run',
      quotaPaused: false,
      publicIPv4: '192.0.2.18',
      publicIPv6: '2001:db8::18',
      ipv4IsPrivate: false,
    });
    json.logs = logs;
    json.settings.language = locale;
    json.settings.timezone = 'Asia/Shanghai';
    json.nodes = [
      {
        ...nodeFixture(),
        id: 'in-1',
        remark: '东京 01',
        cyclePolicy: {
          enabled: true,
          intervalDays: 14,
          maxCycles: 4,
          currentCycle: 2,
          nextResetAt: '2026-12-19',
          resetTrafficOnCycle: true,
        },
      },
      { ...nodeFixture(), id: 'in-2', remark: '大阪 02', port: 8443 },
    ];
    return route.fulfill({ response, json });
  });
  try {
    await go('/');
    if (width < 1024) await click('header .om-menu');
    const hostButton = page.locator('.om-host-button:visible');
    await hostButton.waitFor();
    assert.equal(await hostButton.getAttribute('data-state'), 'stopped');
    await shot('overview');
    await hostButton.click();
    await visible('dialog[open] .om-update-box');
    await visible('#choose-core-version');
    await shot('details');
    assert.equal(
      await page
        .locator('dialog[open] .om-machine,dialog[open] .om-host-address,dialog[open] .om-core-details')
        .count(),
      0,
    );
    assert.equal(reads, 0, 'opening updates must not load logs');
    await page.keyboard.press('Escape');
    await page.locator('.om-update-box').waitFor({ state: 'detached' });
    if (width < 1024) await click('header .om-menu');
    socket.send(
      JSON.stringify({
        host: { ...host, coreRunning: true, coreBinaryFound: true, coreApplyStatus: 'pending' },
      }),
    );
    await visible('.om-host-button:visible[data-state=warning]');
    socket.send(
      JSON.stringify({
        host: { ...host, coreRunning: true, coreBinaryFound: true, coreApplyStatus: 'applied' },
      }),
    );
    await visible('.om-host-button:visible[data-state=healthy]');
    if (width < 1024) await page.keyboard.press('Escape');
    await click('main .om-tab:last-child');
    await visible('.om-log-row');
    assert.equal(await page.locator('main .om-tab-actions').count(), 0);
    await shot('logs');
    await click('button[data-level=WARN]');
    assert.equal(await page.locator('.om-log-row').count(), 1);
    await page.fill('.om-log-search input', 'no-match');
    await visible('.om-log-entries .om-empty');
    await click('.om-log-entries .om-empty button');
    assert.equal(await page.locator('.om-log-row').count(), 3);
    await click('#log-pause');
    assert.equal(await page.locator('#log-pause').getAttribute('aria-pressed'), 'true');
    logs = [{ ...entries[0], id: 'next', module: 'name'.repeat(25), message: 'x'.repeat(400) }];
    await click('#log-pause');
    await page
      .locator('.om-log-row code')
      .filter({ hasText: 'x'.repeat(60) })
      .waitFor();
    await shot('long');
    if (width === 1280) {
      const current = reads;
      logs = entries;
      await page.locator('.om-log-row').nth(2).waitFor();
      assert(reads > current);
      bad = true;
      await visible('.om-log-failed');
      assert.equal(await page.locator('.om-log-row').count(), 3);
      bad = false;
      await click('.om-log-failed button');
      await page.locator('.om-log-failed').waitFor({ state: 'hidden' });
    }
    await click('#log-clear');
    await visible('dialog[open] button[data-tone=danger]');
    await page.keyboard.press('Escape');
    await page.locator('dialog[open]').waitFor({ state: 'hidden' });
    assert.equal(clears, 0);
    await click('#log-clear');
    await click('dialog[open] button[data-tone=danger]');
    await visible('.om-log-entries .om-empty');
    assert.equal(clears, 1);
    await shot('empty');
    await go('/subscriptions?action=new');
    await visible('#sub-name');
    await click('#sub-editor-form details:has(#sub-quota) summary');
    await visible('#sub-quota');
    await page.locator('.om-cycle').evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await shot('quota');
    await page.fill('#sub-quota', '2.5');
    await click('.om-cycle-switch [role=switch]');
    await page.fill('#sub-days', '');
    assert.equal(await page.inputValue('#sub-days'), '');
    assert(await page.locator('[form=sub-editor-form]').isDisabled());
    await page.fill('#sub-days', '3651');
    assert(await page.locator('[form=sub-editor-form]').isDisabled());
    await page.fill('#sub-days', '7');
    await page.fill('#sub-max-cycles', '1');
    assert.equal(await page.locator('.om-cycle-preview span').count(), 1);
    await page.fill('#sub-max-cycles', '2');
    assert.equal(await page.locator('.om-cycle-preview span').count(), 2);
    assert(await page.locator('[form=sub-editor-form]').isEnabled());
    await page.locator('.om-cycle').evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await shot('cycle');
    // Use a time near midnight in Shanghai to catch UTC off-by-one errors.
    await page.clock.setFixedTime(new Date('2026-12-13T18:00:00Z'));
    await go('/nodes?action=new');
    await click('#node-editor-form details:has(#node-quota) summary');
    await click('.om-node-cycle [role=switch]');
    const interval = page.locator('#cycle-days');
    const total = page.locator('#cycle-max');
    const preview = page.locator('.om-node-cycle .om-cycle-preview');
    const submit = page.locator('[form=node-editor-form]');
    await interval.waitFor();
    assert.equal(await interval.inputValue(), '7');
    assert.match(await preview.innerText(), /2026-12-21/);
    await interval.fill('');
    assert.equal(await interval.inputValue(), '');
    assert(await submit.isDisabled());
    await interval.fill('2.5');
    assert(await submit.isDisabled());
    await interval.fill('3651');
    assert(await submit.isDisabled());
    await click('.om-node-days [data-days="30"]');
    assert.equal(await interval.inputValue(), '30');
    assert.equal(
      await page.locator('.om-node-days button[aria-pressed=true]').getAttribute('data-days'),
      '30',
    );
    assert.match(await preview.innerText(), /2027-01-13/);
    await total.fill('1');
    assert.match(await preview.innerText(), /2027-01-12/);
    await total.fill('');
    assert(await submit.isDisabled());
    await total.fill('4');
    await click('.om-node-days [data-days="7"]');
    assert.equal(await interval.inputValue(), '7');
    assert(await submit.isEnabled());
    await page.locator('.om-node-period').evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await shot('node-period');
    const fits = await page.locator('.om-node-days').evaluate((group) => {
      const all = [...group.children];
      const box = group.getBoundingClientRect();
      return all.every((el, i) => {
        const bounds = el.getBoundingClientRect();
        if (
          bounds.left < box.left - 1 ||
          bounds.right > box.right + 1 ||
          bounds.width < 40 ||
          el.scrollWidth > el.clientWidth + 1
        )
          return false;
        if (!i) return true;
        const range = document.createRange();
        range.selectNodeContents(el);
        // React renders the number, space and unit as separate text nodes. Their
        // rectangles must overlap vertically, even with different fallback fonts.
        const runs = [...range.getClientRects()].filter((rect) => rect.width > 0);
        const oneLine =
          runs.length > 0 && Math.max(...runs.map((r) => r.top)) < Math.min(...runs.map((r) => r.bottom));
        const prev = all[i - 1].getBoundingClientRect();
        return oneLine && (prev.right <= bounds.left || prev.bottom <= bounds.top);
      });
    });
    assert(fits, 'cycle shortcuts must remain readable without wrapping at ' + width + ' ' + locale);
    await go('/nodes');
    await click('main .om-click-name');
    await click('#node-editor-form details:has(#node-quota) summary');
    assert.equal(await interval.inputValue(), '14');
    assert.match(await preview.innerText(), /2026-12-19/);
    await total.fill('1');
    assert(await submit.isDisabled());
    await total.fill('4');
    await click('.om-node-days [data-days="7"]');
    assert.match(await preview.innerText(), /2026-12-21/);
    await interval.fill('14');
    assert.match(await preview.innerText(), /2026-12-19/);
    await go('/routing');
    await visible('#open-library');
    await shot('routing');
    await click('#open-library');
    await visible('dialog[open] .om-library');
    assert.equal(await page.locator('dialog[open] .om-preset').count(), 18);
    await shot('library');
    await page.fill('dialog[open] input[type=search]', 'githubassets.com');
    assert.equal(await page.locator('dialog[open] .om-preset').count(), 1);
    await click('dialog[open] [data-preset=github]');
    await click('#review-presets');
    await visible('.om-target-summary');
    assert.equal(await page.locator('.om-target-summary').getAttribute('aria-expanded'), 'false');
    assert.equal(await page.locator('#r-vals').isVisible(), false);
    assert.match(await page.locator('.om-target-total').innerText(), /4/);
    assert.equal(await page.inputValue('#r-name'), 'GitHub');
    assert.equal(await page.locator('#r-tier').getAttribute('value'), 'global');
    assert.equal(await page.locator('.om-preset-review [role=switch]').getAttribute('aria-checked'), 'false');
    await shot('preset');
    await go('/routing?tab=node&target=in-2');
    await click('#open-library');
    await click('dialog[open] [data-preset=smtp]');
    await click('#review-presets');
    await visible('.om-target-summary');
    assert.match(await page.locator('.om-target-total').innerText(), /3/);
    await click('.om-target-summary');
    await visible('#r-vals');
    assert.equal(await page.locator('#r-tier').getAttribute('value'), 'node');
    assert.equal(await page.locator('#r-outbound').getAttribute('value'), 'block');
    assert.equal(
      await page.locator('#add-routing-rule-form .om-route-choices input[type=checkbox]').nth(1).isChecked(),
      true,
    );
    assert.equal(
      await page.locator('#add-routing-rule-form .om-route-choices input[type=checkbox]').first().isChecked(),
      false,
    );
    await go('/routing');
    await click('#add-rule');
    await click('#r-match-type');
    await page.getByRole('option').nth(1).click();
    await visible('#r-vals');
    const field = page.locator('#r-vals');
    await field.focus();
    const fieldPosition = await field.boundingBox();
    await field.fill('1');
    assert.deepEqual(await field.boundingBox(), fieldPosition, 'first target must not shift the input');
    await field.fill('2001:db8:1:2:3:4:5:6/128');
    assert.deepEqual(
      await field.boundingBox(),
      fieldPosition,
      'a long target must not wrap the route preview',
    );
    await field.fill('');
    assert.deepEqual(
      await field.boundingBox(),
      fieldPosition,
      'clearing the last target must not shift the input',
    );
    await click('#pick-route-targets');
    for (const network of ['10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16'])
      await click('[data-target="' + network + '"]');
    await click('#apply-route-targets');
    const summary = page.locator('.om-target-summary');
    await summary.waitFor();
    assert.equal(await summary.getAttribute('aria-expanded'), 'false');
    assert.equal(await page.locator('#r-vals').isVisible(), false);
    assert.match(await summary.innerText(), /3/);
    await shot('targets-closed');
    await summary.click();
    await visible('#r-vals');
    const addresses = await page.inputValue('#r-vals');
    assert.equal(addresses.split('\n').length, 3);
    await shot('targets-open');
    await page.fill('#r-vals', addresses + ', 10.0.0.0/8，203.0.113.0/24');
    assert.match(await summary.innerText(), /4/);
    await summary.click();
    assert.equal(await summary.getAttribute('aria-expanded'), 'false');
    await click('#r-match-type');
    await page.getByRole('option').nth(0).click();
    await page.fill('#r-vals', 'Example.org, https://example.org/abc, www.example.org');
    assert.match(await summary.innerText(), /2/);
    await click('#r-match-type');
    await page.getByRole('option').nth(1).click();
    assert.equal(await summary.getAttribute('aria-expanded'), 'false');
    await summary.click();
    assert((await page.inputValue('#r-vals')).includes('203.0.113.0/24'));
    await page.fill('#r-vals', '');
    assert(await page.locator('#r-vals').isVisible());
    assert(await page.locator('[form=add-routing-rule-form]').isDisabled());
    assert.deepEqual(errors, []);
    console.log('Feedback checks passed', width, theme, locale);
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
    const runs = [
      [1280, 'dark'],
      [390, 'light'],
      [320, 'dark'],
      [1024, 'light'],
      [390, 'dark', 'ru-RU'],
      [1555, 'dark'],
      [375, 'light', 'zh-TW'],
      [360, 'dark', 'en-US'],
      [390, 'light', 'ja-JP'],
    ];
    for (let i = 0; i < runs.length; i += 2)
      await Promise.all(runs.slice(i, i + 2).map((args) => verify(browser, ...args)));
  } finally {
    await browser.close();
  }
})();
