export function attachFormAriaSync(root: Document | HTMLElement = document): () => void {
  const supports = typeof CSS !== 'undefined' && CSS.supports('selector(:user-invalid)');
  const sync = (target: EventTarget | null) => {
    if (!(target instanceof HTMLElement) || !target.matches('input, select, textarea')) return;
    const invalid = supports ? target.matches(':user-invalid') : target.classList.contains('user-invalid-fallback');
    target.setAttribute('aria-invalid', String(invalid));
    const errId = target.dataset.error;
    if (!errId) return;
    const ids = (target.getAttribute('aria-describedby') || '').split(/\s+/).filter((i) => i && i !== errId);
    if (invalid) ids.push(errId);
    if (ids.length) target.setAttribute('aria-describedby', ids.join(' '));
    else target.removeAttribute('aria-describedby');
  };
  const onBlur = (e: Event) => {
    if (!supports && e.target instanceof HTMLInputElement) e.target.classList.toggle('user-invalid-fallback', !e.target.validity.valid);
    sync(e.target);
  };
  const onInput = (e: Event) => {
    if (e.target instanceof HTMLElement && e.target.hasAttribute('aria-invalid')) onBlur(e);
  };
  const onInvalid = (e: Event) => {
    if (e.target instanceof HTMLElement) {
      if (!supports) e.target.classList.add('user-invalid-fallback');
      sync(e.target);
    }
  };
  root.addEventListener('blur', onBlur, true);
  root.addEventListener('input', onInput, true);
  root.addEventListener('invalid', onInvalid, true);
  return () => {
    root.removeEventListener('blur', onBlur, true);
    root.removeEventListener('input', onInput, true);
    root.removeEventListener('invalid', onInvalid, true);
  };
}
