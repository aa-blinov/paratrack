package appmodel

import "time"

type StripePaymentEvent struct {
	Signature  string `json:"-"`
	Body       []byte `json:"-"`
	ReceivedAt time.Time
}

type StripeWebhookRequest struct {
	Event    StripePaymentEvent
	ClientIP string
}

// InvoicePaymentRequest books one payment into an invoice's journal. PaidOn is
// the day the money arrived, as YYYY-MM-DD.
type InvoicePaymentRequest struct {
	TeamID      int64
	InvoiceID   int64
	CallerID    int64
	PaidOn      string
	AmountCents int
	Note        string
}

// InvoicePaymentReverseRequest reverses one journal entry entered by mistake.
type InvoicePaymentReverseRequest struct {
	TeamID    int64
	InvoiceID int64
	PaymentID int64
	CallerID  int64
	Note      string
}

// InvoicePaymentAllocationInput assigns part of one incoming payment to an
// invoice. AmountCents is positive; reversals are written by the store.
type InvoicePaymentAllocationInput struct {
	InvoiceID   int64
	AmountCents int
}

// InvoicePaymentBatchRequest records money received before it is fully
// allocated. Allocations may be empty or leave an unallocated remainder.
type InvoicePaymentBatchRequest struct {
	TeamID      int64
	CallerID    int64
	ClientID    int64
	ClientName  string
	Currency    string
	PaidOn      string
	AmountCents int
	Note        string
	Allocations []InvoicePaymentAllocationInput
}

// InvoicePaymentAllocationRequest assigns more of a batch's remainder.
type InvoicePaymentAllocationRequest struct {
	TeamID      int64
	CallerID    int64
	BatchID     int64
	Note        string
	Allocations []InvoicePaymentAllocationInput
}

// InvoicePaymentBatchReverseRequest reverses a whole incoming payment.
type InvoicePaymentBatchReverseRequest struct {
	TeamID   int64
	CallerID int64
	BatchID  int64
	Note     string
}

type ManualPaymentRequest struct {
	TeamID    int64
	InvoiceID int64
	CallerID  int64
	ClientIP  string
}
