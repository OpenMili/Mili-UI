import { usePanel } from '@/context/PanelContext';
import type { CycleDraft, evaluateCycle } from '@/lib/cyclePolicy';
import { addDays } from '@/lib/subscriptionPolicy';
import { Field, Switch } from './primitives';

export function NodeCycle({
  draft,
  change,
  result,
}: {
  draft: CycleDraft;
  change: (next: CycleDraft) => void;
  result: ReturnType<typeof evaluateCycle>;
}) {
  const { t } = usePanel();
  const { policy, valid, badInterval, badTotal, restarting } = result;
  const next = policy.nextResetAt;
  const last = policy.maxCycles > 0 && policy.currentCycle === policy.maxCycles;
  return (
    <div className="om-cycle om-node-cycle">
      <div className="om-cycle-switch">
        <span>{t('nodes.autoCycleSwitch')}</span>
        <Switch
          checked={draft.enabled}
          onChange={(enabled) => change({ ...draft, enabled })}
          label={t('nodes.autoCycleSwitch')}
        />
      </div>
      {draft.enabled && (
        <>
          <div className="om-node-period">
            <Field id="cycle-days" label={t('plus.cycleDays')}>
              <div className="om-node-days">
                <input
                  id="cycle-days"
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={3650}
                  step={1}
                  required
                  value={draft.interval}
                  aria-describedby="cycle-hint"
                  onChange={(e) => change({ ...draft, interval: e.target.value })}
                  className="om-input tabular-nums"
                />
                {[7, 30].map((days) => (
                  <button
                    type="button"
                    key={days}
                    data-days={days}
                    aria-pressed={Number(draft.interval) === days}
                    onClick={() => change({ ...draft, interval: String(days) })}
                  >
                    {days} {t('common.days')}
                  </button>
                ))}
              </div>
            </Field>
            <Field id="cycle-max" label={t('plus.cycleTotal')}>
              <input
                id="cycle-max"
                type="number"
                inputMode="numeric"
                min={0}
                max={10000}
                step={1}
                required
                value={draft.total}
                aria-describedby="cycle-hint"
                onChange={(e) => change({ ...draft, total: e.target.value })}
                className="om-input tabular-nums"
              />
            </Field>
          </div>
          {badInterval || badTotal ? (
            <p id="cycle-hint" role="alert" className="text-danger">
              {badInterval ? t('plus.cycleInvalid') : t('plus.cycleMin', { count: policy.currentCycle })}
            </p>
          ) : (
            <p id="cycle-hint" className="text-ink-muted">
              {t('plus.cycleZero')}
            </p>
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
              <span>
                {last
                  ? t('plus.cycleUntil', { date: addDays(next, -1) })
                  : t('plus.cycleStart', { date: next })}
              </span>
            </div>
          )}
        </>
      )}
    </div>
  );
}
