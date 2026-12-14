// Build this isolated preview without changing the panel's Vite entry or assets.
import { readFile, writeFile, mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { build } from 'vite';

const here = fileURLToPath(new URL('.', import.meta.url));
const output = resolve(here, '../../docs/concept');
const result = await build({
  configFile: false,
  root: here,
  publicDir: false,
  logLevel: 'error',
  esbuild: { jsx: 'automatic' },
  define: { 'process.env.NODE_ENV': '"production"' },
  build: {
    write: false,
    target: 'es2022',
    cssCodeSplit: false,
    assetsInlineLimit: 100000,
    rollupOptions: {
      input: resolve(here, 'Atlas.tsx'),
      output: { format: 'iife', inlineDynamicImports: true },
    },
  },
});
const files = result.output;
const script = files.find((file) => file.type === 'chunk').code;
const css = files.find((file) => file.fileName.endsWith('.css')).source;
const licenses = await Promise.all(
  [
    'assets/Manrope-LICENSE.txt',
    'assets/world-atlas-LICENSE.txt',
    '../node_modules/react/LICENSE',
    '../node_modules/react-dom/LICENSE',
    '../node_modules/@phosphor-icons/react/LICENSE',
    '../node_modules/qrcode.react/LICENSE',
  ].map(async (file) => file + '\n' + (await readFile(resolve(here, file), 'utf8'))),
);
const html = [
  '<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8">',
  '<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">',
  '<title>Mili-UI · 米粒 sing-box 面板 · Atlas 交互设计稿</title><link rel="icon" href="data:,">',
  '<style>',
  css,
  '</style></head><body><div id="root"></div>',
  '<script>',
  script.replace(/<\/script/gi, '<\\/script'),
  '</script>',
  '<!-- Land geometry: Natural Earth via world-atlas 2.0.2. Third-party licenses\n',
  licenses.join('\n\n').replaceAll('--', '- -'),
  '--></body></html>',
].join('');
await mkdir(output, { recursive: true });
await writeFile(resolve(output, 'index.html'), html);
console.log('Built standalone offline design at', output, html.length, 'bytes');
