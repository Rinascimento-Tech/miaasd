package api

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
)

const maxUploadBytes = 10 << 20 // 10 MiB

type Attachment struct {
	ID          string `json:"id"`
	EntityType  string `json:"entity_type"`
	EntityID    string `json:"entity_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Label       string `json:"label"`
	URL         string `json:"url"`
	CreatedAt   string `json:"created_at"`
}

func attachmentURL(id string) string {
	if id == "" {
		return ""
	}
	return "/api/attachments/" + id
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, `"`, "")
	name = strings.ReplaceAll(name, `\`, "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	if name == "" || name == "." || name == "/" {
		return "file"
	}
	return name
}

func allowedContentType(entityType, contentType string) (string, bool) {
	switch entityType {
	case "club_logo", "club_signature":
		switch contentType {
		case "image/png":
			return ".png", true
		case "image/jpeg":
			return ".jpg", true
		case "image/webp":
			return ".webp", true
		case "image/gif":
			return ".gif", true
		default:
			return "", false
		}
	case "medical_certificate", "athlete_document":
		switch contentType {
		case "application/pdf":
			return ".pdf", true
		case "image/png":
			return ".png", true
		case "image/jpeg":
			return ".jpg", true
		case "image/webp":
			return ".webp", true
		default:
			return "", false
		}
	default:
		return "", false
	}
}

func (s *Server) ensureStore() (storage.Store, error) {
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if s.Store != nil {
		return s.Store, nil
	}
	dir := filepath.Join("data", "uploads")
	if s.DBPath != "" && s.DBPath != ":memory:" {
		dir = filepath.Join(filepath.Dir(s.DBPath), "uploads")
	}
	st, err := storage.NewLocalFS(dir)
	if err != nil {
		return nil, err
	}
	s.Store = st
	return st, nil
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	store, err := s.ensureStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Storage allegati non disponibile")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64*1024)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "File troppo grande (max 10 MB) o richiesta non valida")
		return
	}

	entityType := cleanStr(r.FormValue("entity_type"))
	entityID := cleanStr(r.FormValue("entity_id"))
	label := cleanStr(r.FormValue("label"))

	switch entityType {
	case "club_logo", "club_signature":
		if p.Role != "admin" {
			writeError(w, http.StatusForbidden, "Solo l'amministratore può modificare logo e firma della società")
			return
		}
		entityID = p.OrgID
	case "medical_certificate":
		if entityID == "" {
			writeError(w, http.StatusBadRequest, "entity_id obbligatorio per certificato medico")
			return
		}
		var exists int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM medical_certificates WHERE id = ? AND org_id = ?`, entityID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
			writeError(w, http.StatusNotFound, "Certificato medico non trovato")
			return
		}
	case "athlete_document":
		if entityID == "" {
			writeError(w, http.StatusBadRequest, "entity_id obbligatorio per documento atleta")
			return
		}
		var exists int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM athletes WHERE id = ? AND org_id = ?`, entityID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
			writeError(w, http.StatusNotFound, "Atleta non trovato")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "Tipo allegato non supportato")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Campo file obbligatorio")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Errore lettura file")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "Il file è vuoto")
		return
	}
	if len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "Il file supera il limite di 10 MB")
		return
	}

	detected := http.DetectContentType(data)
	// Strip parameters like "; charset=utf-8" if present
	if idx := strings.Index(detected, ";"); idx != -1 {
		detected = strings.TrimSpace(detected[:idx])
	}
	ext, ok := allowedContentType(entityType, detected)
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Formato file non consentito (%s). Usa PDF o immagini PNG/JPG/WEBP.", detected))
		return
	}

	if s.QuotaProvider != nil {
		if q := s.QuotaProvider(); q.StorageBytes > 0 {
			var usedBytes int64
			_ = s.DB.QueryRow(`SELECT COALESCE(SUM(size_bytes), 0) FROM attachments WHERE org_id = ?`, p.OrgID).Scan(&usedBytes)
			var replacedID string
			switch entityType {
			case "club_logo":
				_ = s.DB.QueryRow(`SELECT logo_attachment_id FROM organizations WHERE id = ?`, p.OrgID).Scan(&replacedID)
			case "club_signature":
				_ = s.DB.QueryRow(`SELECT signature_attachment_id FROM organizations WHERE id = ?`, p.OrgID).Scan(&replacedID)
			case "medical_certificate":
				_ = s.DB.QueryRow(`SELECT attachment_id FROM medical_certificates WHERE id = ? AND org_id = ?`, entityID, p.OrgID).Scan(&replacedID)
			}
			if replacedID != "" {
				var oldSize int64
				_ = s.DB.QueryRow(`SELECT size_bytes FROM attachments WHERE id = ? AND org_id = ?`, replacedID, p.OrgID).Scan(&oldSize)
				if usedBytes >= oldSize {
					usedBytes -= oldSize
				}
			}
			if usedBytes+int64(len(data)) > q.StorageBytes {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("Quota spazio di archiviazione esaurita (limite %d MB). Elimina vecchi allegati o richiedi un aumento di quota.", q.StorageBytes/(1024*1024)))
				return
			}
		}
	}

	id := newID()
	filename := sanitizeFilename(header.Filename)
	storageKey := fmt.Sprintf("%s/%s/%s%s", p.OrgID, entityType, id, ext)

	size, err := store.Put(r.Context(), storageKey, bytes.NewReader(data), detected)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio file su storage")
		return
	}

	now := nowISO()
	_, err = s.DB.Exec(`
		INSERT INTO attachments (id, org_id, entity_type, entity_id, filename, content_type, size_bytes, storage_key, label, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, entityType, entityID, filename, detected, size, storageKey, label, now)
	if err != nil {
		_ = store.Delete(r.Context(), storageKey)
		writeError(w, http.StatusInternalServerError, "Errore registrazione allegato")
		return
	}

	// Update linked single-attachment pointers and clean up previous replaced file
	var oldAttachmentID string
	switch entityType {
	case "club_logo":
		_ = s.DB.QueryRow(`SELECT logo_attachment_id FROM organizations WHERE id = ?`, p.OrgID).Scan(&oldAttachmentID)
		_, _ = s.DB.Exec(`UPDATE organizations SET logo_attachment_id = ? WHERE id = ?`, id, p.OrgID)
	case "club_signature":
		_ = s.DB.QueryRow(`SELECT signature_attachment_id FROM organizations WHERE id = ?`, p.OrgID).Scan(&oldAttachmentID)
		_, _ = s.DB.Exec(`UPDATE organizations SET signature_attachment_id = ? WHERE id = ?`, id, p.OrgID)
	case "medical_certificate":
		_ = s.DB.QueryRow(`SELECT attachment_id FROM medical_certificates WHERE id = ? AND org_id = ?`, entityID, p.OrgID).Scan(&oldAttachmentID)
		_, _ = s.DB.Exec(`UPDATE medical_certificates SET attachment_id = ? WHERE id = ? AND org_id = ?`, id, entityID, p.OrgID)
	}
	if oldAttachmentID != "" && oldAttachmentID != id {
		s.deleteAttachmentByID(r, p.OrgID, oldAttachmentID)
	}

	writeJSON(w, http.StatusCreated, Attachment{
		ID:          id,
		EntityType:  entityType,
		EntityID:    entityID,
		Filename:    filename,
		ContentType: detected,
		SizeBytes:   size,
		Label:       label,
		URL:         attachmentURL(id),
		CreatedAt:   now,
	})
}

