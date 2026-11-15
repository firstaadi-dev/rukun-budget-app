document.querySelectorAll('[data-category-search]').forEach(search => {
  search.closest('label').hidden = false;
  const options = [...search.closest('details').querySelectorAll('[data-category-option]')];
  search.addEventListener('input', () => {
    const query = search.value.trim().toLocaleLowerCase();
    for (const option of options) {
      option.hidden = !option.querySelector('input').checked &&
        !option.textContent.toLocaleLowerCase().includes(query);
    }
  });
});

document.querySelectorAll('.ledger-form').forEach(form => {
  const selected = form.querySelector('[name="kategori"]:checked');
  selected?.closest('details')?.setAttribute('open', '');
  if (form.querySelector('[data-installment-toggle]:checked')) {
    form.querySelector('[data-installment-toggle]').closest('details')?.setAttribute('open', '');
  }
  form.addEventListener('invalid', event => {
    let disclosure = event.target.closest('details');
    while (disclosure) {
      disclosure.open = true;
      disclosure = disclosure.parentElement.closest('details');
    }
  }, true);
});
