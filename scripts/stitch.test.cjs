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

function postForm(fetchResult) {
  const form = new EventTarget();
  form.dataset = {};
  form.setAttribute = () => {};
  const sent = [];
  form.requestSubmit = () => {
    const event = new Event('submit', { cancelable: true });
    form.dispatchEvent(event);
    if (!event.defaultPrevented) sent.push('POST');
  };
  const toastEl = { hidden: true };
  runInNewContext(readFileSync(`${__dirname}/../static/stitch.js`, 'utf8'), {
    $: (selector, root) => selector === '.toast' ? toastEl : root?.querySelector(selector) ?? null,
    $$: selector => selector === 'form[method="post"]' ? [form] : [],
    document: { body: { dataset: {}, classList: { contains: () => false, toggle() {} } } },
    window: { addEventListener() {} },
    navigator: { onLine: false },
    location: { host: 'localhost' },
    matchMedia: () => ({ matches: false }),
    fetch: async () => { if (fetchResult instanceof Error) throw fetchResult; return { ok: fetchResult }; },
    setTimeout, clearTimeout,
  });
  return { form, sent, toastEl };
}

test('a false offline report still submits once the server answers', async () => {
  const { form, sent, toastEl } = postForm(true);
  form.requestSubmit();
  form.requestSubmit(); // double tap while probing
  assert.deepEqual(sent, []);
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(sent, ['POST']);
  assert.equal(toastEl.hidden, true);
});

test('a real offline state keeps the form and shows the notice', async () => {
  const { form, sent, toastEl } = postForm(new TypeError('Failed to fetch'));
  form.requestSubmit();
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(sent, []);
  assert.equal(toastEl.hidden, false);
  assert.match(toastEl.textContent, /Koneksi terputus/);
});
