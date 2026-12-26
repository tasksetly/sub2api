package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const invoiceMinimumAmount = "100.00"

type InvoiceApplicationInput struct {
	PaymentOrderIDs    []int64       `json:"payment_order_ids"`
	RedeemCodeIDs      []int64       `json:"redeem_code_ids"`
	ConfirmedAmount    string        `json:"confirmed_amount,omitempty"`
	InvoiceType        string        `json:"invoice_type"`
	InvoiceSubjectType string        `json:"invoice_subject_type,omitempty"`
	CompanyMode        string        `json:"company_mode,omitempty"`
	CompanyOption      string        `json:"company_option,omitempty"`
	CompanyName        string        `json:"company_name,omitempty"`
	Title              string        `json:"title"`
	TaxNumber          string        `json:"tax_number,omitempty"`
	RecipientEmail     string        `json:"recipient_email,omitempty"`
	Category           string        `json:"category"`
	InvoiceRemark      string        `json:"invoice_remark,omitempty"`
	InvoiceSpecs       []InvoiceSpec `json:"invoice_specs,omitempty"`
	ConfirmedFee       string        `json:"confirmed_fee,omitempty"`
}

type InvoiceApplication struct {
	ID                   int64             `json:"id"`
	ClientOrderNo        string            `json:"client_order_no"`
	RemoteOrderID        string            `json:"remote_order_id,omitempty"`
	Status               string            `json:"status"`
	InvoiceType          string            `json:"invoice_type"`
	Title                string            `json:"title"`
	Category             string            `json:"category"`
	Amount               string            `json:"amount"`
	ChargedAmount        string            `json:"charged_amount"`
	BalanceHoldAmount    *string           `json:"balance_hold_amount,omitempty"`
	BalanceChargedAmount *string           `json:"balance_charged_amount,omitempty"`
	OrderIDs             []int64           `json:"order_ids"`
	RedeemCodeIDs        []int64           `json:"redeem_code_ids,omitempty"`
	RemoteData           json.RawMessage   `json:"remote_data,omitempty"`
	InvoiceSpecs         []json.RawMessage `json:"invoice_specs"`
	ErrorCode            string            `json:"error_code,omitempty"`
	ErrorMessage         string            `json:"error_message,omitempty"`
	CreatedAt            time.Time         `json:"created_at"`
	UpdatedAt            time.Time         `json:"updated_at"`
}

type InvoiceApplicationService struct {
	db       *sql.DB
	redeem   *RedeemService
	settings SettingRepository
	fallback config.InvoiceAPIConfig
}

func NewInvoiceApplicationService(database *sql.DB, cfg config.InvoiceAPIConfig, redeem *RedeemService, settings SettingRepository) *InvoiceApplicationService {
	return &InvoiceApplicationService{db: database, redeem: redeem, settings: settings, fallback: cfg}
}

func (s *InvoiceApplicationService) Options(ctx context.Context) (json.RawMessage, error) {
	client, err := s.configuredClient(ctx)
	if err != nil {
		return nil, err
	}
	return callInvoiceJSON(ctx, client, "GET", "/openapi/v1/invoice-options", nil)
}

