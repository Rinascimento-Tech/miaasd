package migration

import "github.com/Rinascimento-Tech/miaasd/internal/tabular"

// AdapterInfo describes a migration source preset for the API and React Import Wizard.
type AdapterInfo struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Category          string   `json:"category"`
	Description       string   `json:"description"`
	SupportedFormats  []string `json:"supported_formats"`
	Entities          []string `json:"entities"`
	ExportSteps       []string `json:"export_steps"`
	ExportTips        string   `json:"export_tips,omitempty"`
	HelperScriptTitle string   `json:"helper_script_title,omitempty"`
	HelperScript      string   `json:"helper_script,omitempty"`
}

// FeeRecord represents an optional fee order/installment and payment/receipt linked to an athlete row.
type FeeRecord struct {
	Season           string `json:"season,omitempty"`
	Title            string `json:"title"`
	InstallmentLabel string `json:"installment_label,omitempty"`
	AmountCents      int    `json:"amount_cents"`
	PaidCents        int    `json:"paid_cents"`
	DueDate          string `json:"due_date,omitempty"`
	PaidAt           string `json:"paid_at,omitempty"`
	Method           string `json:"method,omitempty"`
	ReceiptNumber    string `json:"receipt_number,omitempty"`
	ReceiptFile      string `json:"receipt_file,omitempty"`
	Notes            string `json:"notes,omitempty"`
}

// AttachmentRef represents a matched PDF or image file extracted from a migration ZIP bundle.
type AttachmentRef struct {
	Path        string `json:"path"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Kind        string `json:"kind"` // "medical_certificate" or "payment_receipt"
	Label       string `json:"label,omitempty"`
	Data        []byte `json:"-"`
}

// LibroSociRecord represents an optional member register entry linked to an athlete row.
type LibroSociRecord struct {
	MemberNumber int    `json:"member_number"`
	MemberType   string `json:"member_type"`
	AdmittedAt   string `json:"admitted_at,omitempty"`
	ResignedAt   string `json:"resigned_at,omitempty"`
	FeePaid      bool   `json:"fee_paid"`
	Notes        string `json:"notes,omitempty"`
}

// CanonicalRecord is the normalized multi-entity record produced by any MigrationAdapter.
type CanonicalRecord struct {
	Row              int              `json:"row"`
	Sheet            string           `json:"sheet,omitempty"`
	FirstName        string           `json:"first_name"`
	LastName         string           `json:"last_name"`
	TaxCode          string           `json:"tax_code,omitempty"`
	BirthDate        string           `json:"birth_date,omitempty"`
	Email            string           `json:"email,omitempty"`
	Phone            string           `json:"phone,omitempty"`
	Address          string           `json:"address,omitempty"`
	GuardianName     string           `json:"guardian_name,omitempty"`
	GuardianTaxCode  string           `json:"guardian_tax_code,omitempty"`
	GuardianEmail    string           `json:"guardian_email,omitempty"`
	GuardianPhone    string           `json:"guardian_phone,omitempty"`
	MedicalIssuedAt    string           `json:"medical_issued_at,omitempty"`
	MedicalExpiresAt   string           `json:"medical_expires_at,omitempty"`
	MedicalType        string           `json:"medical_type,omitempty"`
	MedicalFile        string           `json:"medical_file,omitempty"`
	MedicalAttachment  *AttachmentRef   `json:"medical_attachment,omitempty"`
	Groups             []string         `json:"groups,omitempty"`
	Notes              string           `json:"notes,omitempty"`
	Fee                *FeeRecord       `json:"fee,omitempty"`
	Fees               []FeeRecord      `json:"fees,omitempty"`
	ReceiptAttachments []AttachmentRef  `json:"receipt_attachments,omitempty"`
	LibroSoci          *LibroSociRecord `json:"libro_soci,omitempty"`
	Warnings           []string         `json:"warnings,omitempty"`
}

// AllFees returns all fee/installment records associated with this athlete,
// preserving backwards compatibility with adapters that populate only Fee.
func (r *CanonicalRecord) AllFees() []FeeRecord {
	if len(r.Fees) > 0 {
		return r.Fees
	}
	if r.Fee != nil {
		return []FeeRecord{*r.Fee}
	}
	return nil
}

// SheetPreview summarizes a parsed worksheet or ZIP entry for the Import Wizard UI.
type SheetPreview struct {
	Name    string   `json:"name"`
	Headers []string `json:"headers"`
	Rows    int      `json:"rows"`
}

// RowError records a validation error on a specific input row.
type RowError struct {
	Row     int    `json:"row"`
	Sheet   string `json:"sheet,omitempty"`
	Message string `json:"message"`
}

// ParseResult is the full normalized output of parsing a file with a MigrationAdapter.
type ParseResult struct {
	AdapterID        string            `json:"preset_id"`
	AdapterName      string            `json:"preset_name"`
	AutoDetected     bool              `json:"auto_detected"`
	Confidence       int               `json:"confidence"`
	Sheets           []SheetPreview    `json:"sheets"`
	Headers          []string          `json:"headers"`
	SampleRows       [][]string        `json:"sample_rows"`
	TotalRows        int               `json:"total_rows"`
	SuggestedMapping map[string]string `json:"suggested_mapping"`
	Records          []CanonicalRecord `json:"-"`
	UnmatchedFiles   []string          `json:"unmatched_files,omitempty"`
	Warnings         []string          `json:"warnings"`
	Errors           []RowError        `json:"errors"`
}

// MigrationAdapter converts competitor export files into canonical MiaASD records.
type MigrationAdapter interface {
	Info() AdapterInfo
	// Detect inspects parsed sheets and returns a confidence score (0..100).
	Detect(sheets []tabular.Sheet) int
	// SuggestMapping proposes MiaASD canonical field -> source column header mappings.
	SuggestMapping(headers []string) map[string]string
	// Parse normalizes one or more sheets into canonical multi-entity records.
	Parse(sheets []tabular.Sheet, customMapping map[string]string) (*ParseResult, error)
}
