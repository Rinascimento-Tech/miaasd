package cloud

import (
	"fmt"
	"html"
)

func renderLegalPage(title, baseDomain, activeSlug, bodyHTML string) string {
	navItem := func(slug, label string) string {
		cls := ""
		if slug == activeSlug {
			cls = ` class="active"`
		}
		return fmt.Sprintf(`<a href="/legal/%s"%s>%s</a>`, slug, cls, label)
	}
	navHTML := navItem("privacy", "Informativa Privacy") + navItem("tos", "Termini di Servizio") + navItem("dpa", "DPA (Art. 28 GDPR)")

	return fmt.Sprintf(`<!doctype html>
<html lang="it">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>%s — MiaASD</title>
  <link rel="icon" type="image/svg+xml" href="data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 128 128'%%3E%%3Crect width='128' height='128' rx='28' fill='%%230C2437'/%%3E%%3Cpath d='M25 50.5L40 67.5V97a3 3 0 0 1-3 3h-9a3 3 0 0 1-3-3V50.5z' fill='%%23fff'/%%3E%%3Cpath d='M103 50.5L88 67.5V97a3 3 0 0 0 3 3h9a3 3 0 0 0 3-3V50.5z' fill='%%23fff'/%%3E%%3Cpath d='M25.5 39c-1.2 0-1.8 1.4-1 2.3l37.6 42.8c1 1.1 2.8 1.1 3.8 0l37.6-42.8c.8-.9.2-2.3-1-2.3H90.2c-.8 0-1.6.3-2.1 1L64 67.4 39.9 40c-.5-.7-1.3-1-2.1-1H25.5z' fill='%%23059669'/%%3E%%3Ccircle cx='64' cy='39' r='10.5' fill='%%23059669'/%%3E%%3C/svg%%3E">
  <style>
    :root { --bg:#f8fafc; --surface:#fff; --navy:#0c2437; --ink:#0f172a; --muted:#475569; --border:#e2e8f0; --emerald:#059669; --emerald-dark:#047857; --emerald-soft:#ecfdf5; }
    * { box-sizing: border-box; }
    body { margin:0; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background:var(--bg); color:var(--ink); line-height:1.68; }
    .wrap { max-width: 820px; margin: 32px auto; padding: 0 20px 48px; }
    .card { background:var(--surface); border:1px solid var(--border); border-radius:16px; padding:34px; box-shadow: 0 6px 24px rgba(15,23,42,0.04); }
    .top { display:flex; align-items:center; justify-content:space-between; gap:12px; flex-wrap:wrap; margin-bottom:18px; padding-bottom:16px; border-bottom:1px solid var(--border); }
    .brand { display:inline-flex; align-items:center; gap:10px; font-weight:800; font-size:17px; color:var(--ink); text-decoration:none; }
    .back { font-size:14px; color:var(--emerald-dark); text-decoration:none; font-weight:600; }
    .back:hover { text-decoration:underline; }
    .legal-nav { display:flex; flex-wrap:wrap; gap:8px; margin-bottom:24px; }
    .legal-nav a { font-size:13px; font-weight:600; text-decoration:none; color:var(--muted); padding:6px 12px; border-radius:999px; border:1px solid var(--border); background:#fff; }
    .legal-nav a:hover { color:var(--ink); border-color:#cbd5e1; }
    .legal-nav a.active { background:var(--navy); color:#fff; border-color:var(--navy); }
    h1 { margin:0 0 6px; font-size:26px; letter-spacing:-0.02em; line-height:1.25; }
    .meta { font-size:13px; color:var(--muted); margin:0 0 24px; }
    h2 { font-size:17px; margin:26px 0 8px; color:var(--navy); }
    p, li { font-size:15px; color:#334155; }
    p { margin:0 0 12px; }
    ul { padding-left:20px; margin:0 0 14px; }
    li { margin-bottom:6px; }
    a { color:var(--emerald-dark); }
    .box { background:#f8fafc; border:1px solid var(--border); border-radius:12px; padding:14px 16px; margin:14px 0 18px; font-size:14px; }
    table { width:100%%; border-collapse:collapse; margin:12px 0 18px; font-size:14px; }
    th, td { text-align:left; padding:10px 12px; border:1px solid var(--border); vertical-align:top; }
    th { background:#f8fafc; font-weight:700; color:var(--navy); }
    .foot { margin-top:28px; padding-top:16px; border-top:1px solid var(--border); font-size:13px; color:var(--muted); display:flex; justify-content:space-between; flex-wrap:wrap; gap:10px; }
    @media (max-width: 600px) { .card { padding:22px; } }
  </style>
</head>
<body>
  <div class="wrap">
    <div class="card">
      <div class="top">
        <a class="brand" href="/">MiaASD Cloud</a>
        <a class="back" href="/register">← Torna alla richiesta di accesso</a>
      </div>
      <nav class="legal-nav" aria-label="Documenti legali">%s</nav>
      <h1>%s</h1>
      <p class="meta">Servizio gestito su %s · Ultimo aggiornamento: 16 dicembre 2026</p>
      %s
      <div class="foot">
        <span>Lorenzo Farnararo (Rinascimento Tech) · Firenze · P.IVA 07489860481</span>
        <span><a href="mailto:lorenzo.farnararo@gmail.com">lorenzo.farnararo@gmail.com</a> · PEC: <a href="mailto:lorenzo.farnararo@pec.cloud">lorenzo.farnararo@pec.cloud</a></span>
      </div>
    </div>
  </div>
</body>
</html>`, html.EscapeString(title), navHTML, html.EscapeString(title), html.EscapeString(baseDomain), bodyHTML)
}

