// pnpm --dir web test:layout <local preview URL> (a running dev panel)
// Use installed Chrome by default. Set CHROME_PATH to test a different Chromium executable.
const assert = require('node:assert/strict');
const { chromium } = require('playwright-core');
const nodeFixture = require('./node-fixture.cjs');

const base = new URL(process.argv[2] || 'http://127.0.0.1:8080');
assert(['127.0.0.1', 'localhost', '[::1]'].includes(base.hostname), 'Run against a local preview');

async function testPage(browser, width, mobile = false) {
  const page = await browser.newPage({
    locale: 'zh-CN',
    viewport: { width, height: 740 },
    isMobile: mobile,
    hasTouch: mobile,
  });
  page.setDefaultTimeout(6000);
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  // Keep the fixture deterministic. Do not submit forms or persist settings.
  await page.routeWebSocket('**/api/v1/telemetry', () => {});
  await page.route('**/api/**', async (route) => {
    if (route.request().method() !== 'GET') return route.abort();
    if (!route.request().url().endsWith('/bootstrap')) return route.continue();
    const response = await route.fetch();
    const json = await response.json();
    json.host.coreRunning = false;
    json.host.coreApplyStatus = 'dry-run';
    json.nodes = Array.from({ length: 18 }, (_, i) => ({
      ...nodeFixture(),
      id: 'test-' + i,
      remark: 'Test ' + i,
      port: 8000 + i,
    }));
    await route.fulfill({ response, json });
  });
  const go = async (path) => {
    await page.goto(new URL(path, base).href);
    await page.locator('main .om-tab, main .om-routes').first().waitFor();
  };
  const shell = () =>
    page.evaluate(() => {
      const rect = (el) => {
        const { x, y, width, height } = el.getBoundingClientRect();
        return [x, y, width, height];
      };
      return [...document.querySelectorAll('.om-tools, .om-tab, .om-status')].map(rect);
    });
  const click = (locator) => (mobile ? locator.tap() : locator.click());
  let header;
  for (const path of ['/', '/subscriptions', '/nodes', '/outbounds', '/routing', '/settings']) {
    await go(path);
    const before = await shell();
    header ??= before[0];
    assert.deepEqual(before[0], header, path + ' changed the header');
    const tabs = page.locator('main .om-tab');
    for (let i = 1; i < (await tabs.count()); i++) {
      await click(tabs.nth(i));
      await page.locator('main .om-tab[aria-selected=true]').and(tabs.nth(i)).waitFor();
      assert.deepEqual(await shell(), before, path + ' shifted at tab ' + i + ' on ' + width + 'px');
    }
  }
  await go('/nodes');
  const row = page.locator('main tbody input[type=checkbox]').first();
  const origin = await row.boundingBox();
  await click(row);
  await page.locator('.om-batch-bar').waitFor();
  assert.deepEqual(await row.boundingBox(), origin, 'Selection moved the checked row');
  const selectAll = page.locator('main thead input[type=checkbox]:visible, main .om-card-selection input:visible');
  assert.equal(await selectAll.count(), 1, 'There must be one visible way to select the list');
  if (await selectAll.isVisible()) {
    assert(await selectAll.evaluate((box) => box.indeterminate));
    await click(selectAll);
    assert.equal(await page.locator('main tbody input:checked').count(), 18);
    assert.deepEqual(await row.boundingBox(), origin, 'Select all moved the first row');
    await click(selectAll);
  } else {
    await click(row);
  }
  await page.locator('.om-batch-bar').waitFor({ state: 'hidden' });
  assert.deepEqual(await row.boundingBox(), origin, 'Clearing selection moved the row');
  const before = await shell();
  await click(page.locator('.om-tab-actions button[data-tone=primary]'));
  await page.locator('dialog[open] #node-proto').waitFor();
  assert.deepEqual(await shell(), before, 'Opening a modal moved the page');
  await click(page.locator('#node-proto'));
  await page.locator('dialog[open] [role=listbox]').waitFor();
  await page.keyboard.press('Escape');
  assert(await page.locator('dialog[open]').isVisible());
  await page.keyboard.press('Escape');
  await page.locator('dialog[open]').waitFor({ state: 'hidden' });
  assert.deepEqual(await shell(), before, 'Closing a modal moved the page');
  assert.deepEqual(errors, []);
  await page.close();
  console.log('Stable layout at ' + width + 'px');
}

(async () => {
  const browser = await chromium.launch({
    ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' }),
    // Headless Chrome normally hides scrollbars, concealing the original layout shift.
    ignoreDefaultArgs: ['--hide-scrollbars'],
  });
  try {
    await Promise.all([testPage(browser, 1360), testPage(browser, 1024), testPage(browser, 390, true)]);
  } finally {
    await browser.close();
  }
})();