func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	entityType := cleanStr(r.URL.Query().Get("entity_type"))
	entityID := cleanStr(r.URL.Query().Get("entity_id"))

	query := `
		SELECT id, entity_type, entity_id, filename, content_type, size_bytes, label, created_at
		FROM attachments
		WHERE org_id = ?`
	args := []any{p.OrgID}
	if entityType != "" {
		query += ` AND entity_type = ?`
		args = append(args, entityType)
	}
	if entityID != "" {
		query += ` AND entity_id = ?`
		args = append(args, entityID)
	}
	query += ` ORDER BY created_at DESC`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento allegati")
		return
	}
	defer rows.Close()

	raw := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.Label, &a.CreatedAt); err == nil {
			a.URL = attachmentURL(a.ID)
			raw = append(raw, a)
		}
	}
	rows.Close()

	out := make([]Attachment, 0, len(raw))
	for _, a := range raw {
		if p.Role == "coach" && !s.coachCanAccessAttachment(p, a.EntityType, a.EntityID) {
			continue
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) coachCanAccessAttachment(p *auth.Principal, entityType, entityID string) bool {
	switch entityType {
	case "club_logo":
		return true
	case "athlete_document":
		return s.coachCanAccessAthlete(p, entityID)
	case "medical_certificate":
		var athleteID string
		if err := s.DB.QueryRow(`SELECT athlete_id FROM medical_certificates WHERE id = ? AND org_id = ?`, entityID, p.OrgID).Scan(&athleteID); err != nil {
			return false
		}
		return s.coachCanAccessAthlete(p, athleteID)
	default:
		return false
	}
}

func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	store, err := s.ensureStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Storage allegati non disponibile")
		return
	}

	var entityType, entityID, filename, contentType, storageKey string
	err = s.DB.QueryRow(`
		SELECT entity_type, entity_id, filename, content_type, storage_key
		FROM attachments WHERE id = ? AND org_id = ?
	`, id, p.OrgID).Scan(&entityType, &entityID, &filename, &contentType, &storageKey)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "Allegato non trovato")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore lettura allegato")
		return
	}
	if p.Role == "coach" && !s.coachCanAccessAttachment(p, entityType, entityID) {
		writeError(w, http.StatusForbidden, "Permessi insufficienti per accedere a questo allegato")
		return
	}

	rc, err := store.Get(r.Context(), storageKey)
	if err != nil {
		writeError(w, http.StatusNotFound, "File allegato non trovato sullo storage")
		return
	}
	defer rc.Close()

	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, sanitizeFilename(filename)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	if p.Role != "admin" {
		var entityType string
		if err := s.DB.QueryRow(`SELECT entity_type FROM attachments WHERE id = ? AND org_id = ?`, id, p.OrgID).Scan(&entityType); err == nil {
			if entityType == "club_logo" || entityType == "club_signature" {
				writeError(w, http.StatusForbidden, "Solo l'amministratore può eliminare logo e firma della società")
				return
			}
		}
	}
	if !s.deleteAttachmentByID(r, p.OrgID, id) {
		writeError(w, http.StatusNotFound, "Allegato non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) deleteAttachmentByID(r *http.Request, orgID, id string) bool {
	var storageKey string
	err := s.DB.QueryRow(`SELECT storage_key FROM attachments WHERE id = ? AND org_id = ?`, id, orgID).Scan(&storageKey)
	if err != nil {
		return false
	}
	_, _ = s.DB.Exec(`UPDATE organizations SET logo_attachment_id = '' WHERE id = ? AND logo_attachment_id = ?`, orgID, id)
	_, _ = s.DB.Exec(`UPDATE organizations SET signature_attachment_id = '' WHERE id = ? AND signature_attachment_id = ?`, orgID, id)
	_, _ = s.DB.Exec(`UPDATE medical_certificates SET attachment_id = '' WHERE org_id = ? AND attachment_id = ?`, orgID, id)
	_, _ = s.DB.Exec(`DELETE FROM attachments WHERE id = ? AND org_id = ?`, id, orgID)

	if store, err := s.ensureStore(); err == nil && storageKey != "" {
		_ = store.Delete(r.Context(), storageKey)
	}
	return true
}
