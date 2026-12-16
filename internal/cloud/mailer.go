package cloud

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/notify"
)

// CloudMailer sends optional transactional emails for Cloud access requests and approvals.
// When CLOUD_SMTP_HOST is empty, all methods are silent no-ops.
type CloudMailer struct {
	Settings   notify.Settings
	AdminEmail string
}

func CloudMailerFromEnv() CloudMailer {
	host := strings.TrimSpace(os.Getenv("CLOUD_SMTP_HOST"))
	port := 587
	if p, err := strconv.Atoi(strings.TrimSpace(os.Getenv("CLOUD_SMTP_PORT"))); err == nil && p > 0 {
		port = p
	}
	from := strings.TrimSpace(os.Getenv("CLOUD_SMTP_FROM"))
	if from == "" {
		from = strings.TrimSpace(os.Getenv("CLOUD_SMTP_USER"))
	}
	return CloudMailer{
		Settings: notify.Settings{
			Enabled:      host != "" && from != "",
			Provider:     "smtp",
			SMTPHost:     host,
			SMTPPort:     port,
			SMTPUser:     strings.TrimSpace(os.Getenv("CLOUD_SMTP_USER")),
			SMTPPassword: strings.TrimSpace(os.Getenv("CLOUD_SMTP_PASS")),
			FromName:     "MiaASD Cloud",
			FromEmail:    from,
		},
		AdminEmail: strings.TrimSpace(os.Getenv("CLOUD_ADMIN_EMAIL")),
	}
}

func (m CloudMailer) Enabled() bool {
	return m.Settings.Enabled && m.Settings.SMTPHost != "" && m.Settings.FromEmail != ""
}

func (m CloudMailer) sendAsync(to, subject, body string) {
	if !m.Enabled() || strings.TrimSpace(to) == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := notify.Send(ctx, m.Settings, to, subject, body); err != nil {
			log.Printf("[cloud-mail] send to %s failed: %v", to, err)
		}
	}()
}

func (m CloudMailer) NotifyAdminNewRequest(rec TenantRecord, baseDomain string) {
	if m.AdminEmail == "" {
		return
	}
	subject := fmt.Sprintf("[MiaASD] Nuova richiesta accesso: %s (%s)", rec.ClubName, rec.Slug)
	body := fmt.Sprintf(
		"Nuova richiesta di accesso a MiaASD Cloud:\n\n"+
			"Società: %s\n"+
			"Sottodominio: https://%s.%s\n"+
			"Referente: %s\n"+
			"Email: %s\n"+
			"Note: %s\n\n"+
			"Approva o rifiuta dal pannello admin:\nhttps://%s/admin\n",
		rec.ClubName, rec.Slug, baseDomain, rec.OwnerName, rec.OwnerEmail, rec.Notes, baseDomain,
	)
	m.sendAsync(m.AdminEmail, subject, body)
}

func (m CloudMailer) NotifyRequesterApproved(rec TenantRecord, baseDomain string) {
	subject := fmt.Sprintf("Spazio MiaASD attivato: %s", rec.ClubName)
	body := fmt.Sprintf(
		"Ciao %s,\n\n"+
			"la tua richiesta per %s è stata approvata!\n\n"+
			"Puoi accedere subito al tuo gestionale e completare la configurazione iniziale qui:\n"+
			"https://%s.%s\n\n"+
			"Hai 30 giorni di prova gratuita senza carta di credito e in qualsiasi momento puoi scaricare il backup completo del tuo database SQLite.\n\n"+
			"A presto,\nIl team MiaASD (Rinascimento Tech)\n",
		fallbackStr(rec.OwnerName, "referente"), rec.ClubName, rec.Slug, baseDomain,
	)
	m.sendAsync(rec.OwnerEmail, subject, body)
}

func (m CloudMailer) NotifyRequesterRejected(rec TenantRecord, reason string) {
	subject := fmt.Sprintf("Richiesta accesso MiaASD per %s", rec.ClubName)
	reasonLine := ""
	if strings.TrimSpace(reason) != "" {
		reasonLine = "\nMotivazione: " + strings.TrimSpace(reason) + "\n"
	}
	body := fmt.Sprintf(
		"Ciao %s,\n\n"+
			"al momento non possiamo attivare lo spazio MiaASD Cloud per %s.%s\n"+
			"Ricorda che MiaASD è open source (GNU AGPL-3.0) e puoi installarlo gratuitamente in locale o sul tuo server in qualsiasi momento.\n\n"+
			"Per domande scrivici a info@rinascimento-tech.it.\n",
		fallbackStr(rec.OwnerName, "referente"), rec.ClubName, reasonLine,
	)
	m.sendAsync(rec.OwnerEmail, subject, body)
}

func (m CloudMailer) NotifyPaymentFailed(rec TenantRecord, baseDomain string) {
	subject := fmt.Sprintf("[MiaASD Cloud] Pagamento abbonamento non riuscito — %s", fallbackStr(rec.ClubName, rec.Slug))
	body := fmt.Sprintf(
		"Ciao %s,\n\n"+
			"non siamo riusciti ad addebitare il rinnovo dell'abbonamento MiaASD Cloud per %s.\n\n"+
			"Accedi al tuo gestionale (Impostazioni Club → Abbonamento Cloud → Portale fatturazione) per aggiornare il metodo di pagamento ed evitare interruzioni:\n"+
			"https://%s.%s\n\n"+
			"Ricorda che i tuoi dati restano sempre accessibili e puoi scaricare il backup SQLite in qualsiasi momento.\n\n"+
			"Il team MiaASD (Rinascimento Tech)\n",
		fallbackStr(rec.OwnerName, "referente"), fallbackStr(rec.ClubName, rec.Slug), rec.Slug, baseDomain,
	)
	m.sendAsync(rec.OwnerEmail, subject, body)
}

func fallbackStr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return strings.TrimSpace(s)
}
