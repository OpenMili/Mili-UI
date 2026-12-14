import type { CycleResetPolicy } from '@/types/panel';
import { addDays } from './subscriptionPolicy';

export function cycleDraft(cycle?: CycleResetPolicy) {
  return {
    enabled: cycle?.enabled ?? false,
    interval: String(cycle?.intervalDays || 30),
    total: String(cycle?.maxCycles || 0),
    reset: cycle?.intervalDays ? cycle.resetTrafficOnCycle : true,
  };
}
export type CycleDraft = ReturnType<typeof cycleDraft>;

// Blank input is a valid editing state, but must never become an unlimited policy on save.
export function evaluateCycle(
  draft: CycleDraft,
  quota: string,
  previous: CycleResetPolicy | undefined,
  today: string,
) {
  const days = Number(draft.interval);
  const total = Number(draft.total);
  const same = Boolean(previous?.enabled && previous.intervalDays === days);
  const current = same ? previous!.currentCycle || 1 : 1;
  const badQuota = quota.trim() === '' || !Number.isFinite(Number(quota)) || Number(quota) < 0;
  const badInterval =
    draft.enabled &&
    (!draft.interval ||
      !Number.isInteger(days) ||
      days < 1 ||
      days > 3650 ||
      !draft.total ||
      !Number.isInteger(total) ||
      total < 0 ||
      total > 10000);
  const badTotal = draft.enabled && total > 0 && total < current;
  const valid = !badQuota && !badInterval && !badTotal;
  const next = draft.enabled && valid ? (same && previous?.nextResetAt) || addDays(today, days) : null;
  const policy: CycleResetPolicy = {
    enabled: draft.enabled,
    intervalDays: draft.enabled ? days : 30,
    maxCycles: draft.enabled ? total : 0,
    resetTrafficOnCycle: draft.reset,
    currentCycle: draft.enabled ? current : 1,
    nextResetAt: next,
  };
  return {
    policy,
    valid,
    badQuota,
    badInterval,
    badTotal,
    restarting: previous?.enabled && draft.enabled && !same,
  };
}
