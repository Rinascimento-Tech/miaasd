# Guida a MiaASD

Benvenuto nella guida ufficiale di **MiaASD**, il gestionale open-source pensato per associazioni e società sportive dilettantistiche italiane (ASD, SSD e palestre).

Questa documentazione è scritta per chi lavora ogni giorno in segreteria, in consiglio direttivo o sul campo: niente gergo informatico inutile, ma percorsi pratici passo passo.

## Da dove iniziare

Scegli la sezione che ti serve in base a cosa devi fare adesso:

- **[Prima configurazione e stagioni](/guida/avvio-e-stagioni)**: imposta i dati fiscali della società, crea la stagione sportiva attiva e prepara il rinnovo per l'anno successivo.
- **[Migrare da un altro gestionale o da Excel](/guida/migrazione-e-import)**: importa anagrafiche, visite mediche e quote da Golee, AssoFacile, Sportclubby, TeamSystem, SportEasy, Sportrick, TeamArtist, BookyWay, Geplass o da fogli CSV/XLSX.
- **[Atleti, genitori e certificati medici](/guida/atleti-e-certificati)**: gestisci i tesserati, collega i genitori/tutori per le detrazioni 730, organizza i gruppi e tieni sotto controllo le scadenze sanitarie.
- **[Quote, rate, ricevute 730 e contabilità](/guida/quote-730-contabilita)**: crea i piani quota, applica sconti fratelli, registra incassi, emetti ricevute e genera la certificazione annuale 730 e i rendiconti ASD.
- **[Iscrizioni online, calendario, portale soci e governance](/guida/iscrizioni-calendario-portale)**: raccogli iscrizioni via link con firma digitale, gestisci allenamenti e presenze QR, attiva il portale soci PWA, il libro soci e i compensi Co.Co.Co.
- **[Self-hosting, tunnel HTTPS, backup e riferimento tecnico](/guida/self-hosting-relay-backup)**: installa MiaASD sul PC della segreteria o su server Linux, esponi i moduli con `miaasd-relay`, fai backup senza lock-in e consulta API e variabili d'ambiente.

## Come orientarti nell'applicazione

Quando accedi a MiaASD trovi sempre una barra laterale divisa in tre aree:

1. **La tua società**: Dashboard operativa, impostazioni del **Club**, **Calendario** allenamenti/eventi e **Soci e Bacheca** (libro soci, verbali, avvisi).
2. **I tuoi tesserati**: **Gruppi** (squadre/corsi), **Atleti**, **Staff** (ruoli e permessi), **Moduli di iscrizione** online e **Genera documenti** (tessere, moduli, rinnovo stagione).
3. **Contabilità**: **Quote e Contabilità** per piani quota, rate, ricevute, certificazioni 730, prima nota e rendiconti ASD.

> **Scorciatoia rapida:** premi `Ctrl + K` (su Windows/Linux) oppure `⌘ + K` (su Mac) in qualsiasi pagina per cercare subito un atleta o saltare a una sezione.

## Cloud o Self-hosted: i tuoi dati restano sempre tuoi

MiaASD funziona esattamente allo stesso modo sia su **MiaASD Cloud** (`<tuoslug>.miaasd.org`) sia sul **tuo computer o server** con un singolo file eseguibile. In qualsiasi momento puoi scaricare il backup completo (database SQLite + allegati in ZIP) oppure esportare tutti i dati in Excel/CSV, senza alcun vincolo.

## Hai bisogno di aiuto rapido?

Puoi usare i pulsanti **"Chiedi aiuto all'AI"** in questa pagina o nel menu dell'app per aprire ChatGPT o Claude già istruiti con l'intero manuale aggiornato di MiaASD (`/llms-full.txt`). Per assistenza diretta sul servizio Cloud o segnalazioni puoi scrivere a `lorenzo.farnararo@gmail.com`.
