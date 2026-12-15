// pnpm --dir web test:sidebar [path-to-panel-binary]
// Starts a separate loopback-only panel. Never uses a running installation's database.
const assert = require('node:assert/strict');
const { chromium } = require('playwright-core');
const { spawn, spawnSync } = require('node:child_process');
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
async function check(browser, origin, password) {
  const out = process.argv[3];
  for (const [width, height, theme] of [
    [1088, 848, 'dark'],
    [390, 820, 'light'],
    [1024, 600, 'light'],
    [320, 560, 'dark'],
  ]) {
    const mobile = width < 1024;
    const p = await browser.newPage({
      locale: 'zh-CN',
      viewport: { width, height },
      isMobile: mobile,
      hasTouch: mobile,
      colorScheme: theme,
    });
    const errors = [];
    p.on('pageerror', (e) => errors.push(e.message));
    p.setDefaultTimeout(6000);
    await p.addInitScript(() => localStorage.setItem('openmili-locale', 'zh-CN'));
    // Keep local machine names and IP addresses out of documentation screenshots.
    if (out) {
      await p.routeWebSocket('**/api/v1/telemetry', () => {});
      await p.route('**/api/v1/bootstrap', async (route) => {
        const response = await route.fetch();
        if (!response.ok()) return route.fulfill({ response });
        const json = await response.json();
        Object.assign(json.host, {
          hostname: 'Demo-PC', publicIPv4: '192.0.2.10', publicIPv6: '2001:db8::10',
          cpuPercent: 16, memUsedMB: 2048, memTotalMB: 8192, diskUsedGB: 25, diskTotalGB: 100,
        });
        return route.fulfill({ response, json });
      });
    }
    const open = async () => {
      if (mobile) await p.locator('header .om-menu').click();
      await p.locator('.om-side-footer:visible').waitFor();
    };
    try {
      const status = await (await p.request.get(origin + '/api/v1/auth/status')).json();
      assert(status.authRequired && !status.authenticated);
      await p.goto(origin + status.webPath);
      const brand = p.locator('.om-login .om-wordmark:visible');
      await brand.waitFor();
      assert.equal(await brand.locator('.om-brand-name').innerText(), 'Mili-UI');
      assert.equal(await brand.locator('small').innerText(), '米粒 sing-box 面板');
      assert.equal(await p.title(), 'Mili-UI · 米粒 sing-box 面板');
      if (out) await p.screenshot({ path: path.join(out, 'login-' + width + '.png'), animations: 'disabled' });
      assert.equal(await p.inputValue('#login-user'), '');
      assert.equal(await p.getAttribute('#login-user', 'placeholder'), '请输入安装时的账号');
      assert(await p.locator('#login-user').evaluate((field) => {
        const style = getComputedStyle(field);
        const ctx = document.createElement('canvas').getContext('2d');
        ctx.font = style.font;
        return ctx.measureText(field.placeholder).width <= field.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
      }), 'Account hint is clipped');
      await p.fill('#login-user', 'mili_test42');
      await p.fill('#login-pass', password);
      await p.locator('.om-login-form button[type=submit]').click();
      await p.locator('main .om-tab').first().waitFor();
      const first = p.getByRole('button', { name: '创建首个节点' });
      await first.waitFor();
      assert.equal(await p.locator('.om-quick-actions').count(), 0);
      assert.equal(await p.getByRole('button', { name: '新建订阅' }).count(), 0);
      assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
      if (out) await p.screenshot({path: path.join(out, 'first-' + width + '.png'), animations: 'disabled'});
      await first.click();
      await p.locator('dialog[open] #node-editor-form').waitFor();
      await p.keyboard.press('Escape');
      await p.locator('dialog[open]').waitFor({ state: 'hidden' });
      await p.goto(origin + '/subscriptions?action=new');
      await p.getByRole('link', { name: '创建首个节点' }).waitFor();
      assert.equal(await p.locator('dialog[open]').count(), 0);
      const empty = await (await p.request.get(origin + '/api/v1/bootstrap')).json();
      assert.deepEqual(empty.nodes, []);
      assert.deepEqual(empty.subscriptions, []);
      await p.goto(origin + '/');
      await first.waitFor();
      // The last viewport is the last user of this disposable panel. Exercise
      // both explicit creates without adding data to the previous empty checks.
      if (width === 320) {
        await first.click();
        await p.locator('dialog[open] #node-remark').fill('Test node');
        await p.locator('button[form="node-editor-form"]').click();
        await p.locator('dialog[open] .om-share').waitFor();
        await p.keyboard.press('Escape');
        const afterNode = await (await p.request.get(origin + '/api/v1/bootstrap')).json();
        assert.equal(afterNode.nodes.length, 1);
        assert.equal(afterNode.subscriptions.length, 0);
        await p.goto(origin + '/');
        await p.getByRole('button', { name: '新建订阅', exact: true }).click();
        await p.locator('dialog[open] #sub-name').fill('Test subscription');
        await p.locator('button[form="sub-editor-form"]').click();
        await p.locator('dialog[open] .om-share').waitFor();
        const afterSub = await (await p.request.get(origin + '/api/v1/bootstrap')).json();
        assert.equal(afterSub.subscriptions.length, 1);
        assert.deepEqual(afterSub.subscriptions[0].nodeIds, [afterNode.nodes[0].id]);
        await p.keyboard.press('Escape');
        await p.goto(origin + '/');
        await p.locator('.om-quick-entry').first().waitFor();
      }
      await open();
      const wordmark = p.locator('.om-sidebar-brand .om-wordmark:visible');
      assert.equal(await wordmark.innerText(), 'Mili-UI');
      assert.equal(await wordmark.getAttribute('title'), 'Mili-sing-box-ui');
      const card = p.locator('.om-side-footer:visible');
      assert.equal(await p.locator('.om-sidebar-content .om-host-button').count(), 1);
      assert.equal(await p.locator('.om-sidebar-content > .om-host-button').count(), 0);
      assert.equal(await card.locator('.om-mini-row').count(), 3);
      assert.equal(await card.locator('.om-side-account').count(), 1);
      assert.equal(await card.locator('.om-account-open strong').innerText(), 'mili_test42');
      assert(
        await card.evaluate(
          (el) => el.previousElementSibling.tagName === 'NAV' && el.scrollWidth <= el.clientWidth + 1,
        ),
      );
      await card.locator('.om-mini-row').first().click();
      await p.locator('dialog[open] #choose-core-version').waitFor();
      await p.keyboard.press('Escape');
      await p.locator('.om-update-box').waitFor({ state: 'hidden' });
      await open();
      await card.locator('.om-account-open').click();
      await p.waitForURL('**/settings?tab=security');
      await p.locator('main .om-tab').first().waitFor();
      await open();
      await p.evaluate(() => document.fonts.ready);
      const position = await card.evaluate((el) => {
        const box = el.getBoundingClientRect();
        return {
          bottom: window.innerHeight - box.bottom,
          scroll: el.closest('aside').scrollHeight - window.innerHeight,
          top: box.top,
          nav: el.previousElementSibling.getBoundingClientRect().bottom,
        };
      });
      assert(position.top > position.nav, 'account card covers navigation');
      if (height >= 600) assert(position.bottom >= 0 && position.bottom <= 26, JSON.stringify(position));
      if (out) {
        assert((await card.innerText()).includes('Demo-PC'), 'screenshots require a sample hostname');
        if (width === 1088)
          await card
            .locator('.om-mini-row')
            .first()
            .locator('span')
            .last()
            .filter({ hasText: '%' })
            .waitFor({ timeout: 3500 })
            .catch(() => {});
        await p.screenshot({ path: path.join(out, 'sidebar-' + width + '.png'), animations: 'disabled' });
        await card.screenshot({ path: path.join(out, 'card-' + width + '.png'), animations: 'disabled' });
      }
      const act = card.getByRole('button', { name: '退出登录', exact: true });
      const logout = p.waitForResponse(
        (r) => r.url().endsWith('/auth/logout') && r.request().method() === 'POST',
      );
      await act.click();
      assert.equal((await logout).status(), 200);
      await p.locator('#login-user').waitFor();
      assert.equal((await p.request.get(origin + '/api/v1/bootstrap')).status(), 401);
      await p.reload();
      await p.locator('#login-user').waitFor();
      assert.equal(await p.inputValue('#login-user'), '');
      assert.equal(await p.locator('.om-side-footer').count(), 0);
      assert.deepEqual(errors, []);
      console.log('Single footer, updates, account, login, logout and reload OK', width, height, position);
    } finally {
      await p.close();
    }
  }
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
  const password = require('node:crypto').randomBytes(18).toString('hex');
  const init = spawnSync(bin, ['--data-dir', dir, '--set-admin-stdin', 'mili_test42'], {
    input: password + '\n',
    cwd: dir,
    env,
    windowsHide: true,
    stdio: ['pipe', 'ignore', 'pipe'],
  });
  assert.equal(init.status, 0);
  const server = spawn(
    bin,
    ['--listen', '127.0.0.1:' + port, '--data-dir', dir, '--singbox-bin', path.join(dir, 'no-runtime')],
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
    await check(browser, origin, password);
    console.log('Sidebar workflow passed');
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
