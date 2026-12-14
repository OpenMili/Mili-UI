// Never initiate a real update or write to the local panel. The isolated
// mode runs the production frontend with the project's sample data in CI.
const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
const path = require('node:path');
const isolated = process.argv[2] === '--isolated';
const origin = new URL(isolated ? 'http://127.0.0.1' : process.argv[2] || 'http://127.0.0.1:8080');
let fixture;
assert(['127.0.0.1', 'localhost', '[::1]'].includes(origin.hostname));
const out = process.argv[3];
async function verify(browser, width, locale, theme) {
  const lite = width === 390;
  const panelName = lite ? 'Mili-UI Lite' : 'Mili-UI';
  const binary = lite ? 'openmili-panel-lite-linux-amd64' : 'openmili-panel-linux-amd64';
  const page = await browser.newPage({
    viewport: { width, height: 820 },
    isMobile: width < 600,
    locale,
    colorScheme: theme,
  });
  page.setDefaultTimeout(isolated ? 12000 : 5000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.addInitScript((lang) => localStorage.setItem('openmili-locale', lang), locale);
  let checks = 0,
    reads = 0,
    mode = 'available';
  const writes = [];
  let downloadReads = 0;
  let target = 'latest',
    unavailable = false,
    catalogs = 0;
  const choices = [];
  await page.routeWebSocket('**/api/v1/telemetry', () => {});
  await page.route('**/api/**', async (route) => {
    const req = route.request(),
      url = new URL(req.url());
    if (url.pathname.endsWith('/system/updates/downloads')) {
      assert.equal(req.method(), 'GET');
      downloadReads++;
      const version = target === 'latest' ? 'v1.10.0' : target === 'keep' ? 'v1.9.0' : 'v' + target;
      const base = 'https://github.com/SagerNet/sing-box';
      const name = 'sing-box-' + version.slice(1);
      const pkg = (platform) => ({
        platform,
        component: 'core',
        version,
        sha256: 'a'.repeat(64),
        url: base + '/releases/download/' + version + '/' + name + '-' + platform + '.tar.gz',
      });
      return route.fulfill({
        json: {
          platform: 'linux-arm64',
          mirror: 'https://mirror.example.test/',
          files: [
            pkg('linux-amd64'),
            pkg('linux-arm64'),
            { component: 'core', version, url: base + '/archive/refs/tags/' + version + '.zip' },
            {
              component: 'panel',
              version: 'v1.10.0',
              platform: 'linux-amd64',
              url: 'https://github.com/Example/Panel/releases/download/v1.10.0/' + binary,
              sha256: 'b'.repeat(64),
            },
            {
              component: 'panel',
              version: 'v1.10.0',
              platform: 'bad',
              url: 'javascript:void(0)',
              sha256: 'b'.repeat(64),
            },
          ],
        },
      });
    }
    if (url.pathname.endsWith('/system/updates/core/versions')) {
      assert.equal(req.method(), 'GET');
      catalogs++;
      const versions = Array.from({ length: 8 }, (_, i) => 'v1.9.' + (7 - i));
      return route.fulfill({
        json: unavailable
          ? { versions: [], problem: 'limited', arch: 'amd64' }
          : { versions: ['v1.10.0', ...versions, 'v1.8.1'], arch: 'amd64' },
      });
    }
    if (url.pathname.endsWith('/system/updates/core/target')) {
      assert.equal(req.method(), 'PUT');
      const next = req.postDataJSON().target;
      if (next === '1.2.3') return route.fulfill({ status: 422, json: { error: 'unpublished' } });
      choices.push(next);
      target = next;
      return route.fulfill({ json: { target } });
    }
    if (url.pathname.startsWith('/api/v1/system/updates')) {
      if (req.method() === 'POST') {
        assert.equal(url.pathname, '/api/v1/system/updates/check');
        checks++;
      } else reads++;
      const fresh = { state: 'current', current: '1.10.0', latest: 'v1.10.0' };
      const available = { state: 'available', current: 'v1.9.0', latest: 'v1.10.0' };
      const panel =
        mode === 'available' || mode === 'docker' || mode === 'compose'
          ? available
          : mode === 'partial'
            ? { ...fresh, state: 'error', problem: 'limited' }
            : fresh;
      const core = mode === 'current' ? fresh : available;
      return route.fulfill({
        json: {
          panel,
          core,
          checking: false,
          coreTarget: target,
          checkedAt: '2026-12-13T04:30:00Z',
          repository: 'Example/Panel',
          edition: lite ? 'lite' : 'full',
          docker: mode === 'docker' ? 'managed' : mode === 'compose' ? 'external' : undefined,
          managed: !['docker', 'compose'].includes(mode),
          bundledCore: mode !== 'external',
        },
      });
    }
    if (req.method() !== 'GET') {
      writes.push(url.pathname);
      return route.abort();
    }
    if (isolated && url.pathname.endsWith('/auth/status')) {
      return route.fulfill({ json: { authenticated: true, authRequired: true, webPath: '/openmili' } });
    }
    if (!url.pathname.endsWith('/bootstrap')) return isolated ? route.fulfill({ json: [] }) : route.continue();
    const response = isolated ? undefined : await route.fetch();
    const json = response ? await response.json() : structuredClone(fixture);
    json.ruleSets = [
      { tag: 'geoip-cn', id: 'geo', enabled: true, url: 'https://rules.example.test/china.srs' },
      { tag: 'hidden', id: 'off', enabled: false, url: 'https://rules.example.test/other.srs' },
      { tag: 'unsafe', id: 'bad', enabled: true, url: 'javascript:void(0)' },
    ];
    Object.assign(json.host, {
      hostname: 'Demo-PC',
      coreBinaryFound: true,
      coreRunning: true,
      coreApplyStatus: 'applied',
      publicIPv4: '192.0.2.10',
      publicIPv6: '2001:db8::10',
      coreVersion: '1.9.0',
    });
    return route.fulfill({ response, json });
  });
  try {
    await page.goto(origin.href);
    await page.locator('main .om-tab').first().waitFor();
    if (width < 1024) await page.locator('header .om-menu').click();
    await page.locator('.om-host-button:visible .om-release-mark').waitFor();
    assert.equal(checks, 0);
    assert(reads >= 1);
    await page.locator('.om-host-button:visible').click();
    const box = page.locator('.om-update-box');
    await box.waitFor();
    const localizedTitle = locale.startsWith('zh') ? '米粒 sing-box 面板' : 'Mili-sing-box-ui';
    await page.waitForFunction((title) => document.title === title, 'Mili-UI · ' + localizedTitle);
    assert.equal(await box.locator('.om-release-product strong').first().innerText(), panelName);
    assert.equal(await box.locator('[data-state=available]').count(), 2);
    assert.equal(await box.locator('code').innerText(), 'mili update');
    assert.equal(await page.locator('.om-topbar .om-release-mark,.om-status').count(), 0);
    assert(await box.evaluate((el) => el.scrollWidth <= el.clientWidth));
    if (out)
      await page.screenshot({
        path: path.join(out, 'update-' + width + '-' + locale + '.png'),
        animations: 'disabled',
      });
    assert.equal(downloadReads, 0);
    const modal = page.locator('dialog[open]');
    assert.equal(
      await modal.locator('.om-machine,.om-host-address,.om-core-details,.om-core-exception').count(),
      0,
    );
    assert.equal(await modal.locator('button').count(), 5);
    if (locale === 'zh-CN') {
      assert.equal(await modal.locator('h1').innerText(), '版本更新');
      assert.doesNotMatch(
        await modal.innerText(),
        /网络设置|重载内核|重试|主机负载|处理器|IPv4|IPv6|内核日志|服务器状态|当前主机/,
      );
    }
    const download = box.locator('#download-file');
    const sources = box.locator('#download-sources');
    const selectDownload = async (id, i) => {
      await box.locator(id).click();
      await page.getByRole('option').nth(i).click();
    };
    await sources.click();
    await download.waitFor();
    assert.equal(downloadReads, 1);
    assert.match(await download.getAttribute('href'), /linux-arm64.tar.gz$/);
    assert.equal(await download.getAttribute('rel'), 'noopener noreferrer');
    assert.equal(await box.locator('.om-download-actions button').count(), 2);
    await selectDownload('#download-platform', 0);
    assert.match(await download.getAttribute('href'), /linux-amd64.tar.gz$/);
    await selectDownload('#download-mirror', 1);
    assert.match(
      await download.getAttribute('href'),
      /^https:\/\/mirror\.example\.test\/https:\/\/github\.com/,
    );
    await selectDownload('#download-artifact', 1);
    assert.match(await download.getAttribute('href'), /archive\/refs\/tags\/v1.10.0.zip$/);
    assert.equal(await box.locator('#download-platform').count(), 0);
    await selectDownload('#download-artifact', 2);
    assert.ok((await box.locator('#download-artifact').innerText()).includes(panelName));
    assert.ok((await download.getAttribute('href')).endsWith('/' + binary));
    await box.locator('#download-artifact').click();
    assert.equal(await page.getByRole('option').count(), 4);
    await page.getByRole('option').last().click();
    assert.equal(await download.getAttribute('href'), 'https://rules.example.test/china.srs');
    assert.equal(await box.locator('#download-mirror').count(), 0);
    assert(await modal.evaluate((el) => el.scrollWidth <= el.clientWidth + 1));
    await sources.click();
    assert.equal(await download.count(), 0);
    const open = box.locator('#choose-core-version');
    const select = box.locator('#core-version-select');
    const save = box.locator('#save-core-version');
    const pick = async (option) => {
      await select.click();
      const list = page.getByRole('listbox');
      await list.waitFor();
      if (typeof option === 'string') await list.getByText(option, { exact: true }).click();
      else await list.getByRole('option').nth(option).click();
    };
    const apply = async () => {
      await save.click();
      await open.waitFor();
    };
    assert.equal(catalogs, 0);
    await open.click();
    await select.click();
    await page.getByRole('option', { name: 'v1.9.7', exact: true }).waitFor();
    const bounds = await page.getByRole('listbox').boundingBox();
    assert(bounds.x >= 0 && bounds.x + bounds.width <= width + 1 && bounds.y + bounds.height <= 821);
    if (out)
      await page.screenshot({
        path: path.join(out, 'versions-' + width + '-' + locale + '.png'),
        animations: 'disabled',
      });
    await page.getByRole('option', { name: 'v1.9.7', exact: true }).click();
    assert.equal(await box.locator('.om-version-help strong').innerText(), 'v1.9.0 → v1.9.7');
    assert.deepEqual(choices, []);
    await apply();
    assert.deepEqual(await box.locator('code').allInnerTexts(), [
      'mili update core 1.9.7',
      'mili update panel',
    ]);
    await sources.click();
    await download.waitFor();
    assert.match(await download.getAttribute('href'), /v1.9.7\/sing-box-1.9.7-linux-arm64/);
    if (out)
      await page.screenshot({
        path: path.join(out, 'downloads-' + width + '-' + locale + '.png'),
        animations: 'disabled',
      });
    await open.click();
    assert.equal(await download.count(), 0);
    assert.equal(await select.getAttribute('value'), '1.9.7');
    await pick('v1.8.1');
    await box.locator('.om-version-help .text-warning').waitFor();
    await box.locator('.om-version-actions .om-btn').first().click();
    assert.equal(target, '1.9.7');
    await open.click();
    await pick(1);
    await apply();
    assert.equal(await box.locator('code').innerText(), 'mili update panel');
    unavailable = true;
    await open.click();
    await box.locator('.om-version-help .text-warning').waitFor();
    await pick(2);
    const manual = box.locator('#core-version-input');
    await manual.fill('1.14.0-rc.1');
    assert(await save.isDisabled());
    await manual.fill('1.2.3');
    await save.click();
    await box.getByRole('alert').waitFor();
    assert.equal(target, 'keep');
    await manual.fill('v1.9.2');
    await apply();
    assert.deepEqual(await box.locator('code').allInnerTexts(), [
      'mili update core 1.9.2',
      'mili update panel',
    ]);
    unavailable = false;
    await open.click();
    await pick(0);
    await apply();
    assert.deepEqual(choices, ['1.9.7', 'keep', '1.9.2', 'latest']);
    assert.equal(await box.locator('code').innerText(), 'mili update');
    assert(await box.evaluate((el) => el.scrollWidth <= el.clientWidth));
    for (const status of ['partial', 'external', 'current']) {
      mode = status;
      const done = page.waitForResponse(
        (r) => r.request().method() === 'POST' && r.url().endsWith('updates/check'),
      );
      await page.locator('#check-updates').click();
      await done;
      await page.locator('#check-updates:enabled').waitFor();
      if (mode === 'partial') {
        await box.locator('[data-state=error]').waitFor();
        assert.equal(await box.locator('code').innerText(), 'mili update core');
      } else if (mode === 'external') {
        await box.locator('code').waitFor({ state: 'detached' });
        assert.equal(await box.locator('[data-state=available]').count(), 1);
      } else {
        await box.locator('[data-state=current]').nth(1).waitFor();
        assert.equal(await page.locator('.om-release-mark').count(), 0);
        await open.click();
        await pick('v1.9.7');
        await apply();
        assert.equal(await box.locator('code').innerText(), 'mili update core 1.9.7');
        assert(await box.evaluate((el) => el.scrollWidth <= el.clientWidth));
      }
    }
    for (const kind of ['docker', 'compose']) {
      mode = kind;
      const done = page.waitForResponse((r) => r.url().endsWith('updates/check'));
      await box.locator('#check-updates').click();
      await done;
      await box.locator('#check-updates:enabled').waitFor();
      await box.locator('.om-release-note').filter({ hasText: 'Docker' }).waitFor();
      assert.equal(await box.locator('#choose-core-version').count(), 0);
      assert.deepEqual(await box.locator('code').allInnerTexts(), kind === 'docker' ? ['mili-docker update'] : []);
    }
    assert.equal(checks, 5);
    assert.deepEqual(writes, []);
    assert.deepEqual(errors, []);
    console.log(
      'Update-only dialog, sources, checksums, pinned versions, rollback warning, no installs:',
      width,
      locale,
    );
  } finally {
    await page.close();
  }
}
(async () => {
  let server, browser;
  try {
    if (isolated) {
      const data = await import('../src/data/mockData.ts');
      fixture = {
        host: data.initialHostStatus, settings: data.initialSettings, vpngate: data.initialVpnGateConfig,
        warp: data.initialWarpConfig, outbounds: data.initialOutbounds,
      };
      const { preview } = await import('vite');
      server = await preview({
        configFile: false, root: path.resolve(__dirname, '..'),
        preview: { host: '127.0.0.1', port: 0 },
      });
      origin.port = String(server.httpServer.address().port);
    }
    browser = await chromium.launch({
      ...(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' }),
      headless: true,
    });
    for (const [w, l, t] of [
      [1280, 'zh-CN', 'dark'],
      [390, 'zh-CN', 'light'],
      [320, 'ru-RU', 'dark'],
      [390, 'ja-JP', 'light'],
      [1024, 'en-US', 'light'],
      [390, 'zh-TW', 'light'],
    ])
      await verify(browser, w, l, t);
  } finally {
    await browser?.close();
    await server?.close();
  }
})();
