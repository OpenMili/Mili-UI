import { usePanel } from '@/context/PanelContext';
import { lastDay } from '@/lib/subscriptionPolicy';
import type { CycleDraft, evaluateCycle } from '@/lib/cyclePolicy';
import { CollapsiblePanel, Field, Switch } from './primitives';

export function SubscriptionCycle({
  draft,
  change,
  quota,
  setQuota,
  result,
  expiresAt,
}: {
  draft: CycleDraft;
  change: (v: CycleDraft) => void;
  quota: string;
  setQuota: (v: string) => void;
  result: ReturnType<typeof evaluateCycle>;
  expiresAt: string;
}) {
  const { t } = usePanel();
  const { policy, valid, badQuota, badInterval, badTotal, restarting } = result;
  const end = lastDay({ cyclePolicy: policy, expiresAt });
  const next = policy.nextResetAt;
  const cap = Number(quota) > 0 ? quota + ' GB' : t('common.unlimited');
  const summary = valid
    ? cap + (draft.enabled ? ' · ' + draft.interval + ' ' + t('common.days') : '')
    : t('plus.invalidPolicy');
  return (
    <CollapsiblePanel title={t('subs.panelCycle')} summaryMeta={summary}>
      <div className="om-cycle">
        <div className="om-cycle-pair">
          <Field id="sub-quota" label={t('plus.trafficCap')}>
            <div className="om-cycle-unit">
              <input
                id="sub-quota"
                type="number"
                inputMode="decimal"
                step="any"
                min="0"
                required
                value={quota}
                onChange={(e) => setQuota(e.target.value)}
                aria-describedby="sub-quota-help"
                className="om-input tabular-nums"
              />
              <span>GB</span>
            </div>
          </Field>
          <div className="om-cycle-switch">
            <span>{t('subs.cycleToggle')}</span>
            <Switch
              checked={draft.enabled}
              onChange={(enabled) => change({ ...draft, enabled })}
              label={t('subs.cycleToggle')}
            />
          </div>
        </div>
        <p id="sub-quota-help" className={badQuota ? 'text-danger' : 'text-ink-muted'}>
          {t(badQuota ? 'plus.quotaInvalid' : 'plus.trafficZero')}
        </p>
        {draft.enabled && (
          <div className="om-cycle-options">
            <div className="om-cycle-pair">
              <Field id="sub-days" label={t('plus.cycleDays')}>
                <input
                  className="om-input tabular-nums"
                  id="sub-days"
                  type="number"
                  inputMode="numeric"
                  required
                  min="1"
                  max="3650"
                  step="1"
                  value={draft.interval}
                  onChange={(e) => change({ ...draft, interval: e.target.value })}
                />
              </Field>
              <Field id="sub-max-cycles" label={t('plus.cycleTotal')}>
                <input
                  className="om-input tabular-nums"
                  id="sub-max-cycles"
                  type="number"
                  inputMode="numeric"
                  required
                  min="0"
                  max="10000"
                  step="1"
                  value={draft.total}
                  onChange={(e) => change({ ...draft, total: e.target.value })}
                />
              </Field>
            </div>
            {badInterval || badTotal ? (
              <p role="alert" className="text-danger">
                {badInterval ? t('plus.cycleInvalid') : t('plus.cycleMin', { count: policy.currentCycle })}
              </p>
            ) : (
              <p className="text-ink-muted">{t('plus.cycleZero')}</p>
            )}
            <div className="om-cycle-switch">
              <span>{t('plus.cycleReset')}</span>
              <Switch
                checked={draft.reset}
                onChange={(reset) => change({ ...draft, reset })}
                label={t('plus.cycleReset')}
              />
            </div>
            {restarting && valid && <p className="text-warning">{t('plus.cycleRestart')}</p>}
            {next && (
              <div className="om-cycle-preview" role="status">
                {(!end || next <= end) && <span>{t('plus.cycleStart', { date: next })}</span>}
                {end && <span>{t('plus.cycleUntil', { date: end })}</span>}
              </div>
            )}
          </div>
        )}
      </div>
    </CollapsiblePanel>
  );
}
