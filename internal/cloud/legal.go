package cloud

import (
	"fmt"
	"html"
)

func renderLegalPage(title, baseDomain, bodyHTML string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="it">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>%s — MiaASD</title>
  <style>
    :root { --bg:#f8fafc; --surface:#fff; --navy:#0c2437; --ink:#0f172a; --muted:#475569; --border:#e2e8f0; --emerald:#059669; }
    * { box-sizing: border-box; }
    body { margin:0; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background:var(--bg); color:var(--ink); line-height:1.65; }
    .wrap { max-width: 760px; margin: 36px auto; padding: 0 20px; }
    .card { background:var(--surface); border:1px solid var(--border); border-radius:16px; padding:32px; }
    .top { display:flex; align-items:center; justify-content:space-between; gap:12px; margin-bottom:24px; padding-bottom:16px; border-bottom:1px solid var(--border); }
    .brand { display:inline-flex; align-items:center; gap:10px; font-weight:800; font-size:17px; color:var(--ink); text-decoration:none; }
    .back { font-size:14px; color:var(--emerald); text-decoration:none; font-weight:600; }
    .back:hover { text-decoration:underline; }
    h1 { margin:0 0 8px; font-size:26px; letter-spacing:-0.02em; }
    .meta { font-size:13px; color:var(--muted); margin:0 0 24px; }
    h2 { font-size:17px; margin:24px 0 8px; }
    p, li { font-size:15px; color:#334155; }
    ul { padding-left:20px; }
    a { color:var(--emerald); }
  </style>
</head>
<body>
  <div class="wrap">
    <div class="card">
      <div class="top">
        <a class="brand" href="/">MiaASD</a>
        <a class="back" href="/register">Torna alla registrazione</a>
      </div>
      <h1>%s</h1>
      <p class="meta">Servizio gestito su %s · Rinascimento Tech</p>
      %s
    </div>
  </div>
</body>
</html>`, html.EscapeString(title), html.EscapeString(title), html.EscapeString(baseDomain), bodyHTML)
}

const legalTosBodyHTML = `
<h2>1. Oggetto del servizio</h2>
<p>MiaASD Cloud fornisce uno spazio dedicato e isolato (database SQLite per singola associazione) per la gestione amministrativa e sportiva di ASD, SSD e palestre. L'accesso al servizio in anteprima è soggetto ad approvazione manuale da parte dell'amministratore.</p>

<h2>2. Proprietà dei dati e Zero Lock-in</h2>
<p>Tutti i dati inseriti dall'associazione restano di sua esclusiva proprietà. L'associazione può esportare in qualsiasi momento il backup completo del proprio database SQLite e degli allegati, anche in caso di scadenza o sospensione del piano Cloud, e proseguire in autonomia con la versione open source self-hosted (GNU AGPL-3.0).</p>

<h2>3. Responsabilità dell'utente</h2>
<p>Il referente che richiede l'attivazione dichiara di operare per conto della società/associazione indicata e si impegna a utilizzare il servizio in conformità alla normativa vigente (incluso il GDPR per i dati dei soci e dei certificati medici) e a non abusare delle risorse condivise.</p>

<h2>4. Disponibilità e contatti</h2>
<p>Il servizio è fornito "così com'è" in fase di anteprima/prova gratuita. Per supporto, segnalazioni o cancellazione dello spazio scrivi a <a href="mailto:info@rinascimento-tech.it">info@rinascimento-tech.it</a>.</p>
`

const legalPrivacyBodyHTML = `
<h2>1. Titolare del trattamento</h2>
<p>I dati forniti nel modulo di richiesta accesso (nome della società, nome del referente, indirizzo email, eventuali note e indirizzo IP ai fini di sicurezza anti-abuso) sono trattati da <strong>Rinascimento Tech</strong> (<a href="mailto:info@rinascimento-tech.it">info@rinascimento-tech.it</a>).</p>

<h2>2. Finalità e base giuridica</h2>
<ul>
  <li>Valutare e approvare la richiesta di attivazione dello spazio MiaASD Cloud.</li>
  <li>Creare e gestire l'istanza dedicata e inviare comunicazioni tecniche di servizio.</li>
  <li>Prevenire abusi e registrazioni automatizzate (rate limit e verifica anti-bot).</li>
</ul>

<h2>3. Conservazione e isolamento dei dati</h2>
<p>Ogni associazione approvata dispone di un database SQLite separato su server UE. Le richieste rifiutate o non approvate non generano alcun database e possono essere cancellate su richiesta in qualsiasi momento.</p>

<h2>4. Diritti dell'interessato</h2>
<p>Puoi richiedere accesso, rettifica, esportazione o cancellazione dei tuoi dati scrivendo a <a href="mailto:info@rinascimento-tech.it">info@rinascimento-tech.it</a>.</p>
`
