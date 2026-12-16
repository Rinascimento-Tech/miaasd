package cloud

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/Rinascimento-Tech/miaasd/docs"
)

type docPage struct {
	Slug        string
	Title       string
	ShortTitle  string
	Description string
	File        string
}

type docHeading struct {
	ID    string
	Title string
}

type docSearchEntry struct {
	Slug        string `json:"slug"`
	Href        string `json:"href"`
	Title       string `json:"title"`
	Description string `json:"description"`
	SearchText  string `json:"text"`
}

var docPages = []docPage{
	{
		Slug:        "",
		Title:       "Guida a MiaASD",
		ShortTitle:  "Panoramica",
		Description: "Orientamento rapido, struttura del gestionale e da dove iniziare con la tua ASD/SSD.",
		File:        "index.md",
	},
	{
		Slug:        "avvio-e-stagioni",
		Title:       "Prima configurazione e stagioni sportive",
		ShortTitle:  "Avvio e stagioni",
		Description: "Dati societari e fiscali, stagioni sportive, rinnovo annuale e ruoli dello staff.",
		File:        "01-avvio-e-stagioni.md",
	},
	{
		Slug:        "migrazione-e-import",
		Title:       "Migrazione da altri gestionali e importazione CSV/XLSX",
		ShortTitle:  "Migrazione e import",
		Description: "Passaggio da Golee, AssoFacile, Sportclubby, TeamSystem e altri gestionali o importazione da Excel/CSV.",
		File:        "02-migrazione-e-import.md",
	},
	{
		Slug:        "atleti-e-certificati",
		Title:       "Atleti, tutori, gruppi e certificati medici",
		ShortTitle:  "Atleti e certificati",
		Description: "Anagrafiche atleti, collegamento genitori/tutori per il 730, gruppi e scadenzario visite mediche.",
		File:        "03-atleti-e-certificati.md",
	},
	{
		Slug:        "quote-730-contabilita",
		Title:       "Quote, rate, ricevute 730 e contabilità ASD",
		ShortTitle:  "Quote, 730 e contabilità",
		Description: "Piani quota, rateizzazioni, sconti fratelli, ricevute, certificazioni fiscali 730 e prima nota ASD.",
		File:        "04-quote-730-contabilita.md",
	},
	{
		Slug:        "iscrizioni-calendario-portale",
		Title:       "Iscrizioni online, calendario, portale soci e governance",
		ShortTitle:  "Iscrizioni, calendario e soci",
		Description: "Moduli di iscrizione online con firma digitale, presenze QR, portale soci PWA, libro soci, verbali e Co.Co.Co.",
		File:        "05-iscrizioni-calendario-portale.md",
	},
	{
		Slug:        "self-hosting-relay-backup",
		Title:       "Self-hosting, tunnel HTTPS, backup e riferimento tecnico",
		ShortTitle:  "Self-hosting, relay e backup",
		Description: "Installazione locale Windows/Linux/macOS, tunnel inverso miaasd-relay, backup SQLite/ZIP, flag e API.",
		File:        "06-self-hosting-relay-backup.md",
	},
}

func (p docPage) Href() string {
	if p.Slug == "" {
		return "/guida"
	}
	return "/guida/" + p.Slug
}

func docBaseURL(baseDomain string) string {
	dom := strings.TrimSpace(baseDomain)
	if dom == "" {
		dom = "miaasd.org"
	}
	return "https://" + dom
}

func readDocMarkdown(file string) (string, error) {
	raw, err := docs.FS.ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n"), nil
}

func findDocPage(slug string) (int, docPage, bool) {
	clean := strings.Trim(strings.TrimSpace(slug), "/")
	for i, p := range docPages {
		if p.Slug == clean {
			return i, p, true
		}
	}
	return -1, docPage{}, false
}

func (tm *TenantManager) handleDocs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	switch r.URL.Path {
	case "/llms.txt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write([]byte(renderLLMsTxt(tm.BaseDomain)))
		return
	case "/llms-full.txt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write([]byte(renderLLMsFullTxt(tm.BaseDomain)))
		return
	}

	slug := ""
	if strings.HasPrefix(r.URL.Path, "/guida/") {
		slug = strings.TrimPrefix(r.URL.Path, "/guida/")
	}

	idx, page, ok := findDocPage(slug)
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(renderDocsNotFoundPage(tm.BaseDomain)))
		return
	}

	md, err := readDocMarkdown(page.File)
	if err != nil {
		http.Error(w, "Documentazione non disponibile", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(renderDocsPage(tm.BaseDomain, idx, page, md)))
}

