import { useSearchParams } from 'react-router-dom';

// The URL is the single source of truth, including browser back/forward navigation.
export function usePageTab<const T extends string>(ids: readonly T[], key = 'tab') {
  const [params, setParams] = useSearchParams();
  const requested = params.get(key);
  const active = ids.find((id) => id === requested) ?? ids[0];
  const select = (id: T) => {
    if (id === active) return;
    const next = new URLSearchParams(params);
    if (id === ids[0]) next.delete(key);
    else next.set(key, id);
    setParams(next);
  };
  return [active, select] as const;
}