const legalPrivacyBodyHTML = `
<div class="box">
  <strong>Titolare del trattamento:</strong> Lorenzo Farnararo (operante con il brand <em>Rinascimento Tech</em>)<br>
  <strong>Sede:</strong> Firenze (FI), Italia · <strong>Partita IVA:</strong> 07489860481<br>
  <strong>Email:</strong> <a href="mailto:lorenzo.farnararo@gmail.com">lorenzo.farnararo@gmail.com</a> ·
  <strong>PEC:</strong> <a href="mailto:lorenzo.farnararo@pec.cloud">lorenzo.farnararo@pec.cloud</a>
</div>

<h2>1. Ambito della presente informativa</h2>
<p>La presente informativa, resa ai sensi dell'art. 13 del Regolamento (UE) 2016/679 (<strong>GDPR</strong>), descrive il trattamento dei dati personali dei referenti, amministratori e visitatori che richiedono l'accesso o utilizzano il servizio gestito <strong>MiaASD Cloud</strong> (<code>miaasd.org</code> e sottodomini).</p>
<p><strong>Distinzione dei ruoli:</strong> per i dati personali dei soci, tesserati, atleti (anche minori), genitori/tutori e collaboratori sportivi inseriti dall'associazione all'interno del proprio spazio MiaASD, <strong>Titolare del trattamento è esclusivamente l'associazione/società sportiva (ASD/SSD)</strong>, mentre Lorenzo Farnararo opera quale <strong>Responsabile del trattamento</strong> ai sensi dell'art. 28 GDPR secondo quanto disciplinato nel <a href="/legal/dpa">DPA (Accordo sul trattamento dati)</a>.</p>

<h2>2. Categorie di dati trattati</h2>
<ul>
  <li><strong>Dati di richiesta accesso e account referente:</strong> nome e cognome del referente, denominazione della società sportiva (ASD/SSD), sottodominio richiesto, indirizzo email, eventuali note volontarie, data e ora di accettazione dei documenti legali.</li>
  <li><strong>Dati tecnici e di sicurezza:</strong> indirizzo IP (usato per rate limiting, prevenzione abusi e sicurezza dell'infrastruttura), log di accesso HTTP e dati di sessione tecnica.</li>
  <li><strong>Dati amministrativi e di fatturazione</strong> (solo in caso di attivazione di un piano a pagamento futuro): ragione sociale, codice fiscale/P.IVA, indirizzo di fatturazione e dati necessari agli adempimenti fiscali.</li>
</ul>

<h2>3. Finalità e basi giuridiche del trattamento</h2>
<table>
  <thead>
    <tr><th>Finalità</th><th>Base giuridica (GDPR)</th></tr>
  </thead>
  <tbody>
    <tr>
      <td>Valutazione e approvazione manuale della richiesta di accesso, attivazione e gestione dello spazio MiaASD Cloud, comunicazioni tecniche di servizio e supporto.</td>
      <td>Art. 6, par. 1, lett. b) — esecuzione di misure precontrattuali e del contratto di servizio.</td>
    </tr>
    <tr>
      <td>Sicurezza dell'infrastruttura, prevenzione di registrazioni automatizzate e abusi (rate limit, verifica anti-bot Proof-of-Work, log tecnici).</td>
      <td>Art. 6, par. 1, lett. f) — legittimo interesse del Titolare alla sicurezza e continuità del servizio.</td>
    </tr>
    <tr>
      <td>Adempimenti contabili, fiscali e normativi connessi a eventuali piani a pagamento.</td>
      <td>Art. 6, par. 1, lett. c) — adempimento di un obbligo legale.</td>
    </tr>
  </tbody>
</table>
<p>Il conferimento dei dati contrassegnati come obbligatori nel modulo di registrazione è necessario per valutare la richiesta e attivare lo spazio; in mancanza non sarà possibile procedere.</p>

<h2>4. Modalità del trattamento, cookie e assenza di profilazione</h2>
<p>I dati sono trattati con strumenti informatici e misure di sicurezza adeguate ai sensi dell'art. 32 GDPR (connessioni cifrate HTTPS/TLS, isolamento del database SQLite per ciascuna associazione, cookie di sessione strettamente tecnici <code>HttpOnly</code> e <code>SameSite</code>).</p>
<p>MiaASD Cloud <strong>non utilizza cookie di profilazione, pubblicitari o di tracciamento di terze parti</strong> e non effettua attività di profilazione o decisioni automatizzate ai sensi dell'art. 22 GDPR.</p>

<h2>5. Destinatari e trasferimenti verso Paesi terzi</h2>
<p>I dati non sono venduti né ceduti a terzi per finalità commerciali. Possono essere trattati esclusivamente da fornitori tecnici nominati responsabili/sub-responsabili del trattamento per l'erogazione del servizio:</p>
<ul>
  <li><strong>Hetzner Online GmbH</strong> (Germania, Unione Europea) — hosting VPS e conservazione dei database isolati su server situati nello Spazio Economico Europeo (SEE).</li>
  <li><strong>Cloudflare, Inc.</strong> — utilizzato esclusivamente per la risoluzione DNS autoritativa (modalità Solo DNS, senza proxy né transito del traffico applicativo).</li>
  <li><strong>Brevo (Sendinblue SAS)</strong> (Francia, Unione Europea) — invio email transazionali e notifiche tecniche di servizio (richieste di accesso, approvazioni, promemoria).</li>
  <li><strong>Stripe Payments Europe Ltd</strong> (Irlanda/UE, ove vengano attivati piani a pagamento).</li>
</ul>
<p>I dati applicativi e i database delle associazioni risiedono stabilmente in Unione Europea.</p>

<h2>6. Tempi di conservazione</h2>
<ul>
  <li><strong>Richieste di accesso non approvate o rifiutate:</strong> conservate per un massimo di <strong>90 giorni</strong> dalla decisione (salvo cancellazione anticipata su richiesta) e poi eliminate definitivamente.</li>
  <li><strong>Spazi approvati scaduti o cessati:</strong> periodo di grazia di <strong>30 giorni</strong> durante il quale l'associazione può scaricare il backup completo del proprio database SQLite; decorso tale termine, il database e gli allegati vengono cancellati in modo definitivo.</li>
  <li><strong>Log tecnici e di sicurezza (inclusi indirizzi IP):</strong> conservati per un massimo di <strong>30 giorni</strong>, salvo necessità di accertamento in caso di incidenti di sicurezza.</li>
  <li><strong>Dati fiscali e di fatturazione</strong> (se presenti): conservati per <strong>10 anni</strong> ai sensi dell'art. 2220 del Codice Civile.</li>
</ul>

<h2>7. Diritti dell'interessato</h2>
<p>In ogni momento puoi esercitare i diritti previsti dagli artt. 15–22 del GDPR (accesso, rettifica, cancellazione, limitazione, portabilità dei dati, opposizione al trattamento) scrivendo a <a href="mailto:lorenzo.farnararo@gmail.com">lorenzo.farnararo@gmail.com</a> oppure via PEC a <a href="mailto:lorenzo.farnararo@pec.cloud">lorenzo.farnararo@pec.cloud</a>.</p>
<p>Hai inoltre il diritto di proporre reclamo all'Autorità di controllo competente: <strong>Garante per la protezione dei dati personali</strong> (<a href="https://www.garanteprivacy.it" target="_blank" rel="noopener">www.garanteprivacy.it</a>).</p>
`

