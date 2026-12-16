# Migrazione da altri gestionali e importazione CSV/XLSX

Passare a MiaASD da un altro gestionale o da fogli Excel è guidato e sicuro: prima di scrivere qualsiasi dato puoi sempre controllare un'anteprima completa con il riepilogo di ciò che verrà creato o aggiornato.

## Gestionali supportati con preset automatici

MiaASD include adattatori dedicati che riconoscono automaticamente le colonne esportate dai principali gestionali sportivi italiani:

- **Golee** (anche archivi ZIP multi-file con anagrafiche, visite mediche e quote)
- **AssoFacile**
- **Sportclubby**
- **TeamSystem** (*Sportivi / Wellness in Cloud*)
- **SportEasy**
- **Sportrick**
- **TeamArtist**
- **BookyWay**
- **Geplass**
- **CSV / Excel generico** (per file preparati a mano in Excel, LibreOffice Calc o Google Fogli)

## Come importare i dati passo passo

1. Esporta l'elenco soci/atleti (e, se disponibili, certificati medici e quote) dal tuo vecchio gestionale in formato **CSV**, **XLSX** oppure **ZIP**.
2. In MiaASD vai in **Club → Importa / Esporta** (oppure dal pulsante **Importa** nella sezione **Atleti**).
3. Seleziona il **preset** del tuo gestionale di provenienza (o lascia il rilevamento automatico / *CSV / Excel generico*) e carica il file.
4. **Verifica l'anteprima**: MiaASD mostra:
   - quali colonne del tuo file sono state associate ai campi di MiaASD (puoi correggere qualsiasi colonna a mano prima di procedere);
   - quanti nuovi atleti verranno creati e quanti verranno aggiornati perché già presenti (riconosciuti tramite Codice Fiscale o nome + cognome + data di nascita);
   - eventuali avvisi su date malformate, email non valide o codici fiscali mancanti.
5. Conferma l'importazione: i gruppi mancanti vengono creati automaticamente e associati alla stagione attiva.

## Consigli pratici per migrare senza errori

- **Parti sempre dall'anagrafica completa**: se il vecchio gestionale esporta più file separati (es. anagrafiche, visite mediche, pagamenti), importa prima le anagrafiche oppure carica lo ZIP unico se supportato dal preset.
- **Conserva il Codice Fiscale**: è la chiave più affidabile per evitare duplicati se dovessi rieseguire un'importazione parziale in un secondo momento.
- **Controlla i genitori/tutori dei minori**: dopo l'importazione apri 2 o 3 schede di atleti minorenni per verificare che nome, email e codice fiscale del genitore siano collegati correttamente (serviranno per le ricevute 730).
- **Fai un backup prima di importazioni massive**: se stai importando dati su un archivio già popolato, scarica prima un backup ZIP da **Club → Backup**.

## Colonne riconosciute nell'importazione CSV / Excel generica

Se prepari un file da zero in Excel o Google Fogli, puoi usare queste intestazioni (maiuscole/minuscole e separatori `;` o `,` vengono gestiti automaticamente):

| Campo MiaASD | Intestazioni consigliate | Note |
| :--- | :--- | :--- |
| Nome e Cognome | `first_name`, `last_name` (o `Nome`, `Cognome`) | Obbligatori |
| Codice Fiscale | `fiscal_code` (o `Codice Fiscale`) | 16 caratteri, evita duplicati |
| Data di nascita | `birth_date` (o `Data di nascita`) | Formati `AAAA-MM-GG` o `GG/MM/AAAA` |
| Email e Telefono | `email`, `phone` (o `Telefono`, `Cellulare`) | Contatti dell'atleta |
| Gruppo / Squadra | `group` (o `Gruppo`, `Squadra`, `Corso`) | Creato automaticamente se non esiste |
| Genitore / Tutore | `guardian_name`, `guardian_email`, `guardian_fiscal_code` | Per minori e detrazioni 730 |
| Certificato medico | `medical_cert_expiry`, `medical_cert_type` | Scadenza e tipo (`agonistico` / `non_agonistico`) |
| Tessera federale | `federation_card_number` (o `Numero tessera`) | Numero tessera federazione/EPS |

## Esportazione dati in qualsiasi momento

Dalla sezione **Importa / Esporta** puoi esportare in **CSV** o **XLSX** (Excel):

- elenco atleti e contatti;
- scadenzario certificati medici;
- riepilogo quote, rate e pagamenti;
- movimenti contabili della stagione.

I file esportati sono pronti per essere aperti direttamente in Excel o LibreOffice senza problemi di caratteri accentati.
