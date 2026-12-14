import { useId, useLayoutEffect, type ReactNode } from 'react';
import { SubTabs, type SubTabItem } from '@/components/ui/primitives';

export function PageTabs<T extends string>({ items, value, onChange, ariaLabel, actions, children, tabClassName }: {
  items: SubTabItem<T>[];
  value: T;
  onChange: (next: T) => void;
  ariaLabel: string;
  actions?: ReactNode;
  tabClassName?: string;
  children: ReactNode;
}) {
  const id = useId();
  useLayoutEffect(() => {
    if (window.scrollY) window.scrollTo({ top: 0, behavior: 'instant' });
  }, [value]);
  return (
    <div className="om-page">
      <div className="om-tabbar">
        <SubTabs className={tabClassName} panelId={id} items={items} value={value} onChange={onChange} ariaLabel={ariaLabel} />
      </div>
      {actions && <div className="om-tab-actions">{actions}</div>}
      <div role="tabpanel" id={id} aria-labelledby={id + '-' + value} tabIndex={0} className="om-panel min-w-0 space-y-5">
        {children}
      </div>
    </div>
  );
}
