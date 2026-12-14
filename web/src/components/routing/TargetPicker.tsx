import { useState } from 'react';
import { createPortal } from 'react-dom';
import { Plus } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { Button, NativeModal } from '@/components/ui/primitives';
import { useRuleLibrary, type RulePreset } from '@/components/ui/RuleLibrary';
import { ListFilter } from '@/components/ui/ListFilter';
import { SelectAll, toggleItems } from './SelectAll';

// Add only the conditions. A template's default outbound never overrides this rule.
export function TargetPicker({
  kind,
  values,
  append,
}: {
  kind: RulePreset['matchType'];
  values: string[];
  append: (values: string[]) => void;
}) {
  const { t } = usePanel();
  const groups = useRuleLibrary().filter((i) => i.matchType === kind && i.group !== 'safety');
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [picked, setPicked] = useState<string[]>([]);
  const options =
    kind === 'domain_suffix'
      ? groups.map((g) => ({ id: g.id, name: g.title, values: g.values }))
      : kind === 'port'
        ? [
            ['HTTP', '80'],
            ['HTTPS', '443'],
            ['DNS', '53'],
            ['SMTP', '25', '465', '587'],
            ['IMAP', '143', '993'],
            ['POP3', '110', '995'],
            ['NTP', '123'],
          ].map(([name, ...ports]) => ({ id: name, name, values: ports }))
        : [
            '10.0.0.0/8',
            '172.16.0.0/12',
            '192.168.0.0/16',
            'fc00::/7',
            '127.0.0.0/8',
            '::1/128',
            '169.254.0.0/16',
            'fe80::/10',
          ].map((v) => ({ id: v, name: v, values: [v] }));
  const title = t(
    kind === 'domain_suffix'
      ? 'route.chooseSites'
      : kind === 'port'
        ? 'route.choosePorts'
        : 'route.chooseNetworks',
  );
  const current = new Set(values);
  const added = (item: (typeof options)[number]) => item.values.every((v) => current.has(v));
  const visible = options.filter((o) =>
    [o.name, ...o.values].some((v) => v.toLowerCase().includes(query.trim().toLowerCase())),
  );
  const next = [
    ...new Set(
      options
        .filter((o) => picked.includes(o.id))
        .flatMap((o) => o.values)
        .filter((v) => !current.has(v)),
    ),
  ];
  function close() {
    setOpen(false);
    setPicked([]);
    setQuery('');
  }
  return (
    <>
      <button
        type="button"
        className="om-route-pick-targets"
        id="pick-route-targets"
        onClick={() => setOpen(true)}
      >
        <Plus size={14} weight="bold" />
        {title}
      </button>
      {open &&
        createPortal(
          <NativeModal
            open
            size="sm"
            title={title}
            subtitle={t('route.targetNote')}
            closeLabel={t('common.close')}
            onClose={close}
            footer={
              <>
                <Button onClick={close}>{t('common.cancel')}</Button>
                <Button
                  id="apply-route-targets"
                  variant="primary"
                  disabled={!next.length}
                  onClick={() => {
                    append(next);
                    close();
                  }}
                >
                  {t('route.useTargets')}
                  {picked.length > 0 ? ' · ' + picked.length : ''}
                </Button>
              </>
            }
          >
            <div className="om-target-picker">
              <ListFilter
                label={t('plus.presetSearch')}
                count={visible.length}
                total={options.length}
                value={query}
                change={setQuery}
              />
              <div className="om-source-tools">
                <span>{t('nodes.batchSelected', { count: picked.length })}</span>
                <SelectAll
                  visible={visible.filter((i) => !added(i)).map((i) => i.id)}
                  selected={picked}
                  onChange={setPicked}
                />
                <button type="button" disabled={!picked.length} onClick={() => setPicked([])}>
                  {t('subs.clearAll')}
                </button>
              </div>
              {visible.map((item) => (
                <label key={item.id} data-target={item.id} className="om-target-option">
                  <input
                    type="checkbox"
                    aria-label={item.name}
                    checked={added(item) || picked.includes(item.id)}
                    disabled={added(item)}
                    onChange={(e) => setPicked(toggleItems(picked, [item.id], e.target.checked))}
                  />
                  <span>
                    <strong>{item.name}</strong>
                    {kind !== 'ip_cidr' && <small>{item.values.join(', ')}</small>}
                  </span>
                </label>
              ))}
              {!visible.length && <div className="om-empty">{t('detail.noMatches')}</div>}
            </div>
          </NativeModal>,
          document.body,
        )}
    </>
  );
}