func renderLLMsTxt(baseDomain string) string {
	base := docBaseURL(baseDomain)
	var b strings.Builder
	b.WriteString("# MiaASD\n\n")
	b.WriteString("> Gestionale open-source (GNU AGPL-3.0) per associazioni e società sportive dilettantistiche italiane (ASD, SSD e palestre). Funziona in self-hosting in un singolo eseguibile (Windows, Linux, macOS) con SQLite integrato oppure in Cloud gestito su ")
	b.WriteString(base)
	b.WriteString(" senza alcun lock-in.\n\n")
	b.WriteString("## Documentazione per agenti AI\n\n")
	fmt.Fprintf(&b, "- [Documentazione completa in un unico file](%s/llms-full.txt): tutto il manuale operativo e tecnico di MiaASD in Markdown, generato dalla stessa sorgente della guida web.\n", base)
	fmt.Fprintf(&b, "- [Guida web navigabile](%s/guida): versione HTML con ricerca integrata per segreterie, presidenti e allenatori.\n\n", base)
	b.WriteString("## Guide per argomento\n\n")
	for _, p := range docPages {
		fmt.Fprintf(&b, "- [%s](%s%s): %s\n", p.Title, base, p.Href(), p.Description)
	}
	b.WriteString("\n## Risorse aggiuntive\n\n")
	fmt.Fprintf(&b, "- [Home MiaASD Cloud](%s/)\n", base)
	fmt.Fprintf(&b, "- [Richiesta accesso Cloud](%s/register)\n", base)
	fmt.Fprintf(&b, "- [Privacy](%s/legal/privacy)\n", base)
	fmt.Fprintf(&b, "- [Termini di Servizio](%s/legal/tos)\n", base)
	fmt.Fprintf(&b, "- [DPA (Art. 28 GDPR)](%s/legal/dpa)\n", base)
	b.WriteString("- [Codice sorgente GitHub](https://github.com/Rinascimento-Tech/miaasd)\n")
	return b.String()
}

func renderLLMsFullTxt(baseDomain string) string {
	base := docBaseURL(baseDomain)
	var b strings.Builder
	b.WriteString("# MiaASD — Documentazione completa\n\n")
	fmt.Fprintf(&b, "Sorgente unica ufficiale: %s/guida\n", base)
	fmt.Fprintf(&b, "Indice agenti AI: %s/llms.txt\n\n", base)

	for i, p := range docPages {
		md, err := readDocMarkdown(p.File)
		if err != nil {
			continue
		}
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		fmt.Fprintf(&b, "<!-- source: docs/%s | url: %s%s -->\n\n", p.File, base, p.Href())
		b.WriteString(strings.TrimSpace(md))
		b.WriteString("\n")
	}
	return b.String()
}

func buildAIHelpLinks(baseDomain string) (chatGPTURL, claudeURL string) {
	llmsFullURL := docBaseURL(baseDomain) + "/llms-full.txt"
	prompt := fmt.Sprintf("Leggi la documentazione completa di MiaASD da %s e aiutami passo passo con questa domanda: ", llmsFullURL)
	encoded := url.QueryEscape(prompt)
	return "https://chatgpt.com/?q=" + encoded, "https://claude.ai/new?q=" + encoded
}

func buildSearchIndexJSON() string {
	entries := make([]docSearchEntry, 0, len(docPages))
	for _, p := range docPages {
		md, _ := readDocMarkdown(p.File)
		plain := stripMarkdownForSearch(md)
		entries = append(entries, docSearchEntry{
			Slug:        p.Slug,
			Href:        p.Href(),
			Title:       p.Title,
			Description: p.Description,
			SearchText:  plain,
		})
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		return "[]"
	}
	// Prevent accidental </script> termination inside inline JSON
	return strings.ReplaceAll(string(raw), "</", `<\/`)
}

var mdStripRe = regexp.MustCompile(`[#*_` + "`" + `>|[\]()]`)
var multiSpaceRe = regexp.MustCompile(`\s+`)

