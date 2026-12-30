"""Personal/private/shared journeys against the disposable Go integration server."""
import json
import os
import sys
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

base, fixture = sys.argv[1], json.loads(sys.argv[2])
with sync_playwright() as p:
    browser = p.chromium.launch(headless=True)
    def context(token):
        ctx = browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
        ctx.add_cookies([{"name":"rukun_session","value":token,"url":base}])
        return ctx
    alice, bob = context(fixture['aliceToken']), context(fixture['bobToken'])
    page, other = alice.new_page(), bob.new_page()
    errors=[]
    page.on('pageerror',lambda err:errors.append(str(err)))
    other.on('pageerror',lambda err:errors.append(str(err)))
    def go(path):
        response=page.goto(base+path)
        page.wait_for_load_state('networkidle')
        assert response.status==200,(path,response.status)
    def switch(space_id):
        go('/ruang')
        form=page.locator('form[action="/ruang/pilih"]').filter(has=page.locator(f'input[value="{space_id}"]'))
        form.get_by_role('button',name='Buka ruang',exact=True).click()
        page.wait_for_load_state('networkidle')
    go('/')
    expect(page.locator('.active-space')).to_contain_text('Pribadi')
    expect(page.locator('.period-spending')).to_contain_text('Belum ada batas anggaran')
    toggle=page.locator('[data-privacy-toggle]')
    toggle.click()
    expect(page.locator('.period-total')).to_have_text('••••••')
    page.reload()
    expect(page.locator('.period-total')).to_have_text('••••••')
    page.locator('[data-privacy-toggle]').click()
    expect(page.locator('.period-total')).not_to_have_text('••••••')
    go('/pengaturan')
    assert page.locator('.family-settings').count()==0
    print('PASS: personal home, truthful no-budget state, private settings and persisted amount masking')

    go('/transaksi/baru')
    assert page.locator('[name="pencatat"]').count()==0
    assert not page.locator('.entry-options').evaluate('e=>e.open')
    page.locator('#nominal').fill('25')
    page.locator('#catatan').fill('Belanja pribadi')
    page.locator('.category-tiles label').filter(has_text='Belanja').first.click()
    page.get_by_role('button',name='Simpan Transaksi',exact=True).click()
    expect(page.locator('[data-saved-transaction]')).to_be_visible()
    private_link=page.locator('[data-saved-transaction] a').filter(has_text='Lihat transaksi').get_attribute('href')
    page.get_by_role('link',name='Catat lagi',exact=True).click()
    expect(page.locator('#nominal')).to_have_value('')
    assert other.goto(base+private_link).status==404
    denied=bob.request.post(base+'/ruang/pilih',form={'space_id':fixture['privateID']},headers={'Origin':base})
    assert denied.status==404
    print('PASS: quick personal entry, Catat lagi and HTTP isolation against another user')

    switch(fixture['sharedID'])
    expect(page.locator('.active-space')).to_contain_text('Bersama')
    go('/transaksi?periode=semua')
    assert 'Belanja pribadi' not in page.locator('main').inner_text()
    go('/transaksi/baru')
    expect(page.locator('#dompet option:checked')).to_contain_text('Rekening bersama')
    assert page.locator('[name="pencatat"]').count()==2
    page.locator('#nominal').fill('30')
    page.locator('#catatan').fill('Belanja bersama')
    page.locator('.category-tiles label').filter(has_text='Belanja').first.click()
    page.get_by_role('button',name='Simpan Transaksi',exact=True).click()
    expect(page.locator('[data-saved-transaction]')).to_be_visible()
    shared_link=page.locator('[data-saved-transaction] a').filter(has_text='Lihat transaksi').get_attribute('href')
    assert other.goto(base+shared_link).status==404
    response=bob.request.post(base+'/ruang/pilih',form={'space_id':fixture['sharedID']},headers={'Origin':base})
    assert response.status==200
    assert other.goto(base+shared_link).status==200
    expect(other.locator('.detail-note')).to_contain_text('Belanja bersama')
    switch(fixture['privateID'])
    assert page.goto(base+shared_link).status==404
    go('/transaksi?periode=semua')
    expect(page.locator('main')).to_contain_text('Belanja pribadi')
    assert 'Belanja bersama' not in page.locator('main').inner_text()
    go('/')
    page.locator('[data-privacy-toggle]').click()
    expect(page.locator('.recent-cards .row-amt').first).to_have_text('••••••')
    page.locator('[data-privacy-toggle]').click()
    expect(page.locator('.recent-cards .row-amt').first).not_to_have_text('••••••')
    print('PASS: shared entry is visible only with shared active scope; private data remains separate')

    go('/tujuan')
    expect(page.locator('main')).to_contain_text('Laptop')
    page.get_by_text('Ubah target',exact=True).click()
    page.locator('#nominal-target').fill('0')
    page.get_by_role('button',name='Simpan target',exact=True).click()
    expect(page.locator('[role="alert"]')).to_contain_text('lebih dari nol')
    expect(page.locator('#nominal-target')).to_be_visible()
    expect(page.locator('#nominal-target')).to_have_value('0')
    go('/tujuan')
    allocation=page.locator('form[action="/tujuan/alokasi"]').filter(has=page.locator(f'input[value="{fixture["privateWallet"]}"]'))
    allocation.locator('[name="alokasi"]').fill('500')
    allocation.get_by_role('button',name='Simpan alokasi',exact=True).click()
    expect(page.locator('[role="status"]').first).to_contain_text('disimpan')
    expect(page.locator('main')).to_contain_text('Rp500')
    allocation=page.locator('form[action="/tujuan/alokasi"]').filter(has=page.locator(f'input[value="{fixture["privateWallet"]}"]'))
    allocation.locator('[name="alokasi"]').fill('999999')
    allocation.get_by_role('button',name='Simpan alokasi',exact=True).click()
    expect(page.locator('[role="alert"]')).to_contain_text('Alokasi harus')
    expect(page.locator('form[action="/tujuan/alokasi"] [name="alokasi"]').first).to_have_value('999.999')
    go('/dompet')
    expect(page.locator('main')).to_contain_text('Rp975')
    go('/anggaran')
    expect(page.locator('main')).to_contain_text('Belum dianggarkan')
    page.get_by_text('Atur siklus anggaran',exact=True).click()
    page.locator('#awal-anggaran').select_option('25')
    page.get_by_role('button',name='Simpan siklus',exact=True).click()
    expect(page.locator('#awal-anggaran')).to_have_value('25')
    print('PASS: explicit target allocation cannot spend wallet money; partial budgets and pay-cycle setting work')

    for n in range(12):
        response=alice.request.post(base+'/kategori/baru',form={'jenis':'expense','nama':f'Kategori audit panjang nomor {n:02}'},headers={'Origin':base})
        assert response.status==200
    go('/transaksi/baru')
    page.locator('.entry-category-more > summary').click()
    page.locator('[data-category-search]').fill('nomor 11')
    page.locator('[data-category-option]').filter(has_text='nomor 11').click()
    page.locator('#nominal').fill('15')
    page.reload()
    expect(page.locator('[name="kategori"]:checked')).to_have_value('Kategori audit panjang nomor 11')
    assert page.locator('.entry-category-more').evaluate('e=>e.open')
    page.locator('.entry-options > summary').click()
    page.locator('#tanggal').fill('')
    page.locator('.entry-options > summary').click()
    page.get_by_role('button',name='Simpan Transaksi',exact=True).click()
    assert page.locator('.entry-options').evaluate('e=>e.open')
    print('PASS: many-category search, restored hidden selection and native validation disclosure recovery')

    routes=['/','/transaksi','/transaksi/baru','/dompet','/anggaran','/tujuan','/ruang','/pengaturan','/lainnya']
    artifact_dir=os.getenv('UX_ARTIFACT_DIR')
    if artifact_dir:Path(artifact_dir).mkdir(parents=True,exist_ok=True)
    axe=os.getenv('UX_AXE_SCRIPT')
    violations=[]
    for width in [320,390,1440]:
        page.set_viewport_size({'width':width,'height':900})
        for index,route in enumerate(routes):
            go(route)
            assert page.locator('.tabbar .on').count()==1,(route,'multiple active navigation items')
            assert not page.evaluate('document.documentElement.scrollWidth>innerWidth'),(route,width)
            if artifact_dir and route in ['/','/transaksi/baru','/tujuan','/ruang']:
                page.screenshot(path=f'{artifact_dir}/{width}-{index}.png',full_page=True)
            if axe and width==390:
                for theme in ['ceria','klasik']:
                    page.evaluate('(theme)=>setTheme(theme)',theme)
                    page.add_script_tag(path=axe)
                    result=page.evaluate("async()=> (await axe.run(document,{runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21aa','wcag22aa']}})).violations.map(v=>({id:v.id,nodes:v.nodes.map(n=>({target:n.target,summary:n.failureSummary}))}))")
                    violations.extend([{'route':route,'theme':theme,'issue':issue} for issue in result])
    assert not errors,errors
    assert not violations,json.dumps(violations,ensure_ascii=False)
    print('PASS: responsive private screens and two-theme axe checks')
    browser.close()
