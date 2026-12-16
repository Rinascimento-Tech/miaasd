package cloud

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDocsRoutesGuidaAndLLMs(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	defer tm.Close()

	// 1. /guida index
	req := httptest.NewRequest(http.MethodGet, "https://miaasd.org/guida", nil)
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /guida = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("GET /guida Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Guida a MiaASD",
		"Chiedi a ChatGPT",
		"Chiedi a Claude",
		"https://chatgpt.com/?q=",
		"https://claude.ai/new?q=",
		"llms-full.txt",
		"/guida/migrazione-e-import",
		"/guida/self-hosting-relay-backup",
		"doc-search",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /guida body missing %q", want)
		}
	}

	// 2. Every registered chapter under /guida/<slug>
	for _, p := range docPages {
		req := httptest.NewRequest(http.MethodGet, "https://miaasd.org"+p.Href(), nil)
		rec := httptest.NewRecorder()
		tm.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", p.Href(), rec.Code)
		}
		if !strings.Contains(rec.Body.String(), p.Title) {
			t.Errorf("GET %s body missing title %q", p.Href(), p.Title)
		}
	}

	// 3. Unknown guide slug -> 404
	req404 := httptest.NewRequest(http.MethodGet, "https://miaasd.org/guida/pagina-inesistente", nil)
	rec404 := httptest.NewRecorder()
	tm.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /guida/pagina-inesistente = %d, want 404", rec404.Code)
	}
	if !strings.Contains(rec404.Body.String(), "/guida") {
		t.Errorf("404 guide page should link back to /guida")
	}

	// 4. /llms.txt
	reqLLMs := httptest.NewRequest(http.MethodGet, "https://miaasd.org/llms.txt", nil)
	recLLMs := httptest.NewRecorder()
	tm.ServeHTTP(recLLMs, reqLLMs)
	if recLLMs.Code != http.StatusOK {
		t.Fatalf("GET /llms.txt = %d, want 200", recLLMs.Code)
	}
	if ct := recLLMs.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("GET /llms.txt Content-Type = %q, want text/plain", ct)
	}
	llmsBody := recLLMs.Body.String()
	for _, want := range []string{
		"# MiaASD",
		"https://miaasd.org/llms-full.txt",
		"https://miaasd.org/guida",
		"https://miaasd.org/guida/migrazione-e-import",
		"https://miaasd.org/guida/self-hosting-relay-backup",
	} {
		if !strings.Contains(llmsBody, want) {
			t.Errorf("GET /llms.txt missing %q", want)
		}
	}

	// 5. /llms-full.txt
	reqFull := httptest.NewRequest(http.MethodGet, "https://miaasd.org/llms-full.txt", nil)
	recFull := httptest.NewRecorder()
	tm.ServeHTTP(recFull, reqFull)
	if recFull.Code != http.StatusOK {
		t.Fatalf("GET /llms-full.txt = %d, want 200", recFull.Code)
	}
	if ct := recFull.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("GET /llms-full.txt Content-Type = %q, want text/plain", ct)
	}
	fullBody := recFull.Body.String()
	for _, want := range []string{
		"docs/index.md",
		"docs/01-avvio-e-stagioni.md",
		"docs/02-migrazione-e-import.md",
		"docs/03-atleti-e-certificati.md",
		"docs/04-quote-730-contabilita.md",
		"docs/05-iscrizioni-calendario-portale.md",
		"docs/06-self-hosting-relay-backup.md",
		"Golee",
		"AssoFacile",
		"TeamSystem",
		"730",
		"miaasd-relay",
		"VACUUM INTO",
	} {
		if !strings.Contains(fullBody, want) {
			t.Errorf("GET /llms-full.txt missing %q", want)
		}
	}

	// 6. Landing page links to /guida and /llms.txt
	reqHome := httptest.NewRequest(http.MethodGet, "https://miaasd.org/", nil)
	recHome := httptest.NewRecorder()
	tm.ServeHTTP(recHome, reqHome)
	if recHome.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", recHome.Code)
	}
	homeBody := recHome.Body.String()
	if !strings.Contains(homeBody, `href="/guida"`) || !strings.Contains(homeBody, `href="/llms.txt"`) {
		t.Errorf("landing page should link to /guida and /llms.txt")
	}
}

func TestRenderMarkdownSafetyAndFeatures(t *testing.T) {
	input := `# Titolo <script>alert(1)</script>

## Tabella di prova

Testo **grassetto**, *corsivo*, ` + "`codice`" + `, [link sicuro](/guida) e [link bloccato](javascript:alert(1)).

| Colonna A | Colonna B |
| :--- | :--- |
| Valore 1 | Valore 2 |

> Nota importante

` + "```bash\necho \"ok\"\n```"

	rendered, toc := renderMarkdown(input)
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("raw <script> tag was not escaped: %s", rendered)
	}
	if strings.Contains(rendered, `href="javascript:`) {
		t.Fatalf("unsafe javascript: href was allowed: %s", rendered)
	}
	if len(toc) != 1 || toc[0].Title != "Tabella di prova" {
		t.Fatalf("unexpected toc: %+v", toc)
	}
	for _, want := range []string{
		"<strong>grassetto</strong>",
		"<em>corsivo</em>",
		"<code>codice</code>",
		`<a href="/guida">link sicuro</a>`,
		"<table><thead><tr><th>Colonna A</th><th>Colonna B</th></tr></thead>",
		"<blockquote><p>Nota importante</p></blockquote>",
		"<pre><code>echo &#34;ok&#34;</code></pre>",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered markdown missing %q\nfull output:\n%s", want, rendered)
		}
	}
}