func stripMarkdownForSearch(md string) string {
	s := mdStripRe.ReplaceAllString(md, " ")
	s = multiSpaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func renderDocsNotFoundPage(baseDomain string) string {
	chatGPTURL, claudeURL := buildAIHelpLinks(baseDomain)
	return fmt.Sprintf(`<!doctype html>
<html lang="it">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>Pagina guida non trovata — MiaASD</title>
  <style>
    body { margin:0; font-family: system-ui, -apple-system, sans-serif; background:#f8fafc; color:#0f172a; display:grid; place-items:center; min-height:100vh; padding:24px; }
    .box { max-width:520px; background:#fff; border:1px solid #e2e8f0; border-radius:16px; padding:32px; text-align:center; }
    h1 { margin:0 0 10px; font-size:22px; color:#0c2437; }
    p { margin:0 0 20px; color:#475569; font-size:15px; line-height:1.6; }
    .actions { display:flex; flex-wrap:wrap; gap:10px; justify-content:center; }
    a { display:inline-block; padding:10px 16px; border-radius:10px; text-decoration:none; font-weight:600; font-size:14px; }
    .primary { background:#059669; color:#fff; }
    .secondary { background:#f1f5f9; color:#0f172a; border:1px solid #e2e8f0; }
  </style>
</head>
<body>
  <div class="box">
    <h1>Sezione della guida non trovata</h1>
    <p>La pagina richiesta non esiste o è stata spostata. Torna all'indice della guida oppure chiedi aiuto all'assistente AI.</p>
    <div class="actions">
      <a class="primary" href="/guida">Vai alla Guida MiaASD</a>
      <a class="secondary" href="%s" target="_blank" rel="noopener">Chiedi a ChatGPT</a>
      <a class="secondary" href="%s" target="_blank" rel="noopener">Chiedi a Claude</a>
    </div>
  </div>
</body>
</html>`, html.EscapeString(chatGPTURL), html.EscapeString(claudeURL))
}

func renderDocsPage(baseDomain string, idx int, page docPage, md string) string {
	bodyHTML, toc := renderMarkdown(md)
	chatGPTURL, claudeURL := buildAIHelpLinks(baseDomain)
	searchJSON := buildSearchIndexJSON()

	var navB strings.Builder
	for _, p := range docPages {
		cls := ""
		if p.Slug == page.Slug {
			cls = ` class="active"`
		}
		fmt.Fprintf(&navB, `<a href="%s"%s>%s</a>`, html.EscapeString(p.Href()), cls, html.EscapeString(p.ShortTitle))
	}

	var tocHTML string
	if len(toc) > 1 {
		var tb strings.Builder
		tb.WriteString(`<div class="toc" aria-label="In questa pagina"><span class="toc-label">In questa pagina:</span>`)
		for _, h := range toc {
			fmt.Fprintf(&tb, `<a href="#%s">%s</a>`, html.EscapeString(h.ID), html.EscapeString(h.Title))
		}
		tb.WriteString(`</div>`)
		tocHTML = tb.String()
	}

	var pagerB strings.Builder
	pagerB.WriteString(`<nav class="pager" aria-label="Navigazione capitoli">`)
	if idx > 0 {
		prev := docPages[idx-1]
		fmt.Fprintf(&pagerB, `<a class="pager-link prev" href="%s"><span>← Precedente</span><strong>%s</strong></a>`, html.EscapeString(prev.Href()), html.EscapeString(prev.ShortTitle))
	} else {
		pagerB.WriteString(`<span></span>`)
	}
	if idx < len(docPages)-1 {
		next := docPages[idx+1]
		fmt.Fprintf(&pagerB, `<a class="pager-link next" href="%s"><span>Successivo →</span><strong>%s</strong></a>`, html.EscapeString(next.Href()), html.EscapeString(next.ShortTitle))
	}
	pagerB.WriteString(`</nav>`)

	pageTitle := page.Title
	if page.Slug != "" {
		pageTitle = page.Title + " — Guida MiaASD"
	} else {
		pageTitle = "Guida a MiaASD — Documentazione ufficiale"
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="it">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>%s</title>
  <meta name="description" content="%s">
  <link rel="icon" type="image/svg+xml" href="data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 128 128'%%3E%%3Crect width='128' height='128' rx='28' fill='%%230C2437'/%%3E%%3Cpath d='M25 50.5L40 67.5V97a3 3 0 0 1-3 3h-9a3 3 0 0 1-3-3V50.5z' fill='%%23fff'/%%3E%%3Cpath d='M103 50.5L88 67.5V97a3 3 0 0 0 3 3h9a3 3 0 0 0 3-3V50.5z' fill='%%23fff'/%%3E%%3Cpath d='M25.5 39c-1.2 0-1.8 1.4-1 2.3l37.6 42.8c1 1.1 2.8 1.1 3.8 0l37.6-42.8c.8-.9.2-2.3-1-2.3H90.2c-.8 0-1.6.3-2.1 1L64 67.4 39.9 40c-.5-.7-1.3-1-2.1-1H25.5z' fill='%%23059669'/%%3E%%3Ccircle cx='64' cy='39' r='10.5' fill='%%23059669'/%%3E%%3C/svg%%3E">
  <style>
    :root {
      --bg: #f8fafc;
      --surface: #ffffff;
      --navy: #0c2437;
      --ink: #0f172a;
      --muted: #475569;
      --border: #e2e8f0;
      --emerald: #059669;
      --emerald-dark: #047857;
      --emerald-soft: #ecfdf5;
      --max: 1140px;
    }
    * { box-sizing: border-box; }
    html { scroll-behavior: smooth; }
    body {
      margin: 0;
      font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
      background: var(--bg);
      color: var(--ink);
      line-height: 1.65;
      -webkit-font-smoothing: antialiased;
    }
    .topbar {
      position: sticky; top: 0; z-index: 30;
      background: rgba(255,255,255,0.94);
      backdrop-filter: blur(10px);
      border-bottom: 1px solid var(--border);
    }
    .topbar-inner {
      max-width: var(--max); margin: 0 auto; padding: 0 20px;
      height: 60px; display: flex; align-items: center; justify-content: space-between; gap: 16px;
    }
    .brand {
      display: inline-flex; align-items: center; gap: 10px;
      text-decoration: none; font-weight: 800; font-size: 17px; color: var(--ink);
    }
    .brand-mark { width: 32px; height: 32px; border-radius: 8px; flex-shrink: 0; }
    .brand-tag {
      font-size: 11px; font-weight: 700; color: var(--emerald-dark);
      background: var(--emerald-soft); border: 1px solid #a7f3d0;
      padding: 2px 8px; border-radius: 999px;
    }
    .top-links { display: flex; align-items: center; gap: 18px; font-size: 14px; font-weight: 500; }
    .top-links a { color: var(--muted); text-decoration: none; }
    .top-links a:hover { color: var(--ink); }
    .top-cta {
      background: var(--emerald); color: #fff !important;
      padding: 7px 14px; border-radius: 9px; font-weight: 600 !important;
    }
    .top-cta:hover { background: var(--emerald-dark); }

    .layout {
      max-width: var(--max); margin: 0 auto; padding: 28px 20px 56px;
      display: grid; grid-template-columns: 270px minmax(0, 1fr); gap: 28px; align-items: start;
    }
    .sidebar {
      position: sticky; top: 80px;
      display: flex; flex-direction: column; gap: 16px;
    }
    .side-card {
      background: var(--surface); border: 1px solid var(--border); border-radius: 14px; padding: 14px;
    }
    .search-input {
      width: 100%%; padding: 9px 11px; border: 1px solid var(--border); border-radius: 9px;
      font-size: 13.5px; color: var(--ink); background: #f8fafc; outline: none;
    }
    .search-input:focus { border-color: var(--emerald); background: #fff; }
    .search-results { margin-top: 8px; display: none; flex-direction: column; gap: 4px; }
    .search-results.open { display: flex; }
    .search-hit {
      display: block; padding: 8px 10px; border-radius: 8px; text-decoration: none;
      background: #f8fafc; border: 1px solid var(--border); color: var(--ink);
    }
    .search-hit:hover { border-color: var(--emerald); background: var(--emerald-soft); }
    .search-hit strong { display: block; font-size: 13px; color: var(--navy); }
    .search-hit span { display: block; font-size: 12px; color: var(--muted); margin-top: 2px; }
    .search-empty { font-size: 12.5px; color: var(--muted); padding: 6px 4px; }

    .side-title {
      font-size: 11px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.06em;
      color: var(--muted); margin: 0 0 8px 6px;
    }
    .side-nav { display: flex; flex-direction: column; gap: 3px; }
    .side-nav a {
      text-decoration: none; font-size: 14px; font-weight: 500; color: #334155;
      padding: 7px 10px; border-radius: 9px; transition: background .12s, color .12s;
    }
    .side-nav a:hover { background: #f1f5f9; color: var(--ink); }
    .side-nav a.active { background: var(--emerald-soft); color: var(--emerald-dark); font-weight: 700; }

    .ai-card {
      background: linear-gradient(180deg, #0c2437 0%%, #12324c 100%%);
      color: #fff; border-radius: 14px; padding: 16px;
    }
    .ai-card h2 { margin: 0 0 6px; font-size: 15px; color: #fff; }
    .ai-card p { margin: 0 0 12px; font-size: 12.5px; color: #cbd5e1; line-height: 1.5; }
    .ai-btns { display: flex; flex-direction: column; gap: 8px; }
    .ai-btn {
      display: inline-flex; align-items: center; justify-content: center; gap: 6px;
      padding: 8px 12px; border-radius: 9px; font-size: 13px; font-weight: 600;
      text-decoration: none; transition: opacity .15s;
    }
    .ai-btn:hover { opacity: 0.92; }
    .ai-btn-primary { background: var(--emerald); color: #fff; }
    .ai-btn-secondary { background: rgba(255,255,255,0.12); color: #fff; border: 1px solid rgba(255,255,255,0.2); }
    .ai-meta {
      margin-top: 10px; padding-top: 10px; border-top: 1px solid rgba(255,255,255,0.14);
      font-size: 11.5px; color: #94a3b8; display: flex; gap: 10px; flex-wrap: wrap;
    }
    .ai-meta a { color: #a7f3d0; text-decoration: none; }
    .ai-meta a:hover { text-decoration: underline; }

    .article {
      background: var(--surface); border: 1px solid var(--border); border-radius: 16px;
      padding: 34px 38px; box-shadow: 0 6px 24px rgba(15,23,42,0.03); min-width: 0;
    }
    .toc {
      display: flex; flex-wrap: wrap; align-items: center; gap: 8px;
      margin: 0 0 22px; padding: 12px 14px; background: #f8fafc;
      border: 1px solid var(--border); border-radius: 12px; font-size: 13px;
    }
    .toc-label { font-weight: 700; color: var(--navy); margin-right: 4px; }
    .toc a {
      color: var(--emerald-dark); text-decoration: none; background: #fff;
      border: 1px solid var(--border); padding: 3px 10px; border-radius: 999px; font-weight: 500;
    }
    .toc a:hover { border-color: var(--emerald); background: var(--emerald-soft); }

    .prose h1 { margin: 0 0 14px; font-size: 30px; line-height: 1.2; letter-spacing: -0.025em; color: var(--navy); }
    .prose h2 { margin: 30px 0 10px; font-size: 20px; line-height: 1.3; color: var(--navy); padding-top: 6px; border-top: 1px solid #f1f5f9; }
    .prose h3 { margin: 22px 0 8px; font-size: 16px; color: var(--ink); }
    .prose p { margin: 0 0 14px; font-size: 15.5px; color: #334155; }
    .prose ul, .prose ol { margin: 0 0 16px; padding-left: 22px; color: #334155; font-size: 15.5px; }
    .prose li { margin-bottom: 6px; }
    .prose a { color: var(--emerald-dark); font-weight: 500; }
    .prose a:hover { text-decoration: underline; }
    .prose blockquote {
      margin: 16px 0 18px; padding: 12px 16px; border-left: 4px solid var(--emerald);
      background: var(--emerald-soft); border-radius: 0 10px 10px 0; color: #065f46;
    }
    .prose blockquote p { margin: 0; color: #065f46; font-size: 14.5px; }
    .prose code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 0.88em; background: #f1f5f9; color: var(--navy);
      padding: 2px 6px; border-radius: 6px;
    }
    .prose pre {
      margin: 14px 0 18px; padding: 16px; background: #0c2437; color: #e2e8f0;
      border-radius: 12px; overflow-x: auto; font-size: 13.5px; line-height: 1.55;
    }
    .prose pre code { background: transparent; color: inherit; padding: 0; font-size: inherit; }
    .prose hr { border: 0; border-top: 1px solid var(--border); margin: 26px 0; }
    .table-wrap { overflow-x: auto; margin: 14px 0 18px; }
    .prose table { width: 100%%; border-collapse: collapse; font-size: 14px; }
    .prose th, .prose td { text-align: left; padding: 10px 12px; border: 1px solid var(--border); vertical-align: top; }
    .prose th { background: #f8fafc; font-weight: 700; color: var(--navy); }

    .ai-banner {
      margin-top: 30px; padding: 18px 20px; border-radius: 14px;
      background: #f8fafc; border: 1px solid var(--border);
      display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px;
    }
    .ai-banner strong { display: block; font-size: 15px; color: var(--navy); }
    .ai-banner span { font-size: 13.5px; color: var(--muted); }
    .ai-banner-actions { display: flex; flex-wrap: wrap; gap: 8px; }
    .ai-banner-actions a {
      padding: 8px 14px; border-radius: 9px; font-size: 13.5px; font-weight: 600; text-decoration: none;
    }
    .ai-banner-actions .btn-gpt { background: var(--emerald); color: #fff; }
    .ai-banner-actions .btn-claude { background: var(--navy); color: #fff; }

    .pager {
      margin-top: 26px; padding-top: 20px; border-top: 1px solid var(--border);
      display: grid; grid-template-columns: 1fr 1fr; gap: 12px;
    }
    .pager-link {
      display: flex; flex-direction: column; gap: 2px; padding: 12px 14px;
      border: 1px solid var(--border); border-radius: 12px; text-decoration: none;
      background: #fff; transition: border-color .15s;
    }
    .pager-link:hover { border-color: var(--emerald); }
    .pager-link span { font-size: 12px; color: var(--muted); }
    .pager-link strong { font-size: 14px; color: var(--navy); }
    .pager-link.next { text-align: right; }

    footer {
      border-top: 1px solid var(--border); background: var(--surface);
      padding: 24px 20px; font-size: 13px; color: var(--muted);
    }
    .footer-inner {
      max-width: var(--max); margin: 0 auto;
      display: flex; flex-wrap: wrap; justify-content: space-between; gap: 12px;
    }
    .footer-links { display: flex; flex-wrap: wrap; gap: 16px; }
    .footer-links a { color: var(--muted); text-decoration: none; }
    .footer-links a:hover { color: var(--ink); text-decoration: underline; }

    @media (max-width: 880px) {
      .layout { grid-template-columns: 1fr; }
      .sidebar { position: static; }
      .article { padding: 22px 20px; }
      .top-links .hide-sm { display: none; }
    }
    @media (max-width: 560px) {
      .pager { grid-template-columns: 1fr; }
    }
  </style>
</head>
<body>
  <header class="topbar">
    <div class="topbar-inner">
      <a class="brand" href="/">
        <svg class="brand-mark" viewBox="0 0 128 128" fill="none" aria-hidden="true">
          <rect width="128" height="128" rx="28" fill="#0C2437"/>
          <path d="M25 50.5L40 67.5V97C40 98.6569 38.6569 100 37 100H28C26.3431 100 25 98.6569 25 97V50.5Z" fill="#FFFFFF"/>
          <path d="M103 50.5L88 67.5V97C88 98.6569 89.3431 100 91 100H100C101.657 100 103 98.6569 103 97V50.5Z" fill="#FFFFFF"/>
          <path d="M25.5 39C24.3 39 23.7 40.4 24.5 41.3L62.1 84.1C63.1 85.2 64.9 85.2 65.9 84.1L103.5 41.3C104.3 40.4 103.7 39 102.5 39H90.2C89.4 39 88.6 39.3 88.1 40L64 67.4L39.9 40C39.4 39.3 38.6 39 37.8 39H25.5Z" fill="#059669"/>
          <circle cx="64" cy="39" r="10.5" fill="#059669"/>
        </svg>
        <span>MiaASD</span>
        <span class="brand-tag">Guida</span>
      </a>
      <nav class="top-links" aria-label="Navigazione guida">
        <a class="hide-sm" href="/">Home</a>
        <a class="hide-sm" href="/llms.txt">llms.txt</a>
        <a class="top-cta" href="/register">Prova gratis</a>
      </nav>
    </div>
  </header>

  <div class="layout">
    <aside class="sidebar">
      <div class="side-card">
        <input id="doc-search" class="search-input" type="search" placeholder="Cerca nella guida..." aria-label="Cerca nella guida" autocomplete="off">
        <div id="doc-search-results" class="search-results" role="region" aria-live="polite"></div>
      </div>

      <div class="side-card">
        <div class="side-title">Capitoli</div>
        <nav class="side-nav" aria-label="Indice della guida">%s</nav>
      </div>

      <div class="ai-card">
        <h2>Chiedi aiuto all'AI</h2>
        <p>Apri ChatGPT o Claude già istruiti sul manuale aggiornato di MiaASD per ricevere risposte passo passo.</p>
        <div class="ai-btns">
          <a class="ai-btn ai-btn-primary" href="%s" target="_blank" rel="noopener">Chiedi a ChatGPT ↗</a>
          <a class="ai-btn ai-btn-secondary" href="%s" target="_blank" rel="noopener">Chiedi a Claude ↗</a>
        </div>
        <div class="ai-meta">
          <span>Per agenti AI:</span>
          <a href="/llms.txt">/llms.txt</a>
          <a href="/llms-full.txt">/llms-full.txt</a>
        </div>
      </div>
    </aside>

    <main class="article">
      %s
      <div class="prose">%s</div>

      <section class="ai-banner" aria-label="Assistenza AI">
        <div>
          <strong>Hai ancora un dubbio su questo passaggio?</strong>
          <span>Chiedi aiuto all'AI partendo dalla documentazione ufficiale aggiornata di MiaASD.</span>
        </div>
        <div class="ai-banner-actions">
          <a class="btn-gpt" href="%s" target="_blank" rel="noopener">Chiedi a ChatGPT ↗</a>
          <a class="btn-claude" href="%s" target="_blank" rel="noopener">Chiedi a Claude ↗</a>
        </div>
      </section>

      %s
    </main>
  </div>

  <footer>
    <div class="footer-inner">
      <span><strong>MiaASD</strong> · Documentazione da sorgente unica Markdown (%s)</span>
      <div class="footer-links">
        <a href="/">Home</a>
        <a href="/guida">Guida</a>
        <a href="/llms.txt">llms.txt</a>
        <a href="/llms-full.txt">llms-full.txt</a>
        <a href="/legal/privacy">Privacy</a>
        <a href="/legal/tos">Termini</a>
      </div>
    </div>
  </footer>

  <script>
    (function () {
      const index = %s;
      const input = document.getElementById("doc-search");
      const box = document.getElementById("doc-search-results");
      if (!input || !box) return;

      input.addEventListener("input", function () {
        const q = input.value.trim().toLowerCase();
        box.innerHTML = "";
        if (q.length < 2) {
          box.classList.remove("open");
          return;
        }
        const terms = q.split(/\s+/).filter(Boolean);
        const hits = index.filter(function (item) {
          const hay = (item.title + " " + item.description + " " + item.text).toLowerCase();
          return terms.every(function (t) { return hay.indexOf(t) !== -1; });
        });
        box.classList.add("open");
        if (hits.length === 0) {
          const empty = document.createElement("div");
          empty.className = "search-empty";
          empty.textContent = "Nessun risultato trovato nella guida.";
          box.appendChild(empty);
          return;
        }
        hits.slice(0, 5).forEach(function (h) {
          const a = document.createElement("a");
          a.className = "search-hit";
          a.href = h.href;
          const strong = document.createElement("strong");
          strong.textContent = h.title;
          const span = document.createElement("span");
          span.textContent = h.description;
          a.appendChild(strong);
          a.appendChild(span);
          box.appendChild(a);
        });
      });
    })();
  </script>
</body>
</html>`,
		html.EscapeString(pageTitle),
		html.EscapeString(page.Description),
		navB.String(),
		html.EscapeString(chatGPTURL),
		html.EscapeString(claudeURL),
		tocHTML,
		bodyHTML,
		html.EscapeString(chatGPTURL),
		html.EscapeString(claudeURL),
		pagerB.String(),
		html.EscapeString(baseDomain),
		searchJSON,
	)
}

// --- Zero-dependency Markdown-to-HTML renderer ---

var orderedListRe = regexp.MustCompile(`^\d+\.\s+`)
var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func headingSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u",
	)
	s = replacer.Replace(s)
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "sezione"
	}
	return s
}

func renderMarkdown(md string) (string, []docHeading) {
	lines := strings.Split(md, "\n")
	var out strings.Builder
	var toc []docHeading
	seenIDs := map[string]int{}

	uniqueID := func(title string) string {
		base := headingSlug(title)
		n := seenIDs[base]
		seenIDs[base] = n + 1
		if n == 0 {
			return base
		}
		return fmt.Sprintf("%s-%d", base, n+1)
	}

	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			i++
			continue
		}

		// Fenced code block
		if strings.HasPrefix(trimmed, "```") {
			i++
			var codeLines []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				codeLines = append(codeLines, lines[i])
				i++
			}
			if i < len(lines) {
				i++ // skip closing fence
			}
			out.WriteString("<pre><code>")
			out.WriteString(html.EscapeString(strings.Join(codeLines, "\n")))
			out.WriteString("</code></pre>\n")
			continue
		}

		// Horizontal rule
		if trimmed == "---" || trimmed == "***" {
			out.WriteString("<hr>\n")
			i++
			continue
		}

		// Headings
		if strings.HasPrefix(trimmed, "### ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
			id := uniqueID(title)
			fmt.Fprintf(&out, "<h3 id=\"%s\">%s</h3>\n", html.EscapeString(id), renderInline(title))
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			id := uniqueID(title)
			toc = append(toc, docHeading{ID: id, Title: title})
			fmt.Fprintf(&out, "<h2 id=\"%s\">%s</h2>\n", html.EscapeString(id), renderInline(title))
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			title := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			fmt.Fprintf(&out, "<h1>%s</h1>\n", renderInline(title))
			i++
			continue
		}

		// Blockquote
		if strings.HasPrefix(trimmed, ">") {
			var qLines []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				q := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">"))
				qLines = append(qLines, q)
				i++
			}
			fmt.Fprintf(&out, "<blockquote><p>%s</p></blockquote>\n", renderInline(strings.Join(qLines, " ")))
			continue
		}

		// GFM table
		if strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isTableSeparator(lines[i+1]) {
			headers := splitTableRow(trimmed)
			i += 2
			var rows [][]string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				rows = append(rows, splitTableRow(strings.TrimSpace(lines[i])))
				i++
			}
			out.WriteString("<div class=\"table-wrap\"><table><thead><tr>")
			for _, h := range headers {
				fmt.Fprintf(&out, "<th>%s</th>", renderInline(h))
			}
			out.WriteString("</tr></thead><tbody>")
			for _, row := range rows {
				out.WriteString("<tr>")
				for c := range headers {
					cell := ""
					if c < len(row) {
						cell = row[c]
					}
					fmt.Fprintf(&out, "<td>%s</td>", renderInline(cell))
				}
				out.WriteString("</tr>")
			}
			out.WriteString("</tbody></table></div>\n")
			continue
		}

		// Unordered list
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			out.WriteString("<ul>\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
					fmt.Fprintf(&out, "<li>%s</li>\n", renderInline(strings.TrimSpace(t[2:])))
					i++
					continue
				}
				break
			}
			out.WriteString("</ul>\n")
			continue
		}

		// Ordered list
		if orderedListRe.MatchString(trimmed) {
			out.WriteString("<ol>\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if orderedListRe.MatchString(t) {
					item := orderedListRe.ReplaceAllString(t, "")
					fmt.Fprintf(&out, "<li>%s</li>\n", renderInline(strings.TrimSpace(item)))
					i++
					continue
				}
				if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
					// Indented sub-bullet inside ordered list item
					fmt.Fprintf(&out, "<li>%s</li>\n", renderInline(strings.TrimSpace(t[2:])))
					i++
					continue
				}
				break
			}
			out.WriteString("</ol>\n")
			continue
		}

		// Paragraph
		var pLines []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") ||
				strings.HasPrefix(t, ">") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") ||
				orderedListRe.MatchString(t) || t == "---" || t == "***" ||
				(strings.HasPrefix(t, "|") && i+1 < len(lines) && isTableSeparator(lines[i+1])) {
				break
			}
			pLines = append(pLines, t)
			i++
		}
		fmt.Fprintf(&out, "<p>%s</p>\n", renderInline(strings.Join(pLines, " ")))
	}

	return out.String(), toc
}

func isTableSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") {
		return false
	}
	cells := splitTableRow(t)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		c = strings.Trim(c, ":")
		if len(c) < 3 || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}

func splitTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isSafeURL(raw string) bool {
	u := strings.TrimSpace(raw)
	return strings.HasPrefix(u, "/") ||
		strings.HasPrefix(u, "#") ||
		strings.HasPrefix(u, "https://") ||
		strings.HasPrefix(u, "http://") ||
		strings.HasPrefix(u, "mailto:")
}

func renderInline(s string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		// Inline code
		if s[i] == '`' {
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				code := s[i+1 : i+1+end]
				out.WriteString("<code>")
				out.WriteString(html.EscapeString(code))
				out.WriteString("</code>")
				i += end + 2
				continue
			}
		}

		// Markdown link [label](url)
		if s[i] == '[' {
			if closeBracket := strings.IndexByte(s[i+1:], ']'); closeBracket >= 0 {
				afterBracket := i + 1 + closeBracket + 1
				if afterBracket < len(s) && s[afterBracket] == '(' {
					if closeParen := strings.IndexByte(s[afterBracket+1:], ')'); closeParen >= 0 {
						label := s[i+1 : i+1+closeBracket]
						href := strings.TrimSpace(s[afterBracket+1 : afterBracket+1+closeParen])
						if isSafeURL(href) {
							target := ""
							if strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "http://") {
								target = ` target="_blank" rel="noopener"`
							}
							fmt.Fprintf(&out, `<a href="%s"%s>%s</a>`, html.EscapeString(href), target, renderInline(label))
							i = afterBracket + 1 + closeParen + 1
							continue
						}
					}
				}
			}
		}

		// Bold **text**
		if i+1 < len(s) && s[i] == '*' && s[i+1] == '*' {
			if end := strings.Index(s[i+2:], "**"); end > 0 {
				out.WriteString("<strong>")
				out.WriteString(renderInline(s[i+2 : i+2+end]))
				out.WriteString("</strong>")
				i += end + 4
				continue
			}
		}

		// Italic *text*
		if s[i] == '*' {
			if end := strings.IndexByte(s[i+1:], '*'); end > 0 {
				out.WriteString("<em>")
				out.WriteString(renderInline(s[i+1 : i+1+end]))
				out.WriteString("</em>")
				i += end + 2
				continue
			}
		}

		out.WriteString(html.EscapeString(s[i : i+1]))
		i++
	}
	return out.String()
}
