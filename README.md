<p align="center">
  <img src="web/public/logo.svg" alt="MiaASD" width="88" height="88" />
</p>

<h1 align="center">MiaASD</h1>

<p align="center">
  <strong>Gestionale open-source per associazioni e società sportive dilettantistiche italiane (ASD, SSD, palestre).</strong><br/>
  Self-hosting in un singolo eseguibile (Windows, Linux, macOS) con SQLite integrato — oppure in Cloud gestito su <a href="https://miaasd.org">miaasd.org</a> senza alcun lock-in.
</p>

---

## Funzionalità

- **Self-hosting in un singolo file:** backend Go + interfaccia React integrata + SQLite pure-Go (`modernc.org/sqlite`). Niente Docker, nessun database esterno richiesto. Include icona nella barra di sistema Windows e installer Inno Setup.
- **Multi-stagione e multi-tenant:** ogni dato è legato a un'organizzazione e a una stagione sportiva, con procedura guidata di rinnovo stagionale e archivio storico.
- **Atleti, tutori e gruppi:** anagrafica completa con collegamento ai tutori/genitori (per le detrazioni fiscali 730), tessere federali, campi personalizzati e note sportive.
- **Scadenzario certificati medici:** stato automatico (`valid`, `expiring`, `expired`, `missing`), avvisi in dashboard e promemoria email giornalieri.
- **Moduli di iscrizione online:** link stagionali condivisibili con consensi versionati, firma digitale, caricamento documenti e coda di approvazione.
- **Quote, rate, ricevute e contabilità ASD:** piani quota per gruppo, rateizzazioni, pacchetti, sconti fratelli, ricevute di pagamento, certificazioni fiscali per il 730 e rendiconti contabili ASD.
- **Calendario, impianti e check-in QR:** allenamenti ed eventi ricorrenti, rilevamento conflitti sugli impianti, registrazione presenze da mobile, statistiche e check-in tramite codice QR.
- **Portale soci PWA e Bacheca:** portale web installabile per atleti e genitori (calendario, conferme di presenza/RSVP, comunicazioni, ricevute, stato del certificato medico).
- **Governance ASD e Co.Co.Co.:** libro soci, verbali, modelli di documenti per ASD italiane e gestione compensi dei collaboratori sportivi Co.Co.Co.
- **Permessi staff (RBAC) e import/export massivo:** controllo degli accessi basato sui ruoli (amministratore, segreteria, allenatori) e importazione/esportazione massiva in CSV/XLSX.
- **Notifiche email:** invio tramite SMTP o relay con promemoria giornalieri automatici per certificati in scadenza e quote scadute.
- **Allegati e backup senza lock-in:** archiviazione allegati locale o compatibile S3, più backup SQLite coerenti (`VACUUM INTO`) e archivi ZIP con un clic.
- **Tunnel inverso HTTPS integrato (`miaasd-relay`):** esponi in HTTPS i moduli di iscrizione e il portale soci della tua installazione locale senza aprire porte sul router.
- **Modalità Cloud SaaS gestito (`-mode cloud`):** hosting multi-tenant `<slug>.miaasd.org` con database SQLite isolati per singola società, scaricamento automatico dei DB inattivi, Caddy On-Demand TLS, registrazione self-service con prova gratuita di 30 giorni (protetta da anti-bot PoW + honeypot) e fatturazione opzionale con Stripe.

## Avvio rapido

### Avvio da sorgente

```bash
cd web && npm install && npm run build && cd ..
go run ./cmd/miaasd
```

### Compilazione dei singoli binari (Linux, Windows `.exe`, Relay)

```bash
make build-all
```

File generati:
- `dist/miaasd` (Linux amd64)
- `dist/miaasd-windows-amd64.exe` (Windows amd64 — zero dipendenze, doppio clic per avviare con icona nella barra di sistema)
- `dist/miaasd-relay` (server relay per tunnel inverso HTTPS)

### Esecuzione dei test

```bash
go test ./...
```

### Cloud + Relay self-hosted (Docker Compose)

Vedi [`packaging/cloud/compose.yaml`](packaging/cloud/compose.yaml), [`packaging/cloud/Caddyfile`](packaging/cloud/Caddyfile) e [`packaging/cloud/litestream.yml`](packaging/cloud/litestream.yml) per il deploy multi-tenant Cloud + Relay con Caddy On-Demand TLS e replica opzionale S3/R2 tramite Litestream.

## Configurazione

| Flag | Variabile d'ambiente | Predefinito | Descrizione |
| :--- | :--- | :--- | :--- |
| `-mode` | `MIAASD_MODE` | `local` | `local` (singola società) oppure `cloud` (SaaS multi-tenant) |
| `-addr` | `MIAASD_ADDR` | `127.0.0.1:8080` | Indirizzo HTTP di ascolto |
| `-db` | `MIAASD_DB` | `./data/miaasd.db` | Percorso del DB SQLite (o directory base dei dati in modalità `cloud`) |
| `-open` | `MIAASD_OPEN_BROWSER` | `true` | Apre automaticamente il browser all'avvio |
| `-cloud-domain` | `MIAASD_CLOUD_DOMAIN` | `miaasd.org` | Dominio base per la modalità `cloud` multi-tenant |
| `-cloud-token` | `MIAASD_CLOUD_ADMIN_TOKEN` | *(vuoto)* | Token Bearer per le API di provisioning admin in modalità cloud |
| — | `MIAASD_STORAGE_DRIVER` | `local` | Driver di archiviazione allegati (`local` o `s3`) |

## Licenza

Un progetto open-source di [Rinascimento Tech](https://rinascimento-tech.it) (*Tecnologia a misura d'uomo*).

Copyright (C) 2026 Lorenzo Farnararo.

Rilasciato sotto licenza GNU Affero General Public License v3.0 (AGPL-3.0-or-later). Vedi [LICENSE](LICENSE).