const legalTosBodyHTML = `
<div class="box">
  <strong>Fornitore del servizio:</strong> Lorenzo Farnararo (operante con il brand <em>Rinascimento Tech</em>)<br>
  <strong>Sede:</strong> Firenze (FI), Italia · <strong>Partita IVA:</strong> 07489860481<br>
  <strong>Contatti:</strong> <a href="mailto:lorenzo.farnararo@gmail.com">lorenzo.farnararo@gmail.com</a> · PEC: <a href="mailto:lorenzo.farnararo@pec.cloud">lorenzo.farnararo@pec.cloud</a>
</div>

<h2>1. Oggetto e natura del servizio</h2>
<p>I presenti Termini di Servizio disciplinano l'accesso e l'utilizzo del servizio gestito <strong>MiaASD Cloud</strong> (<code>miaasd.org</code> e relativi sottodomini dedicati), che mette a disposizione di associazioni sportive dilettantistiche (ASD), società sportive dilettantistiche (SSD) e palestre uno spazio gestionale isolato con database SQLite dedicato.</p>
<p>Il codice sorgente di MiaASD è distribuito come software open source con licenza <strong>GNU AGPL-3.0</strong>; chiunque può installarlo e utilizzarlo gratuitamente in modalità self-hosted sul proprio hardware in completa autonomia rispetto al servizio Cloud.</p>

<h2>2. Richiesta di accesso e approvazione manuale</h2>
<p>L'attivazione di uno spazio su MiaASD Cloud avviene previa richiesta tramite l'apposito modulo (<code>/register</code>) ed è soggetta ad <strong>approvazione manuale</strong> da parte del Fornitore. Il Fornitore si riserva la facoltà di non approvare richieste incomplete, non riconducibili a realtà sportive reali o incompatibili con la capacità operativa del servizio.</p>
<p>Dalla data di approvazione decorre un periodo di prova gratuito di 30 giorni senza obbligo di inserimento di carta di credito. Eventuali piani a pagamento futuri saranno attivati esclusivamente su esplicita adesione dell'associazione.</p>

<h2>3. Proprietà dei dati e garanzia "Zero Lock-in"</h2>
<p>Tutti i dati caricati dall'associazione restano di sua esclusiva proprietà. L'associazione ha diritto di scaricare in qualsiasi momento — anche in caso di scadenza o sospensione dello spazio Cloud — il backup completo del proprio database SQLite standard e dei relativi allegati per migrare verso la versione self-hosted o altro gestionale.</p>

<h2>4. Obblighi e responsabilità dell'associazione utente</h2>
<ul>
  <li>Il referente dichiara di agire per conto dell'associazione/società sportiva indicata e di fornire dati veritieri.</li>
  <li>L'associazione è unica responsabile della correttezza dei contenuti inseriti, della custodia delle credenziali di accesso e del rispetto della normativa applicabile (inclusa la normativa fiscale per ASD/SSD e il GDPR verso i propri soci, tesserati e minori).</li>
  <li>È vietato utilizzare il servizio per attività illecite, invio di spam, tentativi di intrusione o uso abusivo delle risorse condivise.</li>
</ul>

<h2>5. Disponibilità del servizio e limitazione di responsabilità</h2>
<p>Il servizio in fase di anteprima/prova è fornito secondo criteri di ragionevole diligenza tecnica, senza garanzie di continuità ininterrotta (SLA). Nei limiti consentiti dalla legge italiana, il Fornitore non risponde di danni indiretti, perdita di opportunità o malfunzionamenti derivanti da cause di forza maggiore o da uso improprio da parte dell'utente. Si raccomanda comunque all'associazione di eseguire periodicamente il backup locale dei propri dati tramite l'apposita funzione.</p>

<h2>6. Durata, sospensione e cessazione</h2>
<p>L'associazione può cessare l'utilizzo del servizio in qualsiasi momento richiedendo la chiusura dello spazio via email o PEC. Alla scadenza del periodo di prova o alla cessazione del servizio, lo spazio resta accessibile in sola lettura per <strong>30 giorni di grazia</strong> per consentire il download del backup SQLite; trascorso tale termine, tutti i dati dello spazio vengono eliminati definitivamente.</p>
<p>Il Fornitore può sospendere temporaneamente lo spazio in caso di violazione grave dei presenti Termini o di rischi per la sicurezza della piattaforma.</p>

<h2>7. Legge applicabile e foro competente</h2>
<p>I presenti Termini di Servizio sono regolati dalla <strong>legge italiana</strong>. Per qualsiasi controversia relativa all'interpretazione, esecuzione o risoluzione del presente accordo tra il Fornitore e l'associazione/società sportiva è competente in via esclusiva il <strong>Foro di Firenze</strong>.</p>
`

