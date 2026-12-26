package model

import "time"

const (
	InvoiceUnpaid              = "unpaid"
	InvoicePendingVerification = "pending_verification"
	InvoicePaid                = "paid"
	InvoiceOverdue             = "overdue"
)

type Invoice struct {
	ID            int64      `json:"id"`
	LeaseID       int64      `json:"lease_id"`
	InvoiceNumber string     `json:"invoice_number"`
	BillingPeriod string     `json:"billing_period"`
	Amount        float64    `json:"amount"`
	DueDate       time.Time  `json:"due_date"`
	PaymentMethod *string    `json:"payment_method"`
	ProofURL      *string    `json:"proof_url"`
	Status        string     `json:"status"`
	PaidAt        *time.Time `json:"paid_at"`
	RejectionNote *string    `json:"rejection_note"`
	CreatedAt     time.Time  `json:"created_at"`
}

type InvoiceCreateRequest struct {
	LeaseID       int64   `json:"lease_id"`
	BillingPeriod string  `json:"billing_period"`
	Amount        float64 `json:"amount"`
	DueDate       string  `json:"due_date"`
}

type InvoicePayRequest struct {
	PaymentMethod string `json:"payment_method"`
	ProofURL      string `json:"proof_url"`
}

type InvoiceRejectRequest struct {
	Note string `json:"note"`
}

type OverdueResult struct {
	Updated int64 `json:"updated" example:"3"`
}

type InvoiceGenerateRequest struct {
	BillingPeriod string `json:"billing_period" example:"2026-12"`
}

type GenerateResult struct {
	Created int64 `json:"created" example:"5"`
}