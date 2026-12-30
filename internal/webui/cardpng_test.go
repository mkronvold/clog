package webui

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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

type cardPNGReport struct {
	PNG            string          `json:"png"`
	Height         float64         `json:"height"`
	Scale          float64         `json:"scale"`
	LastPillBottom float64         `json:"lastPillBottom"`
	TableHeight    float64         `json:"tableHeight"`
	TotalY         float64         `json:"totalY"`
	RowH           float64         `json:"rowH"`
	SizeLayout     json.RawMessage `json:"sizeLayout"`
	DrawLayout     json.RawMessage `json:"drawLayout"`
	HeaderProfit   float64         `json:"headerProfit"`
	SummedProfit   float64         `json:"summedProfit"`
	HeaderCost     float64         `json:"headerCost"`
	SummedCost     float64         `json:"summedCost"`
	GroupTitle     string          `json:"groupTitle"`
}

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

	var body []byte
	select {
	case body = <-got:
	case msg := <-fail:
		t.Fatalf("card PNG render failed: %s", msg)
	case <-time.After(20 * time.Second):
		t.Fatalf("timed out waiting for card PNG\n%s", stderr.String())
	}

	var report cardPNGReport
	if err := json.Unmarshal(body, &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(report.SizeLayout), bytes.TrimSpace(report.DrawLayout)) {
		t.Fatalf("sizing layout %s != drawing layout %s", report.SizeLayout, report.DrawLayout)
	}

	pngBytes, err := base64.StdEncoding.DecodeString(report.PNG)
	if err != nil {
		t.Fatalf("decode png base64: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if report.Scale <= 0 {
		t.Fatal("missing canvas scale")
	}
	canvasH := float64(img.Bounds().Dy()) / report.Scale
	if canvasH < report.LastPillBottom+report.TableHeight {
		t.Fatalf("canvas height %.0f is shorter than last pill bottom %.0f plus table height %.0f", canvasH, report.LastPillBottom, report.TableHeight)
	}
	if report.TotalY+report.RowH > canvasH {
		t.Fatalf("Total row y %.0f + row height %.0f exceeds canvas height %.0f", report.TotalY, report.RowH, canvasH)
	}
	if !pngHasTotalRow(img) {
		t.Fatalf("copied PNG %dx%d is missing the Total row", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if report.HeaderProfit != report.SummedProfit || report.HeaderCost != report.SummedCost {
		t.Fatalf("export totals header profit %.0f cost %.0f != section sums profit %.0f cost %.0f", report.HeaderProfit, report.HeaderCost, report.SummedProfit, report.SummedCost)
	}
	if report.GroupTitle != "Medical + Food" {
		t.Fatalf("group export title %q", report.GroupTitle)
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
      const measure = document.createElement("canvas").getContext("2d");
      measure.font = CARD_PILL_FONT;
      const half = (920 - 40) / 2;
      const locations = [];
      for (let i = 1; i <= 9; i++) {
        let name = "Visited location " + i;
        while (Math.ceil(measure.measureText(name).width) + CARD_PILL_PAD_X * 2 <= half) {
          name += " wrap";
        }
        locations.push(name);
      }
      const card = {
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
      };
      const grouped = {
        kind: "session",
        range: card.range,
        summary: "duration 1 h 00 min · cost 300 · sale 450 · margin 50.0% · 150 aUEC/h",
        headerProfit: 150,
        full: { cost: 300, sale: 450, profit: 150 },
        cost: 100, sale: 150, profit: 50, margin: 0.5, buy_scu: 1, sell_scu: 1, auec_per_hour: 50,
        totalLabel: "Ungrouped total",
        commodities: [{ commodity: "Bioplastic", buy_scu: 1, cost: 100, sell_scu: 1, sale: 150, profit: 50, margin: 0.5, profit_per_scu: 50, auec_per_hour: 50 }],
        groups: [{
          expr: "Medical + Food",
          cost: 200, sale: 300, profit: 100, margin: 0.5, buy_scu: 2, sell_scu: 2, auec_per_hour: 100,
          commodities: [
            { commodity: "Fresh Food", buy_scu: 1, cost: 80, sell_scu: 1, sale: 120, profit: 40, margin: 0.5, profit_per_scu: 40, auec_per_hour: 40 },
            { commodity: "Medical Supplies", buy_scu: 1, cost: 120, sell_scu: 1, sale: 180, profit: 60, margin: 0.5, profit_per_scu: 60, auec_per_hour: 60 },
          ],
        }],
      };
      const exportModel = cardExportModel(grouped);
      if (exportModel.headerProfit !== exportModel.summedProfit || exportModel.headerCost !== exportModel.summedCost) {
        throw new Error("ungrouped total plus group totals do not match the header");
      }
      const groupModel = cardExportModel({
        kind: "group",
        title: "Medical + Food",
        profit: 100, cost: 200, sale: 300,
        commodities: grouped.groups[0].commodities,
        groups: grouped.groups,
      });
      if (groupModel.sections.length !== 1 || groupModel.headerProfit !== 100 || groupModel.summedProfit !== 100) {
        throw new Error("group image should use only that group's figures");
      }
      const blob = await renderCardPNG(card);
      const metrics = renderCardPNG.metrics;
      const sizePills = (renderCardPNG.sizeLayout && renderCardPNG.sizeLayout.pills) || [];
      const drawPills = (renderCardPNG.drawLayout && renderCardPNG.drawLayout.pills) || [];
      const buf = await blob.arrayBuffer();
      const bytes = new Uint8Array(buf);
      let binary = "";
      for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i]);
      await fetch("/__png", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          png: btoa(binary),
          height: metrics.height,
          scale: 2,
          lastPillBottom: metrics.lastPillBottom,
          tableHeight: metrics.tableHeight,
          totalY: metrics.totalY,
          rowH: metrics.rowH,
          sizeLayout: sizePills,
          drawLayout: drawPills,
          headerProfit: exportModel.headerProfit,
          summedProfit: exportModel.summedProfit,
          headerCost: exportModel.headerCost,
          summedCost: exportModel.summedCost,
          groupTitle: groupModel.sections[0].title,
        }),
      });
    } catch (err) {
      await fetch("/__fail", { method: "POST", body: String(err && err.stack || err) });
    }
  }, 50);
});
</script>
`
