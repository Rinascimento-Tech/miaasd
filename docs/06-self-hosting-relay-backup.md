# Self-hosting, tunnel HTTPS, backup e riferimento tecnico

MiaASD è software libero (licenza **GNU AGPL-3.0**) progettato per funzionare senza dipendenze esterne: un singolo file eseguibile che contiene backend Go, interfaccia web React e database SQLite integrato.

## 1. Installazione locale (Windows, Linux, macOS)

### Windows (PC della segreteria)

1. Scarica `miaasd-windows-amd64.exe` (o l'installer Inno Setup dalle release GitHub).
2. Fai doppio clic sull'eseguibile: MiaASD crea automaticamente la cartella `data/miaasd.db`, apre il browser su `http://127.0.0.1:8080` e resta attivo con un'icona nella barra di sistema (*system tray*).
3. Per chiudere il programma usa il menu dell'icona nella barra di sistema.

### Linux / macOS (singolo eseguibile o da sorgente)

Da binario precompilato:

```bash
chmod +x miaasd
./miaasd -addr 127.0.0.1:8080 -db ./data/miaasd.db
```

Compilazione da sorgente (richiede Go e Node.js):

```bash
make build          # compila dist/miaasd (con frontend React integrato)
make build-windows  # compila dist/miaasd-windows-amd64.exe
make build-relay    # compila dist/miaasd-relay
make build-all      # compila tutti i binari
```

## 2. Tunnel inverso HTTPS (`miaasd-relay`)

Se fai girare MiaASD sul PC della segreteria o su un mini-PC in sede ma vuoi far accedere le famiglie ai **moduli di iscrizione** (`/enroll/<slug>`) e al **portale soci** (`/portal/<token>`) in HTTPS senza aprire porte sul router:

- Attiva il **Bridge / Tunnel HTTPS** dalle impostazioni **Club** dell'istanza locale.
- MiaASD apre una connessione sicura in uscita verso un server `miaasd-relay` e pubblica il tuo spazio su `https://<slug>.relay.miaasd.org` (o sul tuo dominio relay self-hosted).

### Avviare un proprio server `miaasd-relay`

```bash
./miaasd-relay \
  -listen :8443 \
  -domain relay.tuodominio.it \
  -data /var/lib/miaasd-relay/accounts.json
```

Flag principali di `miaasd-relay`:

| Flag | Variabile d'ambiente | Predefinito | Descrizione |
| :--- | :--- | :--- | :--- |
| `-listen` | `RELAY_LISTEN` | `:8443` | Indirizzo HTTP di ascolto (dietro Caddy HTTPS) |
| `-domain` | `RELAY_BASE_DOMAIN` | `relay.miaasd.org` | Dominio base per `<slug>.<domain>` |
| `-data` | `RELAY_DATA_FILE` | `/var/lib/miaasd-relay/accounts.json` | File JSON degli account relay |
| `-webhook-secret` | `RELAY_WEBHOOK_SECRET` | *(vuoto)* | Segreto HMAC-SHA256 per webhook billing |
| `-quota-monthly-requests` | `RELAY_QUOTA_MONTHLY_REQUESTS` | `50000` | Quota mensile richieste per club (`0` = illimitato) |
| `-quota-monthly-mb` | `RELAY_QUOTA_MONTHLY_MB` | `2048` | Quota mensile banda in MiB per club (`0` = illimitato) |

## 3. Backup, ripristino e migrazione senza lock-in

In MiaASD tutti i dati di una società vivono in un singolo file SQLite (`miaasd.db`) più la cartella `uploads/` (o bucket S3).

- **Backup con un clic dall'interfaccia**: vai in **Club → Backup** per scaricare un backup coerente del database (eseguito tramite `VACUUM INTO`, sicuro anche mentre la segreteria lavora) oppure un archivio **ZIP completo** con database + tutti gli allegati.
- **Passaggio da Cloud a Locale (o viceversa)**: scarica lo ZIP dal tuo spazio Cloud e ripristinalo sulla tua installazione locale — oppure importa il backup locale nel tuo spazio Cloud.
- **Replica continua su S3/R2**: per installazioni server è incluso un esempio di configurazione **Litestream** in `packaging/cloud/litestream.yml` insieme a `packaging/cloud/compose.yaml` e `packaging/cloud/Caddyfile`.

## 4. Riferimento flag e variabili d'ambiente (`miaasd`)

| Flag | Variabile d'ambiente | Predefinito | Descrizione |
| :--- | :--- | :--- | :--- |
| `-mode` | `MIAASD_MODE` | `local` | `local` (singola società) oppure `cloud` (SaaS multi-tenant) |
| `-addr` | `MIAASD_ADDR` | `127.0.0.1:8080` | Indirizzo HTTP di ascolto |
| `-db` | `MIAASD_DB` | `./data/miaasd.db` | Percorso file SQLite (o directory base in modalità `cloud`) |
| `-open` | `MIAASD_OPEN_BROWSER` | `true` | Apre il browser automaticamente all'avvio in locale |
| `-cloud-domain` | `MIAASD_CLOUD_DOMAIN` | `miaasd.org` | Dominio base in modalità `cloud` |
| `-cloud-token` | `MIAASD_CLOUD_ADMIN_TOKEN` | *(vuoto)* | Token Bearer per API admin in modalità `cloud` |
| — | `MIAASD_STORAGE_DRIVER` | `local` | Driver allegati: `local` oppure `s3` |

## 5. Riferimento rapido endpoint principali

- **Stato e salute**: `GET /healthz`, `GET /api/status`
- **Autenticazione e profilo**: `POST /api/login`, `POST /api/logout`, `GET /api/me`
- **Anagrafiche e gruppi**: `/api/athletes`, `/api/groups`, `/api/seasons`
- **Importazione ed esportazione**: `GET /api/import/presets`, `POST /api/import/preview`, `POST /api/import/apply`, `GET /api/export?scope=athletes&format=csv|xlsx`
- **Moduli pubblici**: `/enroll/<slug>`, `/portal/<token>`, `/pay/<token>`, `/invite/<token>`
- **Documentazione (dominio root Cloud)**: `/guida`, `/guida/<slug>`, `/llms.txt`, `/llms-full.txt`