func (s *InvoiceApplicationService) ReservedOrderIDs(ctx context.Context, userID int64, orderIDs []int64) (map[int64]bool, error) {
	reserved := make(map[int64]bool)
	if s == nil || s.db == nil || len(orderIDs) == 0 {
		return reserved, nil
	}
	args := []any{userID}
	marks := make([]string, len(orderIDs))
	for index, id := range orderIDs {
		args = append(args, id)
		marks[index] = "$" + strconv.Itoa(index+2)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT orders.payment_order_id FROM invoice_application_orders AS orders
		JOIN invoice_applications AS applications ON applications.id = orders.application_id
		WHERE applications.user_id = $1 AND orders.reserved = TRUE
		  AND orders.payment_order_id IN (`+strings.Join(marks, ",")+")", args...)
	if err != nil {
		return nil, fmt.Errorf("load invoice reservations for payment orders: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var orderID int64
		if err := rows.Scan(&orderID); err != nil {
			return nil, fmt.Errorf("read invoice reservation: %w", err)
		}
		reserved[orderID] = true
	}
	return reserved, rows.Err()
}

func (s *InvoiceApplicationService) Preview(ctx context.Context, userID int64, input InvoiceApplicationInput) (json.RawMessage, error) {
	client, err := s.configuredClient(ctx)
	if err != nil {
		return nil, err
	}
	amount, err := s.quoteInvoiceSources(ctx, userID, input)
	if err != nil {
		return nil, err
	}
	body, err := marshalInvoicePayload(input, amount, "")
	if err != nil {
		return nil, err
	}
	quote, err := previewInvoiceFee(ctx, client, body)
	if err != nil {
		return nil, err
	}
	var balanceSufficient bool
	err = s.db.QueryRowContext(ctx, `
		SELECT $2::numeric = 0 OR balance >= $2::numeric
		FROM users WHERE id = $1 AND deleted_at IS NULL`, userID, quote.fee.StringFixed(2)).Scan(&balanceSufficient)
	if err != nil {
		return nil, fmt.Errorf("check user balance for invoice preview: %w", err)
	}
	quote.data["userBalanceSufficient"] = json.RawMessage(strconv.FormatBool(balanceSufficient))
	quote.data["invoiceAmount"] = json.RawMessage(strconv.Quote(amount.StringFixed(2)))
	return json.Marshal(quote.data)
}

func (s *InvoiceApplicationService) Create(ctx context.Context, userID int64, input InvoiceApplicationInput) (*InvoiceApplication, error) {
	client, err := s.configuredClient(ctx)
	if err != nil {
		return nil, err
	}
	amount, err := s.quoteInvoiceSources(ctx, userID, input)
	if err != nil {
		return nil, err
	}
	if len(input.RedeemCodeIDs) != 0 {
		confirmed, err := parseInvoiceAmount(input.ConfirmedAmount)
		if err != nil || !confirmed.Equal(amount) {
			return nil, invoiceSourceAmountChanged()
		}
	}
	confirmedFee, err := parseInvoiceAmount(input.ConfirmedFee)
	if err != nil {
		return nil, infraerrors.BadRequest("INVOICE_FEE_CONFIRMATION_REQUIRED", "preview and confirm the invoice service fee")
	}
	previewBody, err := marshalInvoicePayload(input, amount, "")
	if err != nil {
		return nil, err
	}
	quote, err := previewInvoiceFee(ctx, client, previewBody)
	if err != nil {
		return nil, err
	}
	if !quote.fee.Equal(confirmedFee) {
		return nil, infraerrors.Conflict("INVOICE_FEE_CHANGED", "invoice service fee changed, preview it again")
	}
	if !quote.providerBalanceSufficient {
		return nil, infraerrors.ServiceUnavailable("INVOICE_PROVIDER_BALANCE_INSUFFICIENT", "invoice service wallet balance is insufficient")
	}
	clientOrderNo, err := newInvoiceClientOrderNo()
	if err != nil {
		return nil, infraerrors.InternalServer("INVOICE_ORDER_CREATE_FAILED", "could not create invoice application")
	}
	body, err := marshalInvoicePayload(input, amount, clientOrderNo)
	if err != nil {
		return nil, err
	}
	applicationID, err := s.persistApplication(ctx, userID, clientOrderNo, input, amount, body, quote.fee)
	if err != nil {
		return nil, err
	}
	if quote.fee.IsPositive() {
		s.invalidateBalanceCache(ctx, userID)
	}
	return s.submit(ctx, client, userID, applicationID)
}

func (s *InvoiceApplicationService) List(ctx context.Context, userID int64) ([]InvoiceApplication, error) {
	if err := s.requireDatabase(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, client_order_no, COALESCE(remote_order_id, ''), status, invoice_type, title,
		       category, amount::text, charged_amount::text, remote_data, error_code, error_message,
		       created_at, updated_at, balance_hold_amount::text, balance_charged_amount::text, request_body
		FROM invoice_applications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 50`, userID)
	if err != nil {
		return nil, fmt.Errorf("list invoice applications: %w", err)
	}
	defer rows.Close()
	applications := make([]InvoiceApplication, 0)
	for rows.Next() {
		application, scanErr := scanInvoiceApplication(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		applications = append(applications, *application)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invoice applications: %w", err)
	}
	if len(applications) == 0 {
		return applications, nil
	}
	args := make([]any, len(applications))
	marks := make([]string, len(applications))
	for i := range applications {
		args[i] = applications[i].ID
		marks[i] = "$" + strconv.Itoa(i+1)
	}
	orderRows, err := s.db.QueryContext(ctx, `SELECT application_id, source_id, is_redeem FROM (`+invoiceApplicationSourcesSQL+`) sources WHERE application_id IN (`+strings.Join(marks, ",")+")", args...)
	if err != nil {
		return nil, fmt.Errorf("list invoice application orders: %w", err)
	}
	defer orderRows.Close()
	byID := make(map[int64]int, len(applications))
	for i := range applications {
		byID[applications[i].ID] = i
		applications[i].OrderIDs = make([]int64, 0, 2)
	}
	for orderRows.Next() {
		var applicationID, sourceID int64
		var isRedeem bool
		if err := orderRows.Scan(&applicationID, &sourceID, &isRedeem); err != nil {
			return nil, err
		}
		if index, ok := byID[applicationID]; ok {
			applications[index].appendSource(sourceID, isRedeem)
		}
	}
	return applications, orderRows.Err()
}

func (s *InvoiceApplicationService) Get(ctx context.Context, userID, applicationID int64, refresh bool) (*InvoiceApplication, error) {
	application, err := s.loadApplication(ctx, userID, applicationID)
	if err != nil {
		return nil, err
	}
	if !refresh || application.Status == "rejected" {
		return application, nil
	}
	client, err := s.configuredClient(ctx)
	if err != nil {
		return nil, err
	}
	return s.refresh(ctx, client, userID, application)
}

func (s *InvoiceApplicationService) DownloadPDF(ctx context.Context, userID, applicationID int64) (*invoice.PDF, error) {
	return s.DownloadInvoicePDF(ctx, userID, applicationID, "")
}

func (s *InvoiceApplicationService) DownloadInvoicePDF(ctx context.Context, userID, applicationID int64, pdfID string) (*invoice.PDF, error) {
	if pdfID != "" && !validInvoiceRemoteID(pdfID) {
		return nil, infraerrors.BadRequest("INVALID_INVOICE_PDF_ID", "invalid invoice PDF ID")
	}
	application, err := s.loadApplication(ctx, userID, applicationID)
	if err != nil {
		return nil, err
	}
	if application.Status == "rejected" {
		return nil, infraerrors.Conflict("INVOICE_NOT_READY", "invoice PDF is not ready")
	}
	client, err := s.configuredClient(ctx)
	if err != nil {
		return nil, err
	}
	application, err = s.refresh(ctx, client, userID, application)
	if err != nil {
		return nil, err
	}
	if application.RemoteOrderID == "" {
		return nil, infraerrors.Conflict("INVOICE_NOT_READY", "invoice is still being submitted")
	}
	if application.Status != "issued" {
		return nil, infraerrors.Conflict("INVOICE_NOT_READY", "invoice PDF is not ready")
	}
	target := "/openapi/v1/orders/" + application.RemoteOrderID + "/pdf"
	if pdfID != "" {
		target = "/openapi/v1/orders/" + application.RemoteOrderID + "/pdfs/" + pdfID
	}
	file, err := client.DownloadPDF(ctx, target)
	if err != nil {
		return nil, mapInvoiceAPIError(err)
	}
	return file, nil
}

func (s *InvoiceApplicationService) refresh(ctx context.Context, client *invoice.Client, userID int64, application *InvoiceApplication) (*InvoiceApplication, error) {
	target := "/openapi/v1/orders?clientOrderNo=" + url.QueryEscape(application.ClientOrderNo)
	if application.RemoteOrderID != "" {
		target = "/openapi/v1/orders/" + application.RemoteOrderID
	}
	data, err := client.CallJSON(ctx, "GET", target, nil)
	if err == nil {
		if updateErr := s.updateRemoteData(ctx, userID, application.ID, data); updateErr != nil {
			return nil, updateErr
		}
		application, err = s.loadApplication(ctx, userID, application.ID)
		if err != nil || application.BalanceHoldAmount == nil {
			return application, err
		}
		// A status response may omit the fee. Replay the accepted order to obtain its original charge.
		return s.submit(ctx, client, userID, application.ID)
	}
	var apiErr *invoice.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
		if application.RemoteOrderID == "" || application.BalanceHoldAmount != nil {
			return s.submit(ctx, client, userID, application.ID)
		}
		return application, nil
	}
	return nil, mapInvoiceAPIError(err)
}

func (s *InvoiceApplicationService) submit(ctx context.Context, client *invoice.Client, userID, applicationID int64) (*InvoiceApplication, error) {
	// Once the hold is committed, record the upstream result even if the browser disconnects.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	var persistedBody string
	var retry bool
	err := s.db.QueryRowContext(ctx, `
		WITH attempt AS (
		    SELECT id, last_submit_at FROM invoice_applications
		    WHERE id = $1 AND user_id = $2 AND status <> 'rejected'
		      AND (status = 'submitting' OR balance_hold_amount IS NOT NULL)
		      AND (last_submit_at IS NULL OR last_submit_at <= NOW() - INTERVAL '25 seconds')
		    FOR UPDATE
		)
		UPDATE invoice_applications AS application SET last_submit_at = NOW(), updated_at = NOW()
		FROM attempt WHERE application.id = attempt.id
		RETURNING application.request_body, attempt.last_submit_at IS NOT NULL`, applicationID, userID).Scan(&persistedBody, &retry)
	if errors.Is(err, sql.ErrNoRows) {
		return s.loadApplication(ctx, userID, applicationID)
	}
	if err != nil {
		return nil, fmt.Errorf("record invoice submission attempt: %w", err)
	}
	data, err := client.CallJSON(ctx, "POST", "/openapi/v1/orders", []byte(persistedBody))
	if err != nil {
		var apiErr *invoice.APIError
		if errors.As(err, &apiErr) && definitiveInvoiceRejection(apiErr, retry) {
			rejected, updateErr := s.rejectApplication(ctx, userID, applicationID, apiErr)
			if updateErr != nil {
				return nil, updateErr
			}
			if rejected {
				return nil, mapInvoiceAPIError(err)
			}
		}
		return s.loadApplication(ctx, userID, applicationID)
	}
	if err := s.updateRemoteData(ctx, userID, applicationID, data); err != nil {
		return nil, err
	}
	return s.loadApplication(ctx, userID, applicationID)
}

func definitiveInvoiceRejection(err *invoice.APIError, retry bool) bool {
	switch err.Code {
	case "INVALID_REQUEST", "BALANCE_INSUFFICIENT":
		return err.StatusCode == 400 || err.StatusCode == 409 || err.StatusCode == 413
	case "ENTERPRISE_VERIFY_FAILED":
		return err.StatusCode == 422 && !retry
	case "AUTH_INVALID", "SERVER_CALL_REQUIRED", "REQUEST_REJECTED", "FORBIDDEN",
		"MEMBER_DISABLED", "NOTIFICATION_BINDING_REQUIRED", "RATE_LIMITED", "API_NOT_CONFIGURED":
		// These errors may occur before an earlier accepted order is looked up.
		return !retry
	default:
		return false
	}
}

func (s *InvoiceApplicationService) quoteInvoiceSources(ctx context.Context, userID int64, input InvoiceApplicationInput) (decimal.Decimal, error) {
	if err := validateInvoiceInput(input); err != nil {
		return decimal.Zero, err
	}
	count := len(input.PaymentOrderIDs) + len(input.RedeemCodeIDs)
	if count < 1 || count > 100 || len(uniquePositiveOrderIDs(input.PaymentOrderIDs)) != len(input.PaymentOrderIDs) ||
		len(uniquePositiveOrderIDs(input.RedeemCodeIDs)) != len(input.RedeemCodeIDs) {
		return decimal.Zero, infraerrors.BadRequest("INVALID_INVOICE_ORDERS", "select 1 to 100 distinct payment orders or redemption records")
	}
	amount, err := sumInvoiceSources(ctx, s.db, userID, input, false)
	if err != nil {
		return decimal.Zero, err
	}
	return amount, s.ensureOrdersUnclaimed(ctx, input.PaymentOrderIDs)
}

func sumInvoiceSources(ctx context.Context, q invoiceQueryer, userID int64, input InvoiceApplicationInput, lock bool) (decimal.Decimal, error) {
	amount, err := sumEligibleOrders(ctx, q, userID, input.PaymentOrderIDs, lock)
	if err != nil {
		return decimal.Zero, err
	}
	redeemAmount, err := sumInvoiceRedeems(ctx, q, userID, input.RedeemCodeIDs, lock)
	if err != nil {
		return decimal.Zero, err
	}
	return validateInvoiceTotal(amount.Add(redeemAmount))
}

func (s *InvoiceApplicationService) ensureOrdersUnclaimed(ctx context.Context, orderIDs []int64) error {
	if len(orderIDs) == 0 {
		return nil
	}
	marks := make([]string, len(orderIDs))
	args := make([]any, len(orderIDs))
	for index, orderID := range orderIDs {
		marks[index] = "$" + strconv.Itoa(index+1)
		args[index] = orderID
	}
	var reserved bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM invoice_application_orders WHERE payment_order_id IN (`+strings.Join(marks, ",")+") AND reserved = TRUE)", args...).Scan(&reserved)
	if err != nil {
		return fmt.Errorf("check invoice payment order reservations: %w", err)
	}
	if reserved {
		return infraerrors.Conflict("INVOICE_ORDER_RESERVED", "one or more payment orders already belong to an invoice application")
	}
	return nil
}

type invoiceQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func sumEligibleOrders(ctx context.Context, queryer invoiceQueryer, userID int64, orderIDs []int64, lock bool) (decimal.Decimal, error) {
	if len(orderIDs) == 0 {
		return decimal.Zero, nil
	}
	args := []any{userID}
	marks := make([]string, len(orderIDs))
	for i, orderID := range orderIDs {
		args = append(args, orderID)
		marks[i] = "$" + strconv.Itoa(i+2)
	}
	query := `SELECT id, status, pay_amount::text, refund_amount::text, provider_snapshot FROM payment_orders WHERE user_id = $1 AND id IN (` + strings.Join(marks, ",") + ") ORDER BY id"
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return decimal.Zero, fmt.Errorf("load invoice payment orders: %w", err)
	}
	defer rows.Close()
	total := decimal.Zero
	count := 0
	for rows.Next() {
		var id int64
		var status, payAmount, refundAmount string
		var snapshot []byte
		if err := rows.Scan(&id, &status, &payAmount, &refundAmount, &snapshot); err != nil {
			return decimal.Zero, fmt.Errorf("read invoice payment order: %w", err)
		}
		if status != OrderStatusCompleted {
			return decimal.Zero, infraerrors.BadRequest("INVOICE_ORDER_INELIGIBLE", "only completed payment orders can be invoiced")
		}
		refund, err := decimal.NewFromString(refundAmount)
		if err != nil || !refund.IsZero() {
			return decimal.Zero, infraerrors.BadRequest("INVOICE_ORDER_INELIGIBLE", "refunded payment orders cannot be invoiced")
		}
		if invoiceOrderCurrency(snapshot) != "CNY" {
			return decimal.Zero, infraerrors.BadRequest("INVOICE_CURRENCY_UNSUPPORTED", "agent-qq invoices currently support CNY payment orders")
		}
		paid, err := decimal.NewFromString(payAmount)
		if err != nil || !paid.IsPositive() {
			return decimal.Zero, infraerrors.BadRequest("INVOICE_ORDER_INELIGIBLE", "payment order amount is invalid")
		}
		total = total.Add(paid)
		count++
	}
	if err := rows.Err(); err != nil {
		return decimal.Zero, fmt.Errorf("iterate invoice payment orders: %w", err)
	}
	if count != len(orderIDs) {
		return decimal.Zero, infraerrors.NotFound("INVOICE_ORDER_NOT_FOUND", "one or more payment orders were not found")
	}
	return total, nil
}

func validateInvoiceTotal(total decimal.Decimal) (decimal.Decimal, error) {
	if total.LessThanOrEqual(decimal.RequireFromString(invoiceMinimumAmount)) {
		return decimal.Zero, infraerrors.BadRequest("INVOICE_AMOUNT_TOO_LOW", "invoice amount must be greater than 100.00 CNY")
	}
	if total.GreaterThan(decimal.RequireFromString("9999999999.99")) {
		return decimal.Zero, infraerrors.BadRequest("INVALID_INVOICE_AMOUNT", "invoice amount exceeds the supported limit")
	}
	return total.Round(2), nil
}

func invoiceOrderCurrency(snapshot []byte) string {
	if len(snapshot) == 0 {
		return "CNY"
	}
	var value struct {
		Currency string `json:"currency"`
	}
	if json.Unmarshal(snapshot, &value) != nil || strings.TrimSpace(value.Currency) == "" {
		return "CNY"
	}
	return strings.ToUpper(strings.TrimSpace(value.Currency))
}

func validateInvoiceInput(input InvoiceApplicationInput) error {
	if input.InvoiceSubjectType != "" && input.InvoiceSubjectType != "company" {
		return infraerrors.BadRequest("INVALID_INVOICE_SUBJECT", "only company invoices are supported")
	}
	input.InvoiceType = strings.TrimSpace(input.InvoiceType)
	input.Title = strings.TrimSpace(input.Title)
	input.Category = strings.TrimSpace(input.Category)
	if input.InvoiceType == "" || len([]rune(input.InvoiceType)) > 80 || input.Title == "" || len([]rune(input.Title)) > 120 || input.Category == "" || len([]rune(input.Category)) > 80 {
		return infraerrors.BadRequest("INVALID_INVOICE_FIELDS", "invoice type, title and category are required and must be within their length limits")
	}
	for _, value := range []string{input.InvoiceType, input.Title, input.Category, input.CompanyMode, input.CompanyOption, input.CompanyName} {
		for _, character := range value {
			if unicode.IsControl(character) {
				return infraerrors.BadRequest("INVALID_INVOICE_FIELDS", "invoice fields cannot contain control characters")
			}
		}
	}
	if strings.Contains(input.Title, "<") || strings.Contains(input.Title, ">") {
		return infraerrors.BadRequest("INVALID_INVOICE_TITLE", "invoice title cannot contain HTML markup")
	}
	if strings.ContainsAny(input.TaxNumber, " \t\r\n") || len(input.TaxNumber) > 40 {
		return infraerrors.BadRequest("INVALID_TAX_NUMBER", "tax number may contain at most 40 letters and digits")
	}
	for _, character := range input.TaxNumber {
		if !((character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9')) {
			return infraerrors.BadRequest("INVALID_TAX_NUMBER", "tax number may contain only letters and digits")
		}
	}
	if input.RecipientEmail != "" {
		parsed, err := mail.ParseAddress(input.RecipientEmail)
		if err != nil || parsed.Address != input.RecipientEmail {
			return infraerrors.BadRequest("INVALID_RECIPIENT_EMAIL", "recipient email is invalid")
		}
	}
	if len([]rune(input.InvoiceRemark)) > 1000 || strings.IndexByte(input.InvoiceRemark, 0) >= 0 {
		return infraerrors.BadRequest("INVALID_INVOICE_REMARK", "invoice remark must be at most 1000 characters")
	}
	if input.CompanyMode != "" && input.CompanyMode != "random" && input.CompanyMode != "fixed" {
		return infraerrors.BadRequest("INVALID_COMPANY_MODE", "company mode must be random or fixed")
	}
	return validateInvoiceSpecs(input.InvoiceSpecs)
}

type agentInvoiceRequest struct {
	ClientOrderNo      string        `json:"clientOrderNo,omitempty"`
	InvoiceType        string        `json:"invoiceType"`
	InvoiceSubjectType string        `json:"invoiceSubjectType"`
	CompanyMode        string        `json:"companyMode,omitempty"`
	CompanyOption      string        `json:"companyOption,omitempty"`
	CompanyName        string        `json:"companyName,omitempty"`
	Title              string        `json:"title"`
	TaxNumber          string        `json:"taxNumber,omitempty"`
	RecipientEmail     string        `json:"recipientEmail,omitempty"`
	Category           string        `json:"category"`
	Amount             string        `json:"amount"`
	InvoiceRemark      string        `json:"invoiceRemark,omitempty"`
	InvoiceSpecs       []InvoiceSpec `json:"invoiceSpecs,omitempty"`
}

func marshalInvoicePayload(input InvoiceApplicationInput, amount decimal.Decimal, clientOrderNo string) ([]byte, error) {
	if err := validateInvoiceInput(input); err != nil {
		return nil, err
	}
	companyMode := strings.TrimSpace(input.CompanyMode)
	if input.CompanyOption != "" {
		companyMode = ""
	} else if companyMode == "" {
		companyMode = "random"
	}
	payload := agentInvoiceRequest{
		ClientOrderNo:      clientOrderNo,
		InvoiceType:        strings.TrimSpace(input.InvoiceType),
		InvoiceSubjectType: "company",
		CompanyMode:        companyMode,
		CompanyOption:      strings.TrimSpace(input.CompanyOption),
		CompanyName:        strings.TrimSpace(input.CompanyName),
		Title:              strings.TrimSpace(input.Title),
		TaxNumber:          strings.TrimSpace(input.TaxNumber),
		RecipientEmail:     strings.TrimSpace(input.RecipientEmail),
		Category:           strings.TrimSpace(input.Category),
		Amount:             amount.StringFixed(2),
		InvoiceRemark:      input.InvoiceRemark,
		InvoiceSpecs:       input.InvoiceSpecs,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if len(body) > invoice.MaxRequestBytes {
		return nil, infraerrors.New(413, "INVALID_INVOICE_FIELDS", "invoice request exceeds 128 KiB")
	}
	return body, nil
}

func invoiceSourceAmountChanged() error {
	return infraerrors.Conflict("INVOICE_ORDER_CHANGED", "invoiceable amounts changed, preview again")
}

func (s *InvoiceApplicationService) persistApplication(ctx context.Context, userID int64, clientOrderNo string, input InvoiceApplicationInput, amount decimal.Decimal, body []byte, fee decimal.Decimal) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin invoice persistence: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	currentAmount, err := sumInvoiceSources(ctx, tx, userID, input, true)
	if err != nil {
		return 0, err
	}
	if !currentAmount.Equal(amount) {
		return 0, invoiceSourceAmountChanged()
	}
	applicationID, err := insertInvoiceApplication(ctx, tx, userID, clientOrderNo, input, amount, body, fee)
	if err != nil {
		return 0, err
	}
	for _, orderID := range input.PaymentOrderIDs {
		result, err := tx.ExecContext(ctx, `INSERT INTO invoice_application_orders(application_id, payment_order_id, reserved) VALUES ($1, $2, TRUE) ON CONFLICT DO NOTHING`, applicationID, orderID)
		if err != nil {
			return 0, fmt.Errorf("reserve payment order for invoice: %w", err)
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return 0, infraerrors.Conflict("INVOICE_ORDER_RESERVED", "one or more payment orders already belong to an invoice application")
		}
	}
	if err := reserveInvoiceRedeems(ctx, tx, applicationID, input.RedeemCodeIDs); err != nil {
		return 0, err
	}
	if err := holdInvoiceBalance(ctx, tx, userID, fee); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit invoice application: %w", err)
	}
	return applicationID, nil
}

func insertInvoiceApplication(ctx context.Context, tx *sql.Tx, userID int64, clientOrderNo string, input InvoiceApplicationInput, amount decimal.Decimal, body []byte, fee decimal.Decimal) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO invoice_applications(user_id, client_order_no, status, invoice_type, title, category, amount, request_body, balance_hold_amount)
		VALUES ($1, $2, 'submitting', $3, $4, $5, $6, $7, $8)
		RETURNING id`, userID, clientOrderNo, strings.TrimSpace(input.InvoiceType), strings.TrimSpace(input.Title), strings.TrimSpace(input.Category), amount.StringFixed(2), string(body), fee.StringFixed(2)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("save invoice application: %w", err)
	}
	return id, nil
}

func (s *InvoiceApplicationService) loadApplication(ctx context.Context, userID, applicationID int64) (*InvoiceApplication, error) {
	if err := s.requireDatabase(); err != nil {
		return nil, err
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, client_order_no, COALESCE(remote_order_id, ''), status, invoice_type, title,
		       category, amount::text, charged_amount::text, remote_data, error_code, error_message,
		       created_at, updated_at, balance_hold_amount::text, balance_charged_amount::text, request_body
		FROM invoice_applications WHERE id = $1 AND user_id = $2`, applicationID, userID)
	application, err := scanInvoiceApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("INVOICE_NOT_FOUND", "invoice application not found")
	}
	if err != nil {
		return nil, fmt.Errorf("load invoice application: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source_id, is_redeem FROM (`+invoiceApplicationSourcesSQL+`) sources WHERE application_id = $1 ORDER BY source_id`, applicationID)
	if err != nil {
		return nil, fmt.Errorf("load invoice application orders: %w", err)
	}
	defer rows.Close()
	application.OrderIDs = make([]int64, 0, 2)
	for rows.Next() {
		var sourceID int64
		var isRedeem bool
		if err := rows.Scan(&sourceID, &isRedeem); err != nil {
			return nil, err
		}
		application.appendSource(sourceID, isRedeem)
	}
	return application, rows.Err()
}

const invoiceApplicationSourcesSQL = `SELECT application_id, payment_order_id AS source_id, FALSE AS is_redeem FROM invoice_application_orders
	UNION ALL SELECT application_id, redeem_code_id, TRUE FROM invoice_application_redeems`

func (a *InvoiceApplication) appendSource(id int64, isRedeem bool) {
	if isRedeem {
		a.RedeemCodeIDs = append(a.RedeemCodeIDs, id)
	} else {
		a.OrderIDs = append(a.OrderIDs, id)
	}
}

type invoiceScanner interface {
	Scan(...any) error
}

func scanInvoiceApplication(row invoiceScanner) (*InvoiceApplication, error) {
	var application InvoiceApplication
	var remoteID, errorCode, errorMessage sql.NullString
	var remoteData []byte
	var requestBody string
	if err := row.Scan(&application.ID, &application.ClientOrderNo, &remoteID, &application.Status,
		&application.InvoiceType, &application.Title, &application.Category, &application.Amount,
		&application.ChargedAmount, &remoteData, &errorCode, &errorMessage, &application.CreatedAt,
		&application.UpdatedAt, &application.BalanceHoldAmount, &application.BalanceChargedAmount, &requestBody); err != nil {
		return nil, err
	}
	application.RemoteOrderID = remoteID.String
	application.ErrorCode = errorCode.String
	application.ErrorMessage = errorMessage.String
	if len(remoteData) > 0 {
		application.RemoteData = append(json.RawMessage(nil), remoteData...)
	}
	var details struct {
		InvoiceSpecs []json.RawMessage `json:"invoiceSpecs"`
	}
	if err := json.Unmarshal([]byte(requestBody), &details); err != nil {
		return nil, fmt.Errorf("decode saved invoice details: %w", err)
	}
	if len(remoteData) > 0 {
		if err := json.Unmarshal(remoteData, &details); err != nil {
			return nil, fmt.Errorf("decode remote invoice details: %w", err)
		}
	}
	application.InvoiceSpecs = details.InvoiceSpecs
	if application.InvoiceSpecs == nil {
		application.InvoiceSpecs = make([]json.RawMessage, 0)
	}
	return &application, nil
}

func (s *InvoiceApplicationService) updateRemoteData(ctx context.Context, userID, applicationID int64, data json.RawMessage) error {
	var remote struct {
		OrderID       string `json:"orderId"`
		Status        string `json:"status"`
		ChargedAmount string `json:"chargedAmount"`
	}
	if err := json.Unmarshal(data, &remote); err != nil {
		return fmt.Errorf("decode remote invoice status: %w", err)
	}
	remoteID := strings.TrimSpace(remote.OrderID)
	if !validInvoiceRemoteID(remoteID) {
		return infraerrors.ServiceUnavailable("INVOICE_API_UNAVAILABLE", "invoice service returned an invalid order ID")
	}
	status := remote.Status
	if status != "issued" && status != "failed" {
		status = "processing"
	}
	var fee *string
	if amount, err := parseInvoiceAmount(remote.ChargedAmount); err == nil {
		value := amount.StringFixed(2)
		fee = &value
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin accepted invoice update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var hold sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT balance_hold_amount::text
		FROM invoice_applications
		WHERE id = $1 AND user_id = $2 AND status <> 'rejected'
		  AND (remote_order_id IS NULL OR remote_order_id = $3)
		FOR UPDATE`, applicationID, userID, remoteID).Scan(&hold)
	if err != nil {
		return fmt.Errorf("lock accepted invoice application: %w", err)
	}
	settle := hold.Valid && fee != nil
	if settle {
		if err := settleInvoiceBalance(ctx, tx, userID, hold.String, *fee); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE invoice_applications
		SET remote_order_id = $2,
		    status = CASE WHEN $3 = 'processing' AND status IN ('issued', 'failed') THEN status ELSE $3 END,
		    charged_amount = COALESCE(balance_charged_amount, $4::numeric, charged_amount),
		    remote_data = COALESCE(remote_data, '{}'::jsonb) || $5::jsonb,
		    balance_hold_amount = CASE WHEN $6 THEN NULL ELSE balance_hold_amount END,
		    balance_charged_amount = CASE WHEN $6 THEN $4::numeric ELSE balance_charged_amount END,
		    error_code = '', error_message = '', updated_at = NOW()
		WHERE id = $1`, applicationID, remoteID, status, fee, string(sanitizeInvoiceData(data)), settle); err != nil {
		return fmt.Errorf("save accepted invoice application: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit accepted invoice update: %w", err)
	}
	if settle && (hold.String != "0.00" || *fee != "0.00") {
		s.invalidateBalanceCache(ctx, userID)
	}
	return nil
}

func sanitizeInvoiceData(data json.RawMessage) json.RawMessage {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil || values == nil {
		return data
	}
	delete(values, "availableBalance")
	delete(values, "totalBalance")
	delete(values, "frozenBalance")
	delete(values, "shortfall")
	sanitized, err := json.Marshal(values)
	if err != nil {
		return data
	}
	return sanitized
}

func (s *InvoiceApplicationService) rejectApplication(ctx context.Context, userID, applicationID int64, apiErr *invoice.APIError) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin rejected invoice update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var hold sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT balance_hold_amount::text FROM invoice_applications
		WHERE id = $1 AND user_id = $2 AND status = 'submitting' AND remote_order_id IS NULL
		FOR UPDATE`, applicationID, userID).Scan(&hold)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock rejected invoice application: %w", err)
	}
	if hold.Valid {
		if err := settleInvoiceBalance(ctx, tx, userID, hold.String, "0.00"); err != nil {
			return false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE invoice_applications
		SET status = 'rejected', balance_hold_amount = NULL, error_code = $2, error_message = $3, updated_at = NOW()
		WHERE id = $1`, applicationID, apiErr.Code, apiErr.Message); err != nil {
		return false, fmt.Errorf("save rejected invoice application: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invoice_application_orders SET reserved = FALSE WHERE application_id = $1`, applicationID); err != nil {
		return false, fmt.Errorf("release rejected invoice payment orders: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invoice_application_redeems SET reserved = FALSE WHERE application_id = $1`, applicationID); err != nil {
		return false, fmt.Errorf("release rejected invoice redemptions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit rejected invoice update: %w", err)
	}
	if hold.Valid && hold.String != "0.00" {
		s.invalidateBalanceCache(ctx, userID)
	}
	return true, nil
}

func (s *InvoiceApplicationService) configuredClient(ctx context.Context) (*invoice.Client, error) {
	if err := s.requireDatabase(); err != nil {
		return nil, err
	}
	settings, err := s.loadInvoiceSettings(ctx)
	if err != nil {
		return nil, err
	}
	client := settings.client()
	if !client.Configured() {
		return nil, infraerrors.ServiceUnavailable("INVOICE_API_NOT_CONFIGURED", "invoice service is not configured")
	}
	return client, nil
}

func (s *InvoiceApplicationService) requireDatabase() error {
	if s == nil || s.db == nil {
		return infraerrors.ServiceUnavailable("INVOICE_SERVICE_UNAVAILABLE", "invoice service is unavailable")
	}
	return nil
}

func callInvoiceJSON(ctx context.Context, client *invoice.Client, method, target string, body []byte) (json.RawMessage, error) {
	data, err := client.CallJSON(ctx, method, target, body)
	if err != nil {
		return nil, mapInvoiceAPIError(err)
	}
	return data, nil
}

func mapInvoiceAPIError(err error) error {
	var apiErr *invoice.APIError
	if !errors.As(err, &apiErr) {
		return infraerrors.ServiceUnavailable("INVOICE_API_UNAVAILABLE", "invoice service is temporarily unavailable")
	}
	message := apiErr.Message
	if message == "" {
		message = "invoice service request failed"
	}
	switch apiErr.StatusCode {
	case 400, 413:
		return infraerrors.New(apiErr.StatusCode, apiErr.Code, message)
	case 422:
		metadata := map[string]string{}
		if apiErr.Code == "ENTERPRISE_VERIFY_FAILED" && json.Valid(apiErr.Data) {
			metadata["enterprise_verification"] = string(apiErr.Data)
		}
		return infraerrors.New(422, apiErr.Code, message).WithMetadata(metadata)
	case 401, 403:
		return infraerrors.Forbidden(apiErr.Code, message)
	case 404:
		return infraerrors.NotFound(apiErr.Code, message)
	case 409:
		return infraerrors.Conflict(apiErr.Code, message)
	case 429:
		return infraerrors.TooManyRequests(apiErr.Code, message)
	default:
		return infraerrors.ServiceUnavailable(apiErr.Code, message)
	}
}

func parseInvoiceAmount(value string) (decimal.Decimal, error) {
	whole, fraction, hasFraction := strings.Cut(value, ".")
	if len(whole) == 0 || len(whole) > 10 || strings.Trim(whole, "0123456789") != "" ||
		(hasFraction && (len(fraction) == 0 || len(fraction) > 2 || strings.Trim(fraction, "0123456789") != "")) {
		return decimal.Zero, errors.New("invalid invoice amount")
	}
	return decimal.NewFromString(value)
}

func uniquePositiveOrderIDs(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		ids = append(ids, value)
	}
	return ids
}

func newInvoiceClientOrderNo() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return "sub2api-" + hex.EncodeToString(bytes), nil
}

func validInvoiceRemoteID(value string) bool {
	if len(value) != 36 || strings.ContainsAny(value, "/?#") {
		return false
	}
	for index, character := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if character != '-' {
				return false
			}
			continue
		}
		if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}
