const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { runInNewContext } = require('node:vm');

function dateField(showPicker) {
  const input = new EventTarget();
  input.value = '2026-10-21';
  input.showPicker = showPicker;
  const text = {};
  const label = { querySelector: selector => selector === 'input' ? input : text };
  runInNewContext(readFileSync(`${__dirname}/../static/stitch.js`, 'utf8'), {
    $: (selector, root) => root?.querySelector(selector) ?? null,
    $$: selector => selector === '.date-display' ? [label] : [],
    document: { body: { dataset: {}, classList: { contains: () => false, toggle() {} } } },
    window: { addEventListener() {} },
    navigator: { onLine: true },
    location: { host: 'localhost' },
    matchMedia: () => ({ matches: false }),
  });
  return { input, text };
}

test('clicking the transaction date opens its native calendar', () => {
  let opened = 0;
  const { input, text } = dateField(function () {
    assert.equal(this, input);
    opened++;
  });
  input.dispatchEvent(new Event('click'));
  assert.equal(opened, 1);
  input.value = '2026-10-15';
  input.dispatchEvent(new Event('change'));
  assert.equal(text.textContent, '15 Okt 2026');
  assert.equal(input.value, '2026-10-15');
});

for (const showPicker of [undefined, () => { throw new Error('Picker unavailable'); }]) {
  test(`native date editing survives ${showPicker ? 'a rejected' : 'an unsupported'} picker`, () => {
    const { input, text } = dateField(showPicker);
    input.dispatchEvent(new Event('click'));
    input.value = '2026-10-16';
    input.dispatchEvent(new Event('change'));
    assert.equal(text.textContent, '16 Okt 2026');
  });
}
