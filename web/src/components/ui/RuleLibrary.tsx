import { useState } from 'react';
import { Briefcase, Code, FilmStrip, ArrowRight, ShieldCheck } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import type { RoutingRule, RoutingTier } from '@/types/panel';
import { ListFilter } from './ListFilter';
import { Button, NativeModal, Switch } from './primitives';
import { SelectAll, toggleItems } from '@/components/routing/SelectAll';

const groups = {
  safety: { name: 'plus.safetyGroup', icon: ShieldCheck },
  work: { name: 'plus.workGroup', icon: Briefcase },
  dev: { name: 'plus.devGroup', icon: Code },
  media: { name: 'plus.mediaGroup', icon: FilmStrip },
} as const;
type Group = keyof typeof groups;
export type RulePreset = {
  id: string;
  group: Group;
  title: string;
  matchType: 'domain_suffix' | 'ip_cidr' | 'port';
  values: string[];
  outbound: 'block' | 'direct';
};

// These are editable local match lists. Opening the library never writes routes or loads remote sets.
const domain = (group: Group, id: string, title: string, ...values: string[]): RulePreset => ({
  id,
  group,
  title,
  matchType: 'domain_suffix',
  values,
  outbound: 'direct',
});
const protection = (
  id: string,
  title: string,
  matchType: RulePreset['matchType'],
  ...values: string[]
): RulePreset => ({ id, group: 'safety', title, matchType, values, outbound: 'block' });
export function useRuleLibrary() {
  const { t } = usePanel();
  return [
    protection(
      'private',
      t('plus.lanRule'),
      'ip_cidr',
      '10.0.0.0/8',
      '172.16.0.0/12',
      '192.168.0.0/16',
      'fc00::/7',
    ),
    protection('loopback', t('plus.localRule'), 'ip_cidr', '127.0.0.0/8', '::1/128'),
    protection('local', t('plus.localLink'), 'ip_cidr', '169.254.0.0/16', 'fe80::/10'),
    protection('smtp', t('plus.smtpRule'), 'port', '25', '465', '587'),
    protection(
      'tracking',
      t('plus.trackingRule'),
      'domain_suffix',
      'doubleclick.net',
      'google-analytics.com',
      'googleadservices.com',
      'adservice.google.com',
    ),
    domain(
      'work',
      'office',
      'Microsoft 365',
      'office.com',
      'office365.com',
      'microsoftonline.com',
      'sharepoint.com',
      'teams.microsoft.com',
      'outlook.com',
    ),
    domain(
      'work',
      'workspace',
      'Google Workspace',
      'docs.google.com',
      'drive.google.com',
      'mail.google.com',
      'meet.google.com',
      'calendar.google.com',
    ),
    domain('work', 'zoom', 'Zoom', 'zoom.us', 'zoom.com', 'zoomcdn.net'),
    domain('work', 'slack', 'Slack', 'slack.com', 'slack-edge.com', 'slack-msgs.com', 'slack-files.com'),
    domain('dev', 'github', 'GitHub', 'github.com', 'githubusercontent.com', 'githubassets.com', 'ghcr.io'),
    domain('dev', 'gitlab', 'GitLab', 'gitlab.com', 'gitlab-static.net', 'gitlab.io'),
    domain('dev', 'docker', 'Docker Hub', 'docker.io', 'docker.com', 'dockerstatic.com'),
    domain('dev', 'npm', 'npm / Yarn', 'npmjs.org', 'npmjs.com', 'yarnpkg.com'),
    domain('dev', 'pypi', 'Python / PyPI', 'pypi.org', 'pythonhosted.org', 'python.org'),
    domain(
      'media',
      'youtube',
      'YouTube',
      'youtube.com',
      'youtu.be',
      'ytimg.com',
      'googlevideo.com',
      'youtube-nocookie.com',
    ),
    domain(
      'media',
      'netflix',
      'Netflix',
      'netflix.com',
      'nflxvideo.net',
      'nflximg.net',
      'nflxso.net',
      'nflxext.com',
    ),
    domain('media', 'spotify', 'Spotify', 'spotify.com', 'scdn.co', 'spotifycdn.com'),
    domain(
      'media',
      'steam',
      'Steam',
      'steampowered.com',
      'steamcommunity.com',
      'steamstatic.com',
      'steamcontent.com',
    ),
  ];
}
function normalized(values: string[]) {
  return JSON.stringify([...new Set(values.map((v) => v.trim().toLowerCase()))].sort());
}
export function sameRule(
  rules: RoutingRule[],
  draft: Pick<RoutingRule, 'tier' | 'targetIds' | 'matchType' | 'matchValues'>,
) {
  const scope = JSON.stringify([...draft.targetIds].sort());
  const wanted = normalized(draft.matchValues);
  return rules.find(
    (r) =>
      r.tier === draft.tier &&
      r.matchType === draft.matchType &&
      (draft.tier === 'global' || JSON.stringify([...(r.targetIds ?? [])].sort()) === scope) &&
      normalized(r.matchValues ?? []) === wanted,
  );
}
const matchNames = {
  ip_cidr: 'plus.routeNetworks',
  domain_suffix: 'plus.routeDomains',
  port: 'plus.routePorts',
} as const;
export function RuleLibrary({
  items,
  choose,
  close,
  initial,
  scope = 'global',
  targets = [],
}: {
  items: RulePreset[];
  scope?: RoutingTier;
  targets?: string[];
  choose: (items: RulePreset[]) => void;
  close: () => void;
  initial: string[];
}) {
  const { t, rules } = usePanel();
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState(initial);
  const picked = items.filter((item) => selected.includes(item.id));
  const q = search.trim().toLowerCase();
  const visible = items.filter((item) =>
    [item.title, ...item.values, t(groups[item.group].name), t(matchNames[item.matchType])].some((s) =>
      s.toLowerCase().includes(q),
    ),
  );
  return (
    <NativeModal
      open
      title={t('plus.library') + ' · ' + items.length}
      size="lg"
      closeLabel={t('common.close')}
      onClose={close}
      footer={
        <>
          <div className="om-route-picker-foot">
            <span role="status">{t('nodes.batchSelected', { count: picked.length })}</span>
            {picked.length > 0 && (
              <button type="button" onClick={() => setSelected([])}>
                {t('subs.clearAll')}
              </button>
            )}
          </div>
          <Button onClick={close}>{t('common.cancel')}</Button>
          <Button
            id="review-presets"
            variant="primary"
            disabled={!picked.length}
            onClick={() => choose(picked)}
          >
            {t('route.next')}
            <ArrowRight size={15} />
          </Button>
        </>
      }
    >
      <section className="om-library" aria-label={t('plus.library')}>
        <div className="om-library-tools">
          <ListFilter
            label={t('plus.presetSearch')}
            count={visible.length}
            total={items.length}
            value={search}
            change={setSearch}
          />
          <SelectAll visible={visible.map((item) => item.id)} selected={selected} onChange={setSelected} />
        </div>
        <p className="text-sm text-ink-muted">{t('route.pickHint')}</p>
        <div className="om-library-grid">
          {visible.map((item) => {
            const Icon = groups[item.group].icon;
            const added = sameRule(rules, {
              tier: scope,
              targetIds: targets,
              matchType: item.matchType,
              matchValues: item.values,
            });
            return (
              <label
                key={item.id}
                className="om-preset"
                data-preset={item.id}
                data-kind={item.group}
                data-selected={selected.includes(item.id)}
              >
                <span className="om-preset-icon">
                  <Icon size={19} weight="duotone" aria-hidden="true" />
                </span>
                <span className="min-w-0">
                  <strong>
                    {item.title}
                    {added && <em className="om-preset-added">{t('plus.addedPreset')}</em>}
                  </strong>
                  <small>
                    {t(matchNames[item.matchType])} · {item.values.length} ·{' '}
                    {t(item.outbound === 'block' ? 'plus.routeBlock' : 'detail.direct')}
                  </small>
                </span>
                <input
                  type="checkbox"
                  aria-label={item.title}
                  checked={selected.includes(item.id)}
                  onChange={(e) => setSelected(toggleItems(selected, [item.id], e.target.checked))}
                />
                <span className="om-preset-values" title={item.values.join(', ')}>
                  {item.values.join(' · ')}
                </span>
              </label>
            );
          })}
        </div>
        {!visible.length && (
          <div className="om-empty">
            <strong>{t('detail.noMatches')}</strong>
            <button
              type="button"
              className="text-accent text-sm"
              onClick={() => {
                setSearch('');
              }}
            >
              {t('ux.clearFilters')}
            </button>
          </div>
        )}
      </section>
    </NativeModal>
  );
}

export function PresetOptions({
  item,
  enabled,
  change,
}: {
  item: RulePreset;
  enabled: boolean;
  change: (value: boolean) => void;
}) {
  const { t } = usePanel();
  return (
    <div className="om-preset-review">
      <span>
        <small>{t('plus.routeSource')}</small>
        <strong>{item.title}</strong>
      </span>
      <div>
        <span>{t('plus.enablePreset')}</span>
        <Switch checked={enabled} label={t('plus.enablePreset')} onChange={change} />
      </div>
    </div>
  );
}
