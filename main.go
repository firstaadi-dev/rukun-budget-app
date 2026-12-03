package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	_ "time/tzdata" // Render menjalankan binary di image tanpa tzdata sistem.

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

type App struct {
	store         *Store
	pages         map[string]*template.Template
	ver           string       // sidik jari aset statis, dipakai sebagai penanda versi di URL
	rateSrc       *rateSource  // kurs pasar dari API, boleh kosong kalau dimatikan
	hargaSrc      *hargaSource // harga saham, ETF, dan emas; boleh kosong kalau dimatikan
	nabSrc        *nabSource   // NAB reksadana Indonesia; boleh kosong kalau dimatikan
	loc           *time.Location
	base          string // mata uang dasar untuk total di dashboard
	admin         string // token API admin; kosong berarti API admin mati total
	firebase      *firebaseAuth
	publicURL     string
	loginMu       sync.Mutex
	loginFailures map[string]loginFailure
}

// parsePages menggabungkan layout dengan tiap halaman secara terpisah, supaya
// setiap halaman boleh mendefinisikan blok "content" bernama sama.
func parsePages() map[string]*template.Template {
	files, err := fs.Glob(templateFS, "templates/*.html")
	if err != nil {
		log.Fatal(err)
	}
	pages := map[string]*template.Template{}
	for _, f := range files {
		name := path.Base(f)
		if name == "layout.html" {
			continue
		}
		pages[name] = template.Must(template.New("layout.html").Funcs(tmplFuncs).
			ParseFS(templateFS, "templates/layout.html", f))
	}
	return pages
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func main() {
	log.SetFlags(log.Ltime)
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalf("gagal membaca .env: %v", err)
	}
	firebase, err := loadFirebaseAuth()
	if err != nil {
		log.Fatalf("konfigurasi Firebase: %v", err)
	}
	if firebase == nil {
		log.Fatal("Firebase Auth belum dikonfigurasi")
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL belum diisi")
	}
	loc, err := time.LoadLocation(env("APP_TZ", "Asia/Jakarta"))
	if err != nil {
		log.Fatalf("zona waktu tidak dikenal: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("koneksi database: %v", err)
	}
	defer pool.Close()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := pool.Ping(startCtx); err != nil {
		log.Fatalf("database tidak merespons: %v", err)
	}
	if err := migrate(startCtx, pool); err != nil {
		log.Fatalf("gagal menyiapkan skema: %v", err)
	}

	app := &App{
		store:     &Store{db: pool, loc: loc},
		pages:     parsePages(),
		ver:       assetVersion(),
		loc:       loc,
		base:      env("BASE_CURRENCY", "IDR"),
		admin:     os.Getenv("ADMIN_TOKEN"),
		firebase:  firebase,
		publicURL: strings.TrimRight(os.Getenv("APP_URL"), "/"),
	}

	if app.admin == "" {
		log.Print("ADMIN_TOKEN kosong: API admin dimatikan")
	}

	// "off" mematikan pengambilan kurs; aplikasi lalu hanya memakai kurs dari
	// transfer yang sudah tercatat.
	if u := env("RATES_URL", defaultRatesURL); u != "off" {
		app.rateSrc = newRateSource(u)
		go app.rateSrc.keep(ctx)
	} else {
		app.rateSrc = newRateSource("")
		log.Print("pengambilan kurs dimatikan (RATES_URL=off)")
	}

	// Harga pasar tidak punya penyegar latar seperti kurs: yang perlu diambil
	// cuma simbol yang benar-benar dimiliki seseorang, dan daftar itu hanya
	// diketahui saat halamannya dibuka.
	if u := env("HARGA_URL", defaultHargaURL); u != "off" {
		cadangan := env("HARGA_URL_CADANGAN", defaultCadanganURL)
		if cadangan == "off" {
			cadangan = ""
		}
		app.hargaSrc = newHargaSource(u, cadangan)
		// Sumber ketiga hanya hidup kalau kuncinya diisi. Yang tidak mengisinya
		// tidak kehilangan apa pun — ia cuma tidak punya jalan keluar saat
		// Yahoo membatasi alamat IP yang dipakai bersama.
		app.hargaSrc.twelveKey = os.Getenv("HARGA_TWELVE_KEY")
		if app.hargaSrc.twelveKey == "" {
			log.Print("HARGA_TWELVE_KEY kosong: sumber harga cadangan kedua dimatikan")
		}
		// Harga yang tersimpan dimuat sekali di sini. Dua gunanya: halaman
		// pertama sesudah instance bangun langsung berisi angka, dan mata uang
		// tiap simbol jadi diketahui — tanpa itu penyegaran borongan yang cuma
		// butuh satu permintaan tidak bisa dipakai sama sekali.
		if q, err := app.store.AllQuotes(startCtx); err != nil {
			log.Printf("memuat harga tersimpan: %v", err)
		} else if len(q) > 0 {
			app.hargaSrc.seed(q)
			log.Printf("%d harga tersimpan dimuat", len(q))
		}
	} else {
		app.hargaSrc = newHargaSource("", "")
		log.Print("pengambilan harga pasar dimatikan (HARGA_URL=off)")
	}

	// NAB justru punya penyegar latar, tidak seperti harga bursa: daftarnya
	// satu untuk seluruh deployment dan tidak bergantung siapa yang membuka
	// halaman, jadi enam permintaan sehari sudah melayani semuanya.
	if u := env("NAB_URL", defaultNABURL); u != "off" {
		app.nabSrc = newNABSource(u)
		go app.nabSrc.keep(ctx)
	} else {
		app.nabSrc = newNABSource("")
		log.Print("pengambilan NAB reksadana dimatikan (NAB_URL=off)")
	}

	go app.purgeSessionsDaily(ctx)
	go app.segarkanHargaHarian(ctx)

	addr := ":" + env("PORT", "8080")
	log.Printf("Rukun jalan di %s (zona %s, mata uang dasar %s)", addr, loc, app.base)
	srv := &http.Server{
		Addr:              addr,
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func (a *App) purgeSessionsDaily(ctx context.Context) {
	for {
		if err := a.store.PurgeSessions(ctx); err != nil {
			log.Printf("purge sesi: %v", err)
		}
		if _, err := a.store.db.Exec(ctx, "DELETE FROM mcp_connections WHERE expires_at<=now()"); err != nil {
			log.Printf("purge koneksi MCP: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	a.mcpRoutes(mux)

	mux.Handle("GET /static/", staticHandler())
	// Service worker harus disajikan dari root: cakupannya mengikuti path file
	// ini, dan dari /static/ ia tidak akan mengendalikan halaman aplikasi.
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, staticFS, "static/sw.js")
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /masuk", a.loginForm)
	mux.HandleFunc("POST /masuk", a.login)
	mux.HandleFunc("GET /daftar", a.registerForm)
	mux.HandleFunc("POST /daftar", a.register)
	mux.HandleFunc("POST /keluar", a.logout)
	mux.Handle("GET /mulai", a.requireUser(a.startForm))
	mux.Handle("POST /mulai/buat", a.requireUser(a.startCreate))
	mux.Handle("POST /mulai/gabung", a.requireUser(a.startJoin))

	// API admin untuk keluarga sengaja tidak punya UI.
	mux.Handle("GET /admin/keluarga", a.requireAdmin(a.adminListFamilies))
	mux.Handle("PATCH /admin/keluarga/{id}", a.requireAdmin(a.adminPatchFamily))

	auth := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.requireFamily(h)) }

	auth("GET /{$}", a.dashboard)
	auth("GET /lainnya", func(w http.ResponseWriter, r *http.Request) {
		a.render(w, r, "lainnya.html", map[string]any{"Title": "Lainnya", "Nav": "lainnya"})
	})
	auth("GET /sinkronisasi", a.syncStatus)
	auth("POST /pengaturan/target-tabungan", a.savingTarget)
	auth("GET /notifikasi", a.notifications)
	auth("GET /avatar/{id}", a.avatar)
	auth("POST /pengaturan/avatar", a.updateAvatar)
	auth("POST /investasi/target", a.saveGoal)
	auth("POST /subscription/{id}/status", a.toggleSubscription)
	auth("GET /transaksi/{id}/struk", a.receipt)
	auth("POST /transaksi/{id}/reaksi", a.react)
	auth("GET /laporan", a.report)
	auth("GET /anggaran", a.budgetList)
	auth("POST /anggaran/periode", a.budgetPeriod)
	auth("GET /anggaran/evaluasi", a.expenseBudgetStatus)

	auth("GET /dompet", a.walletList)
	auth("GET /dompet/baru", a.walletForm)
	auth("POST /dompet/baru", a.walletCreate)
	auth("GET /dompet/{id}/ubah", a.walletForm)
	auth("POST /dompet/{id}/ubah", a.walletUpdate)
	auth("GET /dompet/{id}/sesuaikan", a.walletAdjustForm)
	auth("POST /dompet/{id}/sesuaikan", a.walletAdjust)
	auth("POST /dompet/{id}/hapus", a.walletDelete)

	auth("GET /investasi", a.investList)
	auth("POST /investasi/segarkan", a.investRefresh)
	auth("GET /investasi/cari", a.investCari)
	auth("GET /investasi/baru", a.investForm)
	auth("POST /investasi/baru", a.investCreate)
	auth("GET /investasi/{id}", a.investDetail)
	auth("GET /investasi/{id}/ubah", a.investForm)
	auth("POST /investasi/{id}/ubah", a.investUpdate)
	auth("POST /investasi/{id}/hapus", a.investDelete)
	auth("POST /investasi/{id}/harga", a.investPrice)
	auth("GET /investasi/{id}/beli", a.investBuyForm)
	auth("POST /investasi/{id}/beli", a.investBuyCreate)
	auth("GET /investasi/{id}/jual", a.investSellForm)
	auth("POST /investasi/{id}/jual", a.investSellCreate)

	auth("GET /hutang", a.debtList)
	auth("GET /hutang/baru", a.debtForm)
	auth("POST /hutang/baru", a.debtCreate)
	auth("GET /hutang/pihak/{id}", a.partyDetail)
	auth("POST /hutang/pihak/{id}/ubah", a.partyUpdate)
	auth("POST /hutang/pihak/{id}/hapus", a.partyDelete)
	auth("POST /hutang/pihak/{id}/sembunyikan", a.partyHide)
	auth("POST /hutang/pihak/{id}/tampilkan", a.partyShow)
	auth("GET /hutang/pihak/{id}/bayar", a.payForm)
	auth("POST /hutang/pihak/{id}/bayar", a.payCreate)

	auth("GET /ruang", a.spaceSelectForm)
	auth("POST /ruang/pilih", a.selectSpace)
	auth("GET /tujuan", a.goalPage)
	auth("POST /tujuan", a.updateGoal)
	auth("POST /tujuan/alokasi", a.allocateGoal)
	auth("GET /pengaturan", a.settings)
	auth("POST /pengaturan/periode", a.updatePeriodStartDay)
	auth("POST /pengaturan/sandi", a.changePassword)
	auth("POST /pengaturan/kode", a.rotateFamilyCode)
	auth("POST /pengaturan/anggota/{id}/nonaktif", a.memberDisable)
	auth("POST /pengaturan/anggota/{id}/aktif", a.memberEnable)

	auth("GET /kategori", a.categoryList)
	auth("GET /kategori/baru", a.categoryForm)
	auth("POST /kategori/baru", a.categoryCreate)
	auth("GET /kategori/{id}/ubah", a.categoryForm)
	auth("POST /kategori/{id}/ubah", a.categoryUpdate)
	auth("POST /kategori/{id}/hapus", a.categoryDelete)
	auth("POST /kategori/{id}/anggaran", a.categoryBudget)
	auth("GET /subscription", a.subscriptionList)
	auth("GET /subscription/baru", a.subscriptionForm)
	auth("GET /subscription/{id}/ubah", a.subscriptionForm)
	auth("POST /subscription/baru", a.subscriptionCreate)
	auth("POST /subscription/{id}/ubah", a.subscriptionUpdate)
	auth("POST /subscription/{id}/hapus", a.subscriptionDelete)
	auth("POST /subscription/{id}/bayar", a.subscriptionPay)

	auth("GET /transaksi", a.txList)
	auth("GET /transaksi/ekspor", a.txExport)
	auth("GET /transaksi/baru", a.txForm)
	auth("POST /transaksi/baru", a.txCreate)
	auth("GET /transaksi/{id}", a.txDetail)
	auth("GET /transaksi/{id}/ubah", a.txForm)
	auth("POST /transaksi/{id}/ubah", a.txUpdate)
	auth("POST /transaksi/{id}/hapus", a.txDelete)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead &&
			r.URL.Path != "/mcp" &&
			!(strings.HasPrefix(r.URL.Path, "/admin/") && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")) && !sameOrigin(r) {
			http.Error(w, "Permintaan ditolak: asal halaman tidak cocok.", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	})
}

// Browser mengirim Origin pada form POST. Referer menutup browser lama yang
// tidak mengirimnya; klien tanpa keduanya tidak boleh mengubah data via cookie.
func sameOrigin(r *http.Request) bool {
	raw := r.Header.Get("Origin")
	// Some Chromium/WebView form submissions send an opaque Origin. The
	// Fetch Metadata header still tells us whether the browser considered this
	// request same-origin; reject opaque origins without that signal.
	if raw == "null" {
		return strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "same-origin")
	}
	if raw == "" {
		raw = r.Referer()
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := r.Host
	// Render's proxy preserves the browser's host in X-Forwarded-Host. Use
	// its first value when present; r.Host can otherwise be the internal
	// service address during a TLS-terminating proxy hop.
	if forwardedHost := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); forwardedHost != "" {
		host = forwardedHost
	}
	scheme := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	if scheme == "" {
		scheme = "http"
		if r.TLS != nil {
			scheme = "https"
		}
	}
	return u.Host == host && u.Scheme == scheme
}

// assetVersion meringkas seluruh isi aset statis jadi satu penanda pendek.
// Penanda ini ditempel sebagai ?v= di URL aset, sehingga setiap deploy yang
// mengubah CSS atau JS otomatis memakai URL baru. Tanpa ini, browser yang
// sudah menyimpan versi lama akan memakainya sampai cache-nya kedaluwarsa —
// user melihat tampilan lama dan tidak ada cara menyuruhnya menyegarkan.
func assetVersion() string {
	h := sha256.New()
	err := fs.WalkDir(staticFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := staticFS.ReadFile(p)
		if err != nil {
			return err
		}
		h.Write([]byte(p))
		h.Write(b)
		return nil
	})
	if err != nil {
		log.Fatalf("membaca aset statis: %v", err)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// staticHandler menyajikan aset bawaan binary. URL yang membawa ?v= boleh
// di-cache selamanya karena penandanya berubah begitu isinya berubah; URL
// tanpa penanda hanya di-cache sebentar.
func staticHandler() http.Handler {
	fileServer := http.FileServerFS(staticFS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=60, must-revalidate")
		}
		fileServer.ServeHTTP(w, r)
	})
}

var tmplFuncs = template.FuncMap{
	"initials": initials, "di": designIcon, "categoryIcon": categoryIcon, "serviceIcon": serviceIcon, "dateOnly": dateOnly, "daysUntil": daysUntil, "pct": percentLabel, "compactPeriod": compactPeriod, "periodEnd": func(p Periode) string {
		if p.To.IsZero() {
			return ""
		}
		return p.To.AddDate(0, 0, -1).Format(formatTanggal)
	},
	"symbol":        Symbol,
	"priceDecimals": func(cur string) int { return int(Exp(cur)) + 4 },
	"lower":         strings.ToLower,
	"neg":           func(n int) int { return -n },
	// dict merakit map untuk mengoper beberapa nilai ke satu blok template.
	"dict": func(kv ...any) map[string]any {
		m := make(map[string]any, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			key, _ := kv[i].(string)
			m[key] = kv[i+1]
		}
		return m
	},
	"iso":   func(t time.Time) string { return t.Format("2006-01-02") },
	"waktu": func(t time.Time) string { return t.Format("15:04") },
}
