"""Browser coverage for MCP settings against disposable fixtures."""
import os
import sys

from playwright.sync_api import expect, sync_playwright

issuer, cookie_name, wallet_id = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(headless=True)
    try:
        context = browser.new_context(viewport={"width": 390, "height": 844}, is_mobile=True)
        context.add_cookies([{"name": cookie_name, "value": os.environ["RUKUN_MCP_FIXTURE_SESSION"], "url": issuer, "httpOnly": True, "sameSite": "Lax"}])
        context.route("https://fonts.**/*", lambda route: route.abort())
        page = context.new_page()
        page.set_default_timeout(5000)
        page.goto(issuer + "/pengaturan/integrasi", wait_until="networkidle")
        expect(page.get_by_role("heading", name="Koneksi MCP")).to_be_visible()
        page.get_by_label("Nama koneksi").fill("Agent browser uji")
        page.get_by_label("Izin", exact=True).select_option("review")
        page.get_by_text("Pengaturan sumber impor", exact=True).click()
        page.get_by_label("ID sumber").fill("fixture-browser")
        page.get_by_label("Dompet tujuan").select_option(wallet_id)
        page.get_by_role("button", name="Buat token").click()
        expect(page.get_by_label("Token MCP")).to_be_visible()
        assert len(page.get_by_label("Token MCP").input_value()) == 43
        page.goto(issuer + "/pengaturan/integrasi", wait_until="networkidle")
        expect(page.get_by_label("Token MCP")).to_have_count(0)
        row = page.locator(".row").filter(has_text="Agent browser uji")
        row.get_by_role("button", name="Cabut akses").click()
        expect(page.get_by_role("status").filter(has_text="Akses koneksi dicabut")).to_be_visible()
        print("Chromium mobile: token creation, token removal from view, revocation passed")
    finally:
        browser.close()
