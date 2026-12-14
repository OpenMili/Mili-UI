import { useId, useLayoutEffect, useRef, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { DotsThree } from '@phosphor-icons/react';
import { useAnchoredPopup } from './useAnchoredPopup';

type Action = { label: string; icon: ReactNode; run: () => void; tone?: 'warning' | 'danger' };

export function ActionMenu({ label, actions }: { label: string; actions: Action[] }) {
  const id = useId();
  const { trigger, panel, host, show, hide } = useAnchoredPopup('end');
  const startAtEnd = useRef(false);
  const open = (last = false) => {
    startAtEnd.current = last;
    show();
  };
  useLayoutEffect(() => {
    if (!host) return;
    const items = panel.current?.querySelectorAll<HTMLButtonElement>('[role=menuitem]');
    items?.[startAtEnd.current ? items.length - 1 : 0]?.focus({ preventScroll: true });
  }, [host, panel]);
  return (
    <>
      <button
        type="button"
        className="om-more"
        ref={trigger}
        title={label}
        aria-label={label}
        aria-expanded={!!host}
        aria-haspopup="menu"
        aria-controls={host ? id : undefined}
        onClick={() => (host ? hide(true) : open())}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault();
            open(event.key === 'ArrowUp');
          }
        }}
      >
        <DotsThree size={19} weight="bold" aria-hidden="true" />
      </button>
      {host &&
        createPortal(
          <div
            className="om-popup om-actions"
            role="menu"
            ref={panel}
            id={id}
            aria-label={label}
            onKeyDown={(event) => {
              if (event.key === 'Tab') {
                hide(true);
                return;
              }
              const buttons = Array.from(
                event.currentTarget.querySelectorAll<HTMLButtonElement>('[role=menuitem]'),
              );
              const i = buttons.indexOf(document.activeElement as HTMLButtonElement);
              const next = {
                ArrowDown: (i + 1) % buttons.length,
                ArrowUp: (i + buttons.length - 1) % buttons.length,
                Home: 0,
                End: buttons.length - 1,
              }[event.key];
              if (next !== undefined) {
                event.preventDefault();
                buttons[next]?.focus();
              }
            }}
          >
            {actions.map((action) => (
              <button
                key={action.label}
                type="button"
                role="menuitem"
                data-tone={action.tone}
                tabIndex={-1}
                onClick={() => {
                  hide(true);
                  action.run();
                }}
              >
                {action.icon}
                {action.label}
              </button>
            ))}
          </div>,
          host,
        )}
    </>
  );
}
