(() => {
  const root = document.documentElement;
  const toggle = document.querySelector('[data-privacy-toggle]');
  const amounts = [...document.querySelectorAll('[data-privacy-amount], .stitch-dashboard .row-amt')];
  const values = amounts.map(amount => amount.textContent);

  const render = hidden => {
    root.dataset.hideAmounts = String(hidden);
    amounts.forEach((amount, index) => { amount.textContent = hidden ? '••••••' : values[index]; });
    if (toggle) {
      toggle.setAttribute('aria-pressed', String(hidden));
      toggle.setAttribute('aria-label', hidden ? 'Tampilkan nominal di Beranda' : 'Sembunyikan nominal di Beranda');
      toggle.textContent = hidden ? 'Tampilkan nominal' : 'Sembunyikan nominal';
    }
  };

  render(root.dataset.hideAmounts === 'true');
  root.dataset.privacyReady = 'true';
  if (!toggle) return;
  toggle.addEventListener('click', () => {
    const hidden = toggle.getAttribute('aria-pressed') !== 'true';
    render(hidden);
    try { localStorage.setItem('rukun-hide-amounts', String(hidden)); } catch {}
  });
})();
