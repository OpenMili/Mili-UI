// pnpm --dir web test:management [path-to-panel-binary]
// Starts a separate loopback-only panel. Never uses a running installation's database.
const assert = require('node:assert/strict');
const { chromium } = require('playwright-core');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const fs = require('node:fs/promises');
const net = require('node:net');
const path = require('node:path');
const os = require('node:os');
const { setTimeout: delay } = require('node:timers/promises');
async function freePort() {
  const s = net.createServer();
  s.listen(0, '127.0.0.1');
  await once(s, 'listening');
  const port = s.address().port;
  await new Promise((resolve) => s.close(resolve));
  return port;
}
async function check(browser, origin) {
  const page = await browser.newPage({ locale: 'zh-CN', viewport: { width: 1360, height: 800 } });
  const errors = [];
  page.on('pageerror', (err) => errors.push(err.message));
  page.setDefaultTimeout(6000);
  const click = (selector) => page.locator(selector).first().click();
  const go = async (route) => {
    await page.goto(origin + route);
    await page.locator('main .om-tab, main .om-routes').first().waitFor();
  };
  const year = new Date().getFullYear() + 2;
  const start = year + '-01-01',
    end = year + '-01-31';
  await go('/subscriptions');
  await click('.om-tab-actions button');
  await page.fill('#sub-name', 'Guest-existing');
  await page.fill('#sub-group', 'Test team');
  await page.fill('#sub-expiry', start);
  await click('[form=sub-editor-form]');
  const href = await page.getByRole('link', { name: /订阅自助页/ }).getAttribute('href');
  assert.equal(new URL(href).origin, origin);
  const shared = await browser.newPage({ viewport: { width: 390, height: 820 }, colorScheme: 'dark' });
  await shared.goto(href);
  assert.equal(await shared.locator('h1').innerText(), 'Guest-existing');
  assert.equal(await shared.title(), 'Guest-existing · Mili-UI');
  assert.equal(await shared.locator('header span').innerText(), 'Mili-UI');
  assert((await shared.locator('body').innerText()).includes(start));
  await page.keyboard.press('Escape');
  await click('#sub-filter-group');
  await page.getByRole('option', { name: 'Test team' }).click();
  const row = page.getByRole('row').filter({ hasText: 'Guest-existing' });
  await row.getByRole('checkbox').check();
  await click('.om-batch-bar button[data-tone=primary]');
  await page.fill('#batch-value', '30');
  await click('[form=sub-batch]');
  await row.getByText(end).waitFor();
  await shared.reload();
  assert((await shared.locator('body').innerText()).includes(end));
  await shared.getByRole('button', { name: 'Android', exact: true }).click();
  assert.match(await shared.locator('#start').innerText(), /Android/);
  await shared.locator('summary').click();
  await shared.evaluate(() => Object.defineProperty(navigator, 'clipboard', { value: undefined }));
  await shared.locator('[data-copy=singbox]').click();
  const exported = new URL(await shared.locator('#url').inputValue());
  assert.equal(exported.pathname, new URL(href).pathname);
  assert.equal(exported.search, '?target=singbox');
  await shared.locator('#lang').click();
  assert(await shared.locator('#url').isHidden());
  assert(await shared.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await shared.close();
  // Exercise automatic device detection without leaving the temporary panel.
  // iPad desktop mode can send the same user agent as macOS. Set the touch
  // capability explicitly so the host computer's touch screen does not leak into the fixture.
  for (const [platform, agent, touchPoints] of [
    ['iOS', 'iPhone; CPU iPhone OS 17_0 like Mac OS X', 5],
    ['iOS', 'Macintosh; Intel Mac OS X 14_0', 5],
    ['Android', 'Linux; Android 14', 5],
    ['Windows', 'Windows NT 10.0; Win64; x64', 10],
    ['macOS', 'Macintosh; Intel Mac OS X 14_0', 0],
    ['Linux', 'X11; Linux x86_64', 0],
  ]) {
    const client = await browser.newPage({
      userAgent: 'Mozilla/5.0 (' + agent + ')',
      locale: 'en-US',
      viewport: { width: 320, height: 740 },
    });
    await client.addInitScript((points) => {
      Object.defineProperty(Navigator.prototype, 'maxTouchPoints', { get: () => points });
    }, touchPoints);
    client.on('pageerror', (err) => errors.push(err.message));
    const external = [];
    await client.route('**/*', (route) => {
      if (new URL(route.request().url()).origin === origin) return route.continue();
      external.push(route.request().resourceType());
      return route.abort();
    });
    await client.goto(href);
    assert.equal(await client.locator('.devices [aria-pressed="true"]').innerText(), platform);
    assert.equal(await client.locator('html').getAttribute('lang'), 'en');
    assert((await client.locator('#start').innerText()).includes(platform));
    await client.locator('#lang').click();
    assert.equal(await client.locator('html').getAttribute('lang'), 'zh-CN');
    assert(await client.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    assert.deepEqual(external, []);
    await client.close();
  }
  console.log(
    'Subscriber page: five platforms including iPad desktop mode, language switch and local-only resources passed',
  );
  // Save a reusable policy, reload the page, and create three accounts from it.
  await click('.om-tab-actions button');
  await click('#sub-template');
  await page.getByRole('option', { name: /^7 .*5 GB/ }).click();
  const expiry = await page.locator('#sub-expiry').inputValue();
  assert.match(expiry, /^[0-9]{4}-[0-9]{2}-[0-9]{2}$/);
  await page.fill('#sub-group', 'Trial team');
  await page.getByText('存为常用模板', { exact: true }).click();
  await page.fill('#template-name', 'Weekly');
  await click('#template-save');
  await page.getByText('Weekly', { exact: true }).waitFor();
  await go('/subscriptions?action=new');
  await click('#sub-template');
  await page.getByRole('option', { name: 'Weekly' }).click();
  assert.equal(await page.locator('#sub-expiry').inputValue(), expiry);
  assert.equal(await page.locator('#sub-group').inputValue(), 'Trial team');
  assert.match(await page.locator('#sub-template').innerText(), /Weekly/);
  await page.fill('#sub-quantity', '3');
  await page.fill('#sub-name', 'Guest');
  await page.getByText('Guest-01 … Guest-03', { exact: true }).waitFor();
  await click('[form=sub-editor-form]');
  await page.getByText('Guest-03', { exact: true }).waitFor();
  assert.equal(await page.locator('main tbody tr').count(), 3);
  assert.equal(await page.getByText('Guest-existing', { exact: true }).count(), 0);
  await page.getByRole('button', { name: /更多操作 Guest-01/ }).click();
  await page.getByRole('menuitem', { name: '复制为新订阅' }).click();
  assert.equal(await page.locator('#sub-name').inputValue(), 'Guest-01-2');
  assert.equal(await page.locator('#sub-group').inputValue(), 'Trial team');
  await page.keyboard.press('Escape');
  await go('/');
  await page.locator('a[href*="attention=expiring"]').click();
  await page.locator('main tbody').getByText('Guest-02', { exact: true }).waitFor();
  assert.equal(await page.locator('main tbody tr').count(), 3);
  await click('#sub-filter-group');
  await page.getByRole('option', { name: 'Trial team' }).click();
  await click('#sub-pin');
  await go('/subscriptions');
  assert.equal(await page.locator('#sub-pin').getAttribute('aria-pressed'), 'true');
  assert.equal(await page.locator('main tbody tr').count(), 3);
  await click('#sub-pin');
  await click('main thead input[type=checkbox]');
  await click('.om-batch-bar button[data-tone=primary]');
  await click('#batch-action');
  await page.getByRole('option', { name: '移除线路' }).click();
  await click('#sub-batch input[type=checkbox]');
  await page.getByText(/将失去全部可用线路/).waitFor();
  assert(await page.locator('[form=sub-batch]').isDisabled());
  await page.keyboard.press('Escape');
  await go('/subscriptions?action=new');
  await page.fill('#sub-name', 'Guest');
  await page.fill('#sub-quantity', '4');
  await page.getByText(/名称已存在/).waitFor();
  assert(await page.locator('[form=sub-editor-form]').isDisabled());
  await page.keyboard.press('Escape');
  // Save a cycle and confirm it survives reopening the editor.
  await go('/subscriptions');
  await page.locator('main tbody .om-click-name').filter({ hasText: 'Guest-existing' }).click();
  await click('#sub-editor-form details:has(#sub-quota) summary');
  await page.fill('#sub-quota', '12.5');
  await click('.om-cycle-switch [role=switch]');
  await page.fill('#sub-days', '14');
  await page.fill('#sub-max-cycles', '3');
  await page.locator('.om-cycle-switch [role=switch]').last().click();
  await click('[form=sub-editor-form]');
  await page.locator('#sub-editor-form').waitFor({ state: 'hidden' });
  await go('/subscriptions');
  await page.locator('main tbody .om-click-name').filter({ hasText: 'Guest-existing' }).click();
  await click('#sub-editor-form details:has(#sub-quota) summary');
  assert.equal(await page.inputValue('#sub-days'), '14');
  assert.equal(await page.inputValue('#sub-max-cycles'), '3');
  assert.equal(await page.inputValue('#sub-quota'), '12.5');
  assert.equal(
    await page.locator('.om-cycle-switch [role=switch]').last().getAttribute('aria-checked'),
    'false',
  );
  await page.keyboard.press('Escape');
  // Add a preset as a draft, reopen it, check duplicate detection and explicitly enable it.
  await go('/routing');
  const beforeRules = await page.locator('main tbody tr').count();
  await click('#open-library');
  await click('dialog[open] [data-preset=github]');
  await click('#review-presets');
  await click('[form=add-routing-rule-form]');
  await page.locator('#add-routing-rule-form').waitFor({ state: 'hidden' });
  await go('/routing');
  const rule = page.getByRole('switch', { name: 'GitHub', exact: true });
  assert.equal(await rule.getAttribute('aria-checked'), 'false');
  assert.equal(await page.locator('main tbody tr').count(), beforeRules + 1);
  await click('#open-library');
  await click('dialog[open] [data-preset=github]');
  await click('#review-presets');
  await page.locator('.om-duplicate-rule').waitFor();
  assert(await page.locator('[form=add-routing-rule-form]').isDisabled());
  await page.keyboard.press('Escape');
  await rule.click();
  await page.locator('main tbody [aria-label="GitHub"][aria-checked=true]').waitFor();
  await go('/routing');
  assert.equal(await rule.getAttribute('aria-checked'), 'true');
  await go('/outbounds?action=new');
  await page
    .getByText(/导入订阅/)
    .first()
    .click();
  const lines = [
    'http://demo-a.invalid:1080#A',
    'socks5://demo-b.invalid:1090#B',
    'http://demo-a.invalid:1080#A',
    'junk',
  ];
  await page.fill('#import-source', Buffer.from(lines.join('\n')).toString('base64'));
  await page.getByRole('button', { name: '预览', exact: true }).click();
  await page.getByText(/跳过 2/).waitFor();
  assert.equal(await page.locator('dialog[open] input:checked').count(), 2);
  await page.getByRole('button', { name: /导入 · 2/ }).click();
  await page.getByText('demo-a.invalid:1080', { exact: true }).first().waitFor();
  await go('/outbounds?action=new');
  await page.fill('#co-name', 'Test pool');
  await click('#co-kind');
  await page.getByRole('option', { name: '自动选出口' }).click();
  for (const i of [0, 1]) await page.locator('#add-custom-ob-form input[type=checkbox]').nth(i).check();
  await click('[form=add-custom-ob-form]');
  await page.getByText('Test pool', { exact: true }).first().waitFor();
  // The routing page is a single ordered list. Exercise all writes in this disposable panel.
  await go('/routing');
  assert.equal(await page.locator('main [role=tab], main [data-preset]').count(), 0);
  const pickRoute = async (id, label) => {
    await click(id);
    await page
      .getByRole('option', { name: label, exact: typeof label === 'string' })
      .first()
      .click();
  };
  const saveRoute = async () => {
    await click('[form=add-routing-rule-form]');
    await page.locator('#add-routing-rule-form').waitFor({ state: 'hidden' });
  };
  const routeRows = page.locator('main tbody tr[data-rule]');
  const firstName = () => routeRows.first().locator('.om-route-name').innerText();
  const findRoute = (name) => routeRows.filter({ has: page.getByRole('switch', { name, exact: true }) });
  // All multi-select actions run in the disposable management database only.
  const sentBatches = [];
  page.on('request', (request) => {
    if (request.url().endsWith('/routing/rules/batch')) sentBatches.push(request.postDataJSON());
  });
  const submitBatch = async (selector) => {
    const result = page.waitForResponse((resp) => resp.url().endsWith('/routing/rules/batch'));
    await click(selector);
    const response = await result;
    assert.equal(response.status(), 200, await response.text());
    await page.locator('main .om-rule-batch').waitFor({ state: 'hidden' });
    return response.json();
  };
  const routeSearch = page.locator('main .om-route-bar input[type=search]');
  const dropLibrary = () => page.locator('dialog[open] .om-library input[type=search]');
  const selectPreset = (key) => click('dialog[open] [data-preset=' + key + ']');
  const selectRule = (name) => findRoute(name).locator('.om-route-pick input').check();
  await click('#open-library');
  assert(await page.locator('#review-presets').isDisabled());
  await dropLibrary().fill('github');
  await selectPreset('github');
  await dropLibrary().fill('spotify');
  await selectPreset('spotify');
  await dropLibrary().fill('smtp');
  await click('.om-library-tools input[type=checkbox]');
  await dropLibrary().fill('');
  assert.equal(await page.locator('.om-preset input:checked').count(), 3);
  assert(await page.locator('.om-library-tools input[type=checkbox]').evaluate((el) => el.indeterminate));
  await click('#review-presets');
  const targetSummary = page.locator('#add-routing-rule-form .om-target-summary');
  assert.equal(await targetSummary.getAttribute('aria-expanded'), 'false');
  assert.equal(await page.locator('#batch-targets').isVisible(), false);
  await targetSummary.click();
  assert.equal(await page.locator('.om-batch-presets li[data-duplicate=true]:visible').count(), 1);
  assert.equal(await page.locator('#r-outbound').getAttribute('value'), '');
  await page.getByRole('button', { name: '上一步' }).click();
  assert.equal(await page.locator('.om-preset input:checked').count(), 3);
  await click('#review-presets');
  assert.equal(sentBatches.length, 0);
  const group = await submitBatch('[form=add-routing-rule-form]');
  assert.equal(group.changed, 2);
  assert.deepEqual(
    sentBatches[0].rules.map((x) => x.outboundTag),
    ['block', 'direct'],
  );
  assert(sentBatches[0].rules.every((x) => !x.enabled));
  assert.equal(await findRoute('GitHub').count(), 1);
  const smtp = sentBatches[0].rules[0].name;
  const firstCheckbox = routeRows.first().locator('.om-route-pick input');
  const box = await firstCheckbox.boundingBox();
  await selectRule('Spotify');
  assert.deepEqual(await firstCheckbox.boundingBox(), box, 'selecting a row shifted the table');
  assert(await page.locator('.om-route-table thead input').evaluate((el) => el.indeterminate));
  await selectRule(smtp);
  assert.equal((await submitBatch('#rule-batch-enable')).changed, 2);
  assert.equal(sentBatches[1].ids.length, 2);
  await selectRule('GitHub');
  await routeSearch.fill('spotify');
  assert.equal(await page.locator('.om-rule-batch').count(), 0);
  await click('.om-route-table thead input');
  await submitBatch('#rule-batch-disable');
  assert.equal(sentBatches[2].ids.length, 1);
  await routeSearch.fill('');
  assert.equal(await rule.getAttribute('aria-checked'), 'true');
  await selectRule('Spotify');
  await selectRule(smtp);
  await click('#rule-batch-outbound');
  assert(await page.locator('#confirm-rule-batch').isDisabled());
  await pickRoute('#batch-rule-out', /demo-a.invalid:1080/);
  assert.equal((await submitBatch('#confirm-rule-batch')).changed, 2);
  await go('/routing');
  assert.match(await findRoute('Spotify').innerText(), /demo-a.invalid:1080/);
  assert.equal(await findRoute('Spotify').getAttribute('data-enabled'), 'false');
  assert.equal(await findRoute(smtp).getAttribute('data-enabled'), 'true');
  await click('#add-rule');
  await page.fill('#r-vals', 'existing.example');
  await click('#pick-route-targets');
  await click('[data-target=github]');
  await click('[data-target=youtube]');
  await click('#apply-route-targets');
  assert.equal(await targetSummary.getAttribute('aria-expanded'), 'false');
  assert.equal(await page.locator('#r-vals').isVisible(), false);
  assert.match(await targetSummary.innerText(), /已添加 10 个目标/);
  await targetSummary.click();
  const values = await page.inputValue('#r-vals');
  for (const domain of ['existing.example', 'youtube.com', 'github.com']) assert(values.includes(domain));
  await click('#pick-route-targets');
  assert(await page.locator('[data-target=github] input').isDisabled());
  await page.keyboard.press('Escape');
  assert.equal(await page.inputValue('#r-vals'), values);
  await page.fill('#r-name', '多选网站');
  await click('.om-exit-mode');
  const exitBoxes = page.locator('.om-exit-choices input[type=checkbox]');
  assert.equal(await exitBoxes.count(), 2);
  await exitBoxes.first().check();
  assert(await page.locator('[form=add-routing-rule-form]').isDisabled());
  await exitBoxes.last().check();
  await saveRoute();
  await findRoute('多选网站').locator('.om-route-name').click();
  assert.equal(await targetSummary.getAttribute('aria-expanded'), 'false');
  await targetSummary.click();
  assert((await page.inputValue('#r-vals')).includes('youtube.com'));
  assert.equal(await page.locator('.om-exit-choices input:checked').count(), 2);
  assert.equal(await page.locator('.om-exit-mode').getAttribute('aria-pressed'), 'true');
  await page.keyboard.press('Escape');
  await page.setViewportSize({ width: 390, height: 820 });
  const beforeBatchDelete = await routeRows.count();
  await selectRule(smtp);
  await selectRule('Spotify');
  await click('#rule-batch-delete');
  await page.keyboard.press('Escape');
  assert.equal(await routeRows.count(), beforeBatchDelete);
  assert.equal(await page.locator('.om-route-table tbody .om-route-pick input:checked').count(), 2);
  await click('#rule-batch-delete');
  await submitBatch('#confirm-rule-batch');
  assert.equal(await routeRows.count(), beforeBatchDelete - 2);
  assert.equal(sentBatches.length, 5);
  await click('.om-route-mobile-all input');
  assert.equal(await page.locator('tbody .om-route-pick input:checked').count(), await routeRows.count());
  await click('.om-route-clear');
  await page.locator('.om-rule-batch').waitFor({ state: 'detached' });
  await page.setViewportSize({ width: 1360, height: 800 });
  console.log(
    'Rule selection, visible only, mixed presets, one batch per action, website merging, mobile cancel and delete passed',
  );

  await click('#add-rule');
  await pickRoute('#r-tier', '入站端口');
  await page.fill('#r-source-port', '70000');
  await page.fill('#r-vals', 'https://Example.org/doc');
  assert(await page.locator('[form=add-routing-rule-form]').isDisabled());
  await page.fill('#r-source-port', '443, 8443');
  await page.fill('#r-name', '端口分流');
  await pickRoute('#r-outbound', '拦截');
  await saveRoute();
  const portRow = findRoute('端口分流');
  assert.match(await portRow.innerText(), /example.org/);
  assert.doesNotMatch(await portRow.innerText(), /\/doc/);
  await click('#add-rule');
  await pickRoute('#r-tier', '入站节点');
  await page.locator('.om-route-choices input').first().check();
  await pickRoute('#r-match-type', 'IP 或网段');
  await page.fill('#r-vals', '192.0.2.1');
  await page.fill('#r-name', '办公室');
  await pickRoute('#r-outbound', /demo-a.invalid:1080/);
  await saveRoute();
  assert.match(await findRoute('办公室').innerText(), /192.0.2.1\/32/);
  await click('#add-rule');
  await pickRoute('#r-tier', '订阅');
  await page.locator('.om-route-choices input').first().check();
  await page.fill('#r-vals', 'example.org');
  await page.fill('#r-name', '订阅优先');
  await saveRoute();
  const subRow = findRoute('订阅优先');
  let moves = 0;
  page.on('request', (req) => {
    if (req.url().endsWith('/move')) moves++;
  });
  await subRow.locator('[draggable=true]').dragTo(routeRows.first());
  await routeRows.first().getByText('订阅优先', { exact: true }).waitFor();
  assert.equal(moves, 1);
  await go('/routing');
  assert.equal(await firstName(), '订阅优先');
  const verifyMatch = async (source) => {
    await click('#route-test');
    await click('#sim-sub');
    await page.getByRole('option').nth(1).click();
    await page.fill('#sim-host', 'https://www.example.org/help');
    await click('#route-run-test');
    await page.locator('.om-route-result').getByText(source, { exact: false }).waitFor();
    await page.keyboard.press('Escape');
    await page.locator('#sim-host').waitFor({ state: 'hidden' });
  };
  await verifyMatch('订阅优先');
  await portRow.locator('[draggable=true]').dragTo(routeRows.first());
  await routeRows.first().getByText('端口分流', { exact: true }).waitFor();
  await verifyMatch('端口分流');
  assert.equal(moves, 2);
  await page.setViewportSize({ width: 390, height: 820 });
  await portRow.locator('.om-route-name').click();
  await page.fill('#r-name', '端口分流 2');
  await saveRoute();
  await findRoute('端口分流 2').getByRole('button', { name: /下移/ }).click();
  await routeRows.first().getByText('订阅优先', { exact: true }).waitFor();
  await findRoute('端口分流 2').getByRole('button', { name: /删除/ }).click();
  await click('dialog[open] [data-tone=danger]');
  await findRoute('端口分流 2').waitFor({ state: 'detached' });
  assert(await page.locator('body').evaluate((el) => el.scrollWidth <= el.clientWidth + 1));
  const beforeReset = await routeRows.count();
  await click('#reset-rules');
  await page.keyboard.press('Escape');
  assert.equal(await routeRows.count(), beforeReset);
  await click('#reset-rules');
  await click('dialog[open] [data-tone=danger]');
  await routeRows.nth(1).waitFor({ state: 'detached' });
  await go('/routing');
  assert.equal(await routeRows.count(), 1);
  assert.equal(await firstName(), '拦截广告');
  await page.setViewportSize({ width: 1360, height: 800 });
  console.log(
    'Routes: drag, ordered matches, ports, node, subscription, website, IP, custom exit, mobile editing and reset passed',
  );
  const openNodeCycle = async () => {
    await go('/nodes');
    await click('main .om-click-name');
    await click('#node-editor-form details:has(#node-quota) summary');
  };
  await openNodeCycle();
  await click('.om-node-cycle [role=switch]');
  await click('.om-node-days [data-days="7"]');
  await page.fill('#cycle-max', '4');
  await page.fill('#node-quota', '12.5');
  const nextDate = await page.locator('.om-node-cycle .om-cycle-preview').innerText();
  await click('[form=node-editor-form]');
  await page.locator('#node-editor-form').waitFor({ state: 'hidden' });
  await openNodeCycle();
  assert.equal(await page.inputValue('#cycle-days'), '7');
  assert.equal(await page.inputValue('#cycle-max'), '4');
  assert.equal(await page.inputValue('#node-quota'), '12.5');
  assert.equal(await page.locator('.om-node-cycle .om-cycle-preview').innerText(), nextDate);
  await page.keyboard.press('Escape');
  console.log('Node period, quota and next date persisted after a reload');
  await go('/settings?tab=security');
  await page.getByRole('button', { name: '新建 Key' }).click();
  await page.locator('#add-apikey-form input').first().fill('Read key');
  assert.equal(await page.locator('#add-apikey-form .om-select').getAttribute('value'), 'read');
  await page.fill('#key-expiry', end);
  await click('[form=add-apikey-form]');
  await page.getByRole('button', { name: '复制并关闭' }).waitFor();
  await page.locator('dialog[open] > div:first-child button').click();
  await page.locator('dialog[open]').waitFor({ state: 'hidden' });
  const sw = page.getByRole('switch', { name: 'Read key' });
  await sw.click();
  await page.locator('[role=switch][aria-label="Read key"][aria-checked=false]').waitFor();
  await page.reload();
  assert.equal(await sw.getAttribute('aria-checked'), 'false');
  await go('/settings?tab=certs');
  await click('main .om-tab-actions button');
  await page.fill('#c-domain', 'invalid-domain');
  const reply = page.waitForResponse((r) => r.url().endsWith('/certs') && r.request().method() === 'POST');
  await click('[form=issue-cert-form]');
  assert.equal((await reply).status(), 400);
  assert(await page.locator('#issue-cert-form').isVisible());
  await page.locator('dialog[open]').evaluate((dialog) => dialog.close());
  await page.locator('.om-account-logout:visible').click();
  await page.locator('#resume-preview').waitFor();
  await page.reload();
  await page.locator('#resume-preview').waitFor();
  assert.equal(await page.locator('.om-sidebar-content').count(), 0);
  await click('#resume-preview');
  await page.locator('.om-side-footer:visible').waitFor();
  assert.deepEqual(errors, []);
}
(async () => {
  const bin = path.resolve(
    process.argv[2] ||
      path.join(
        __dirname,
        '../../bin',
        process.platform === 'win32'
          ? 'openmili-panel.exe'
          : 'openmili-panel-linux-' +
              { x64: 'amd64', arm64: 'arm64', ia32: '386', arm: 'armv7' }[process.arch],
      ),
  );
  await fs.access(bin);
  const port = await freePort(),
    origin = 'http://127.0.0.1:' + port;
  const parent = await fs.realpath(os.tmpdir()),
    dir = await fs.mkdtemp(path.join(parent, 'openmili-check-'));
  const env = Object.fromEntries(
    Object.entries(process.env).filter(([key]) => !key.toUpperCase().startsWith('OPENMILI_')),
  );
  const server = spawn(
    bin,
    [
      '--listen',
      '127.0.0.1:' + port,
      '--dev-no-auth',
      '--data-dir',
      dir,
      '--singbox-bin',
      path.join(dir, 'no-runtime'),
    ],
    { cwd: dir, env, windowsHide: true, stdio: 'ignore' },
  );
  let browser;
  try {
    await once(server, 'spawn');
    for (let i = 0; i < 80; i++) {
      if (server.exitCode !== null) throw Error('Preview exited');
      const id = await fs.readFile(path.join(dir, 'openmili-panel.pid'), 'utf8').catch(() => '');
      if (
        Number(id) === server.pid &&
        (await fetch(origin + '/api/v1/health')
          .then((r) => r.ok)
          .catch(() => false))
      )
        break;
      if (i === 79) throw Error('Preview not ready');
      await delay(100);
    }
    browser = await chromium.launch({
      ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' }),
      headless: true,
      ignoreDefaultArgs: ['--hide-scrollbars'],
    });
    await check(browser, origin);
    console.log('Management workflow passed');
  } finally {
    await browser?.close();
    if (server.pid && server.exitCode === null && server.signalCode === null) {
      const exited = once(server, 'exit');
      server.kill();
      await exited;
    }
    const safe = await fs.realpath(dir);
    assert.equal(path.dirname(safe), parent);
    assert.equal(safe, dir);
    assert(path.basename(safe).startsWith('openmili-check-'));
    await fs.rm(safe, { recursive: true, force: true, maxRetries: 3 });
  }
})();
