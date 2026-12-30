package webui

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCardPNGKeepsTotalRowWithNineLongLocations(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Fatal("google-chrome or chromium is required to render the card PNG")
	}

	index, err := FS.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.Replace(string(index), "</body>", cardPNGTestScript+"</body>", 1)

	static, err := fs.Sub(FS, "static")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 1)
	fail := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
		case "/__png":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			select {
			case got <- body:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		case "/__fail":
			body, _ := io.ReadAll(r.Body)
			select {
			case fail <- string(body):
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.FileServer(http.FS(static)).ServeHTTP(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	profile := t.TempDir()
	cmd := exec.Command(chrome,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--user-data-dir="+profile,
		"--virtual-time-budget=8000",
		srv.URL+"/",
	)
	cmd.Env = append(os.Environ(), "HOME="+profile)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	var pngBytes []byte
	select {
	case pngBytes = <-got:
	case msg := <-fail:
		t.Fatalf("card PNG render failed: %s", msg)
	case <-time.After(20 * time.Second):
		t.Fatalf("timed out waiting for card PNG\n%s", stderr.String())
	}

	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if !pngHasTotalRow(img) {
		t.Fatalf("copied PNG %dx%d is missing the Total row", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func pngHasTotalRow(img image.Image) bool {
	b := img.Bounds()
	// Total row is drawn in #7ad0a8.
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 == 0x7a && g>>8 == 0xd0 && bl>>8 == 0xa8 {
				return true
			}
		}
	}
	return false
}

func findChrome() string {
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

const cardPNGTestScript = `<script>
window.addEventListener("load", () => {
  setTimeout(async () => {
    try {
      const locations = [];
      for (let i = 1; i <= 9; i++) {
        locations.push("Very Long Visited Location Name For Card Export Row " + String(i).padStart(2, "0") + " Extra Padding Text");
      }
      const measure = document.createElement("canvas").getContext("2d");
      measure.font = CARD_PILL_FONT;
      const layout = layoutLocationPills(locations, (loc) => measure.measureText(loc).width, 20, 920, 0);
      if (layout.rows !== 9) {
        throw new Error("expected 9 pill rows, got " + layout.rows);
      }
      const blob = await renderCardPNG({
        title: "2026-12-30 · session",
        range: "2026-12-30 04:30:05 → 2026-12-30 06:31:23",
        locations,
        duration_sec: 3600,
        cost: 100,
        sale: 200,
        profit: 100,
        margin: 0.5,
        auec_per_hour: 100,
        buy_scu: 1,
        sell_scu: 1,
        commodities: [{
          commodity: "Bioplastic",
          buy_scu: 1, cost: 100, sell_scu: 1, sale: 200, profit: 100,
          margin: 0.5, profit_per_scu: 100, auec_per_hour: 100,
        }],
      });
      await fetch("/__png", { method: "POST", body: blob });
    } catch (err) {
      await fetch("/__fail", { method: "POST", body: String(err && err.stack || err) });
    }
  }, 50);
});
</script>
`
