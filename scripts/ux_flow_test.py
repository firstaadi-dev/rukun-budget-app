"""Invoked by the Go integration test with its disposable server and session."""
import sys
from playwright.sync_api import sync_playwright, expect

base, token = sys.argv[1:]
with sync_playwright() as p:
    browser = p.chromium.launch(headless=True)
    context = browser.new_context(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
    context.add_cookies([{"name": "rukun_session", "value": token, "url": base}])
    page = context.new_page()
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))

    def go(route):
        response = page.goto(base + route)
        page.wait_for_load_state("networkidle")
        assert response.status == 200, (route, response.status)
        assert "/masuk" not in page.url, "test session must be authenticated"

    def category(scope, name="Belanja"):
        scope.locator(".category-tiles label").filter(has_text=name).first.click()

    routes = ["/", "/transaksi", "/transaksi/baru", "/transaksi/baru?jenis=income",
              "/transaksi/baru?jenis=transfer", "/dompet", "/dompet/baru", "/anggaran",
              "/subscription", "/subscription/baru", "/hutang", "/hutang/baru",
              "/investasi", "/investasi/baru", "/laporan", "/kategori", "/pengaturan", "/lainnya"]
    for width in [320, 390, 1440]:
        page.set_viewport_size({"width": width, "height": 900})
        for route in routes:
            go(route)
            assert not page.evaluate("document.documentElement.scrollWidth > innerWidth"), (width, route, "overflow")
    assert not errors, errors
    print("PASS: 18 authenticated routes at 320 / 390 / 1440 px, no JS errors or horizontal overflow")
    page.set_viewport_size({"width": 390, "height": 844})

    go("/transaksi/baru")
    expect(page.locator("#dompet option:checked")).to_contain_text("Utama")
    page.locator("#nominal").fill("25")
    page.locator("#catatan").fill("Draf audit")
    page.get_by_role("link", name="Pemasukan", exact=True).click()
    expect(page.locator("#nominal")).to_have_value("25")
    expect(page.locator("#catatan")).to_have_value("Draf audit")
    page.reload()
    expect(page.locator("#catatan")).to_have_value("Draf audit")
    page.get_by_role("link", name="Pengeluaran", exact=True).click()
    page.get_by_role("link", name="Tambah kategori", exact=True).click()
    page.locator("#nama").fill("Audit Browser")
    page.get_by_role("button", name="Simpan Kategori", exact=True).click()
    expect(page.locator("#nominal")).to_have_value("25")
    expect(page.locator("#catatan")).to_have_value("Draf audit")
    expect(page.locator('[name="kategori"]:checked')).to_have_value("Audit Browser")
    page.get_by_role("button", name="Mulai baru", exact=True).click()
    expect(page.locator("#nominal")).to_have_value("")
    print("PASS: primary wallet, draft survives type switch / reload / category creation, explicit reset")

    # A server rejection must keep the modal and all entered values available.
    go("/transaksi?jenis=expense")
    page.locator(".catat-trigger").click()
    frame = page.frame_locator("[data-catat-frame]")
    frame.get_by_role("link", name="Pemasukan", exact=True).click()
    frame.get_by_role("link", name="Pengeluaran", exact=True).click()
    frame.locator("#nominal").fill("99999999")
    frame.locator("#catatan").fill("Audit modal")
    category(frame)
    frame.get_by_role("button", name="Simpan Transaksi", exact=True).click()
    expect(frame.locator('[role="alert"]')).to_contain_text("tidak cukup")
    expect(page.locator("#catat-dialog")).to_be_visible()
    expect(frame.locator("#nominal")).to_have_value("99.999.999")
    expect(frame.locator("#catatan")).to_have_value("Audit modal")
    frame.locator("#nominal").fill("25")
    frame.get_by_role("button", name="Simpan Transaksi", exact=True).click()
    expect(page.locator("[data-saved-transaction]")).to_be_visible()
    assert "jenis=expense" in page.url
    assert not page.evaluate("Object.keys(sessionStorage).some(k => k.startsWith('rukun-draft:') && k.endsWith(':0'))")
    page.get_by_role("link", name="Lihat transaksi", exact=True).click()
    expect(page.locator(".detail-note")).to_contain_text("Audit modal")
    detail_path = page.url.removeprefix(base)
    page.get_by_role("link", name="Edit Transaksi", exact=True).click()
    page.locator("#catatan").fill("Audit edit")
    page.get_by_role("link", name="Tambah kategori", exact=True).click()
    page.locator("#nama").fill("Audit Edit")
    page.get_by_role("button", name="Simpan Kategori", exact=True).click()
    expect(page.locator("#catatan")).to_have_value("Audit edit")
    expect(page.locator('[name="kategori"]:checked')).to_have_value("Audit Edit")
    page.get_by_role("button", name="Simpan Transaksi", exact=True).click()
    expect(page.locator(".detail-note")).to_contain_text("Audit edit")
    print("PASS: validation stays in modal, successful save returns to filtered list, edit category round trip")

    go("/transaksi/baru?jenis=transfer")
    target = page.locator('#ke_dompet').input_value()
    go('/transaksi/baru?jenis=transfer&ke=' + target + '&nominal=10')
    page.locator('#nominal_keluar').fill('80')
    page.locator('#catatan').fill('Pembayaran diubah')
    page.reload()
    expect(page.locator('#nominal_keluar')).to_have_value('80')
    expect(page.locator('#catatan')).to_have_value('Pembayaran diubah')
    page.get_by_role('button',name='Mulai baru',exact=True).click()
    expect(page.locator('#nominal_keluar')).to_have_value('10')
    print('PASS: preset payment draft survives reload; reset restores the original payment')

    go("/transaksi/baru?jenis=transfer")
    expect(page.locator("#dompet option:checked")).to_contain_text("Utama")
    assert page.locator("#dompet").input_value() != page.locator("#ke_dompet").input_value()
    assert page.locator("#ke_dompet option:checked").get_attribute("data-currency") == "IDR"
    page.locator("#nominal_keluar").fill("100")
    expect(page.locator("#nominal_diterima")).to_have_value("100")
    page.locator("#biaya_admin").fill("5")
    expect(page.locator("#nominal_diterima")).to_have_value("95")
    page.reload()
    expect(page.locator("#nominal_diterima")).to_have_value("95")
    page.get_by_role("button", name="Simpan Transaksi", exact=True).click()
    expect(page.locator("[data-saved-transaction]")).to_be_visible()
    print("PASS: same-currency transfer defaults, fee arithmetic and draft values preserved")

    go("/transaksi/baru")
    page.locator("#nominal").fill("20")
    category(page)
    # Offline attempts retain the actual form instead of navigating to an offline screen.
    context.set_offline(True)
    page.get_by_role("button", name="Simpan Transaksi", exact=True).click()
    expect(page.locator(".toast")).to_contain_text("Koneksi terputus")
    expect(page.locator("#nominal")).to_have_value("20")
    expect(page.get_by_role("button", name="Simpan Transaksi", exact=True)).to_be_enabled()
    context.set_offline(False)
    # Delay the request so the second tap happens while the first is in flight.
    posts = []
    page.on("request", lambda request: posts.append(request.url) if request.method == "POST" and "/transaksi/baru" in request.url else None)
    page.evaluate("""() => {const form = document.querySelector('.ledger-form'); form.requestSubmit(); form.requestSubmit();}""")
    expect(page.locator("[data-saved-transaction]")).to_be_visible()
    assert len(posts) == 1, posts
    print("PASS: offline save retains input; repeated submit sends exactly one POST")

    go("/transaksi/baru")
    page.locator("#nominal").fill("10")
    page.locator("#catatan").fill("Audit struk")
    category(page)
    page.evaluate("""async () => {
      const canvas = document.createElement('canvas'); canvas.width = canvas.height = 1800;
      const ctx = canvas.getContext('2d'), pixels = ctx.createImageData(1800,1800);
      crypto.getRandomValues(pixels.data.subarray(0,65536));
      for (let offset=65536;offset<pixels.data.length;offset+=65536) pixels.data.set(pixels.data.subarray(0,Math.min(65536,pixels.data.length-offset)),offset);
      for(let i=3;i<pixels.data.length;i+=4) pixels.data[i]=255;
      ctx.putImageData(pixels,0,0);
      const blob = await new Promise(resolve => canvas.toBlob(resolve,'image/png'));
      if(blob.size<=2*1024*1024) throw Error('fixture must require compression');
      const transfer = new DataTransfer(); transfer.items.add(new File([blob],'struk.png',{type:'image/png'}));
      const input = document.querySelector('[data-receipt-input]'); input.files=transfer.files;
      input.dispatchEvent(new Event('change',{bubbles:true}));
      input.form.requestSubmit();
    }""")
    expect(page.locator("[data-saved-transaction]")).to_be_visible(timeout=15000)
    page.get_by_role("link", name="Lihat transaksi", exact=True).click()
    receipt = page.get_by_role("link",name="Lihat Struk Belanja",exact=True)
    expect(receipt).to_be_visible()
    response = context.request.get(base + receipt.get_attribute("href"))
    assert response.status == 200 and len(response.body()) <= 2*1024*1024
    assert response.headers['content-type'] == 'image/jpeg'
    print("PASS: Save during camera-image compression waits and uploads a readable receipt under 2 MB")

    go("/investasi/baru?jenis=gold")
    page.locator("#nama").fill("Emas Audit")
    page.locator("#varian").fill("1 gram")
    page.get_by_role("button",name="Simpan Posisi",exact=True).click()
    page.get_by_role("link",name="Catat Beli").click()
    page.locator("#kuantitas").fill("0,12345678")
    page.locator("#harga").fill("100000")
    page.get_by_role("button",name="Simpan Pembelian",exact=True).click()
    page.locator("#harga").fill("1,234567")
    expect(page.locator("#harga")).to_have_value("1,234567")
    page.get_by_role("button",name="Simpan Harga",exact=True).click()
    page.get_by_role("link",name="Catat Jual",exact=True).click()
    page.locator("#kuantitas").fill("0,00000123")
    expect(page.locator("#kuantitas")).to_have_value("0,00000123")
    page.locator("#diterima").fill("1")
    page.locator("#dompet").select_option(label="Utama · IDR")
    page.get_by_role("button",name="Simpan Penjualan",exact=True).click()
    expect(page.locator(".investment-detail")).to_contain_text("0,12345555")
    print("PASS: fractional investment buy / manual price / sell retains all supported decimal places")

    go('/subscription/baru')
    page.locator('#nama').fill('Langganan Audit')
    expect(page.locator('#dompet option:checked')).to_contain_text('Utama')
    page.locator('#nominal').fill('1')
    page.get_by_role('button',name='Simpan',exact=True).click()
    card=page.locator('.subscription-item').filter(has_text='Langganan Audit')
    with page.expect_request(lambda request: request.method == 'POST' and request.url.endswith('/bayar')):
        card.locator('form[action$="/bayar"]').evaluate("""form => {
          window.confirm = () => true;
          window.auditPaymentPosts = 0;
          form.addEventListener('submit', e => {if(!e.defaultPrevented) window.auditPaymentPosts++;});
          form.requestSubmit();form.requestSubmit();
          if(window.auditPaymentPosts!==1) throw Error('payment submitted twice');
        }""")
    page.wait_for_load_state('networkidle')
    print('PASS: quick subscription payment allows only one active submission')
    card=page.locator('.subscription-item').filter(has_text='Langganan Audit')
    due=card.locator('.subscription-date b').inner_text()
    card.locator("summary").click()
    card.get_by_role("link",name="Ubah Langganan",exact=True).click()
    page.locator('#nominal').fill('99999999')
    page.get_by_role('button',name='Simpan',exact=True).click()
    page.once('dialog',lambda dialog:dialog.accept())
    page.get_by_role('button',name='Catat pembayaran Langganan Audit',exact=True).click()
    expect(page.locator('[role="alert"]')).to_contain_text('tidak cukup')
    expect(page.locator('.subscription-item').filter(has_text='Langganan Audit').locator('.subscription-date b')).to_have_text(due)
    print('PASS: insufficient subscription funds keeps the list and due date intact')


    # Keyboard access and large text must preserve the entry layout.
    go("/transaksi/baru")
    page.locator("#nominal").evaluate("""el => { el.select(); const data = new DataTransfer(); data.setData('text','$1,234.56'); el.dispatchEvent(new ClipboardEvent('paste',{clipboardData:data,bubbles:true,cancelable:true})); }""")
    expect(page.locator("#nominal")).to_have_value("1.234,56")
    page.locator("#nominal").fill("")
    page.locator("#nominal").focus()
    page.keyboard.type("12345")
    expect(page.locator("#nominal")).to_have_value("12.345")
    page.locator("#nominal").press("Tab")
    assert page.evaluate("document.activeElement.id") == "dompet" or page.evaluate("document.activeElement.tagName") == "A"
    page.add_style_tag(content="html {font-size: 200%}")
    assert not page.evaluate("document.documentElement.scrollWidth > innerWidth")
    assert not errors, errors
    print("PASS: decimal-dot currency paste, keyboard money entry, 200% root text without horizontal overflow")
    browser.close()
