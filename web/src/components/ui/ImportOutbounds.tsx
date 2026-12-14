import { useState } from 'react';
import { apiClient } from '@/lib/apiClient';
import { usePanel } from '@/context/PanelContext';
import type { OutboundKind, OutboundItem } from '@/types/panel';
import { randomHex } from '@/lib/utils';
import { useEditorSave } from '@/lib/useEditorSave';
import { Button, NativeModal } from './primitives';

export function parseProxyUri(raw: string): {
  kind: OutboundKind;
  server: string;
  name?: string;
  username?: string;
  password?: string;
  uuid?: string;
  sni?: string;
} | null {
  if (!raw.trim()) return null;
  try {
    const u = new URL(raw.trim().replace(/^socks:\/\//i, 'socks5://'));
    const scheme = u.protocol.replace(':', '').toLowerCase();
    if (
      !u.hostname ||
      (u.pathname && u.pathname !== '/') ||
      u.searchParams.get('security') === 'reality' ||
      (u.searchParams.has('type') && u.searchParams.get('type') !== 'tcp')
    )
      return null;
    const host = u.hostname;
    const server =
      host + ':' + (u.port || (scheme.startsWith('socks') ? '1080' : scheme === 'http' ? '80' : '443'));
    const remark = u.hash ? decodeURIComponent(u.hash.slice(1)) : '';
    const sni =
      u.searchParams.get('sni') ||
      u.searchParams.get('peer') ||
      (u.searchParams.get('security') === 'tls' ? u.hostname : '');
    if (scheme === 'vless' && (!u.username || u.searchParams.has('flow'))) return null;
    if (['trojan', 'hy2', 'hysteria2'].includes(scheme) && !u.username) return null;
    if (scheme === 'socks5' || scheme === 'socks5h')
      return {
        kind: 'socks5',
        server,
        name: remark || `SOCKS5 ${u.hostname}`,
        username: decodeURIComponent(u.username || ''),
        password: decodeURIComponent(u.password || ''),
      };
    if (scheme === 'http' || scheme === 'https')
      return {
        kind: 'http',
        server,
        name: remark || `HTTP ${u.hostname}`,
        username: decodeURIComponent(u.username || ''),
        password: decodeURIComponent(u.password || ''),
        sni: scheme === 'https' ? sni || u.hostname : '',
      };
    if (scheme === 'vless')
      return {
        kind: 'vless',
        server,
        name: remark || `VLESS ${u.hostname}`,
        uuid: decodeURIComponent(u.username || ''),
        sni,
      };
    if (scheme === 'trojan')
      return {
        kind: 'trojan',
        server,
        name: remark || `Trojan ${u.hostname}`,
        password: decodeURIComponent(u.username || ''),
        sni,
      };
    if (scheme === 'hysteria2' || scheme === 'hy2')
      return {
        kind: 'hysteria2',
        server,
        name: remark || `HY2 ${u.hostname}`,
        password: decodeURIComponent(u.username || ''),
        sni,
      };
    return null;
  } catch {
    return null;
  }
}

function decodeList(raw: string) {
  let value = raw.trim();
  if (!value.includes('://')) {
    try {
      value = new TextDecoder().decode(
        Uint8Array.from(atob(value.replace(/-/g, '+').replace(/_/g, '/')), (s) => s.charCodeAt(0)),
      );
    } catch {
      return [];
    }
  }
  return value
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);
}
export function ImportOutbounds({ onClose, onImported }: { onClose: () => void; onImported: () => void }) {
  const { outbounds, t, refreshBootstrap, pushToast } = usePanel();
  const [input, setInput] = useState('');
  const [rows, setRows] = useState<Partial<OutboundItem>[]>([]);
  const [skipped, setSkipped] = useState(0);
  const [disabled, setDisabled] = useState<string[]>([]);
  const editor = useEditorSave();
  const selected = rows.filter((row) => !disabled.includes(row.tag!));
  async function preview() {
    const raw = input.trim();
    const source =
      /^https:\/\/[^\s]+$/i.test(raw) && !new URL(raw).username
        ? (await apiClient.outboundPreview(raw)).content
        : raw;
    const lines = decodeList(source);
    const result: Partial<OutboundItem>[] = [];
    const key = (o: Partial<OutboundItem>) =>
      [
        o.kind,
        o.server,
        o.credentials?.username,
        o.credentials?.uuid,
        o.credentials?.sni,
        o.credentials?.password,
      ].join('|');
    const seen = new Set(outbounds.map(key));
    for (const line of lines) {
      if (result.length >= 100) break;
      const parsed = parseProxyUri(line);
      if (!parsed) continue;
      const { name, kind, server, ...credentials } = parsed;
      const row = {
        name,
        kind,
        server,
        credentials,
        tag: kind + '-' + randomHex(6),
        region: 'EXT',
        countryCode: 'EXT',
      };
      if (seen.has(key(row))) continue;
      seen.add(key(row));
      result.push(row);
    }
    setDisabled([]);
    setSkipped(lines.length - result.length);
    setRows(result);
    if (!result.length) editor.setError(t('outbounds.pasteUriErr'));
  }
  return (
    <NativeModal
      open
      title={t('outbounds.importSubBtn')}
      dismissible={!editor.saving}
      onClose={onClose}
      footer={
        <>
          <Button disabled={editor.saving} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          {rows.length ? (
            <Button
              variant="primary"
              disabled={editor.saving || !selected.length}
              onClick={() =>
                void editor.submit(
                  () => apiClient.importOutbounds(selected),
                  onImported,
                  () => {
                    void refreshBootstrap();
                    pushToast({
                      tone: 'success',
                      title: t('common.import'),
                      detail: String(selected.length),
                    });
                  },
                )
              }
            >
              {t('common.import')} · {selected.length}
            </Button>
          ) : (
            <Button
              variant="primary"
              disabled={!input.trim() || editor.saving}
              onClick={() => void editor.submit(preview, () => {})}
            >
              {editor.saving ? '…' : t('plus.preview')}
            </Button>
          )}
        </>
      }
    >
      <div className="space-y-3">
        <p className="text-sm text-ink-secondary">{t('plus.listHelp')}</p>
        <textarea
          id="import-source"
          className="om-input"
          rows={4}
          spellCheck={false}
          autoComplete="off"
          aria-label={t('outbounds.importSubBtn')}
          value={input}
          disabled={editor.saving}
          onChange={(e) => {
            setInput(e.target.value);
            setRows([]);
            setSkipped(0);
            editor.setError('');
          }}
        />
        {skipped > 0 && <p className="text-warning text-xs">{t('plus.skip', { count: skipped })}</p>}
        {editor.error && (
          <p role="alert" className="text-danger text-sm">
            {editor.error}
          </p>
        )}
        {rows.map((item) => (
          <label key={item.tag} className="flex gap-2 items-center p-3 bg-muted rounded-xl text-sm break-all">
            <input
              type="checkbox"
              checked={!disabled.includes(item.tag!)}
              onChange={(e) =>
                setDisabled(
                  e.target.checked ? disabled.filter((tag) => tag !== item.tag) : [...disabled, item.tag!],
                )
              }
            />
            {item.name}
            <span className="ml-auto text-ink-muted text-xs">{item.server}</span>
          </label>
        ))}
      </div>
    </NativeModal>
  );
}