const legalDpaBodyHTML = `
<div class="box">
  <strong>Accordo sul Trattamento dei Dati Personali (DPA) ai sensi dell'art. 28 del Regolamento (UE) 2016/679 (GDPR)</strong><br>
  <strong>Titolare del trattamento:</strong> l'Associazione/Società Sportiva (ASD/SSD) richiedente lo spazio MiaASD Cloud.<br>
  <strong>Responsabile del trattamento:</strong> Lorenzo Farnararo (brand <em>Rinascimento Tech</em>), Firenze (FI), P.IVA 07489860481 — Email: <a href="mailto:lorenzo.farnararo@gmail.com">lorenzo.farnararo@gmail.com</a> · PEC: <a href="mailto:lorenzo.farnararo@pec.cloud">lorenzo.farnararo@pec.cloud</a>.
</div>

<h2>1. Oggetto, durata, natura e finalità</h2>
<p>Con l'accettazione del presente DPA in fase di registrazione a MiaASD Cloud, il Titolare nomina Lorenzo Farnararo quale <strong>Responsabile del trattamento</strong> ai sensi dell'art. 28 GDPR esclusivamente per l'erogazione, l'hosting, la manutenzione tecnica e il backup dell'istanza gestionale MiaASD Cloud dedicata al Titolare.</p>
<p>La nomina ha efficacia per l'intera durata del servizio Cloud e cessa automaticamente con la restituzione/cancellazione dei dati secondo quanto previsto all'art. 7.</p>

<h2>2. Categorie di interessati e tipologie di dati trattati</h2>
<ul>
  <li><strong>Interessati:</strong> soci, atleti (inclusi minori), genitori/tutori legali, istruttori, dirigenti, volontari e collaboratori sportivi (Co.Co.Co.) del Titolare.</li>
  <li><strong>Dati personali comuni:</strong> dati anagrafici, codice fiscale, contatti (email, telefono, indirizzo), tesseramenti federali/EPS, presenze, quote, pagamenti e ricevute fiscali (incluse detrazioni 730).</li>
  <li><strong>Categorie particolari di dati (art. 9 GDPR):</strong> dati relativi alla salute limitatamente a tipo, stato e scadenza dei <strong>certificati medici sportivi</strong> (agonistici e non agonistici) ed eventuali scansioni caricate volontariamente dal Titolare.</li>
</ul>
<p>Il Titolare garantisce di aver raccolto i dati lecitamente e di aver fornito ai propri soci/genitori idonea informativa privacy (nonché eventuali consensi ove richiesti).</p>

<h2>3. Istruzioni documentate e riservatezza</h2>
<p>Il Responsabile tratta i dati personali esclusivamente su istruzione documentata del Titolare — costituita dalla configurazione e dall'uso operativo dell'applicazione MiaASD Cloud — e non li utilizza mai per finalità proprie né li comunica a terzi, salvo obbligo di legge UE o nazionale. Il Responsabile e l'eventuale personale autorizzato sono vincolati a obbligo di riservatezza.</p>

<h2>4. Misure tecniche e organizzative di sicurezza (art. 32 GDPR)</h2>
<p>Il Responsabile adotta misure tecniche e organizzative adeguate al rischio, in particolare:</p>
<ul>
  <li><strong>Isolamento logico e fisico dei database:</strong> ogni associazione dispone di un proprio file database SQLite e di una directory allegati separati dagli altri tenant.</li>
  <li><strong>Cifratura in transito:</strong> tutto il traffico web è cifrato tramite HTTPS/TLS (certificati automatici).</li>
  <li><strong>Controllo degli accessi:</strong> autenticazione applicativa con password sottoposte ad hashing sicuro, ruoli RBAC configurabili dall'associazione e sessioni protette.</li>
  <li><strong>Portabilità e ripristino:</strong> backup consistente SQLite (<code>VACUUM INTO</code>) e archivio ZIP esportabili in autonomia dal Titolare in ogni momento.</li>
</ul>

<h2>5. Sub-responsabili del trattamento</h2>
<p>Il Titolare conferisce autorizzazione generale al Responsabile ad avvalersi dei seguenti sub-responsabili, soggetti a obblighi di protezione dei dati equivalenti a quelli del presente DPA:</p>
<table>
  <thead>
    <tr><th>Sub-responsabile</th><th>Ruolo</th><th>Ubicazione dati</th></tr>
  </thead>
  <tbody>
    <tr>
      <td><strong>Hetzner Online GmbH</strong></td>
      <td>Infrastruttura server VPS e storage</td>
      <td>Germania / Unione Europea (SEE)</td>
    </tr>
    <tr>
      <td><strong>Brevo (Sendinblue SAS)</strong></td>
      <td>Invio email transazionali di servizio e promemoria (SMTP)</td>
      <td>Francia / Unione Europea (SEE)</td>
    </tr>
    <tr>
      <td><strong>Stripe Payments Europe Ltd</strong> <em>(se attivato)</em></td>
      <td>Gestione pagamenti piani Cloud (solo dati di fatturazione del Titolare, non dati dei soci)</td>
      <td>Irlanda / Unione Europea</td>
    </tr>
  </tbody>
</table>
<p>Il Responsabile informerà il Titolare con almeno <strong>30 giorni di preavviso</strong> in caso di sostituzione o aggiunta di nuovi sub-responsabili, consentendo al Titolare di opporsi o recedere scaricando il proprio backup.</p>

<h2>6. Violazione dei dati personali (Data Breach) e assistenza</h2>
<p>In caso di violazione dei dati personali che coinvolga l'infrastruttura gestita, il Responsabile informa il Titolare senza ingiustificato ritardo e comunque entro <strong>48 ore</strong> dalla scoperta, fornendo le informazioni utili ai sensi degli artt. 33–34 GDPR.</p>
<p>Il Responsabile assiste inoltre il Titolare, tenuto conto della natura del trattamento, nel dare seguito alle richieste di esercizio dei diritti degli interessati (artt. 15–22 GDPR) e negli adempimenti relativi a sicurezza e valutazioni d'impatto (DPIA).</p>

<h2>7. Restituzione e cancellazione alla cessazione del servizio</h2>
<p>Alla cessazione del servizio Cloud, il Titolare dispone di <strong>30 giorni di grazia</strong> per esportare il backup completo del database SQLite e degli allegati. Decorso tale termine (o su richiesta scritta anticipata del Titolare via email/PEC), il Responsabile provvede alla cancellazione definitiva dei dati del Titolare dai propri sistemi.</p>

<h2>8. Verifiche e legge applicabile</h2>
<p>Il Responsabile mette a disposizione del Titolare le informazioni ragionevolmente necessarie a dimostrare il rispetto degli obblighi di cui all'art. 28 GDPR. Per quanto non espressamente previsto si applicano il GDPR, il D.Lgs. 196/2003 (Codice Privacy) e la legge italiana; foro competente esclusivo: <strong>Firenze</strong>.</p>
`
