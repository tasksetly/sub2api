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
	PaymentOrderIDs    []int64 `json:"payment_order_ids"`
	InvoiceType        string  `json:"invoice_type"`
	InvoiceSubjectType string  `json:"invoice_subject_type,omitempty"`
	CompanyMode        string  `json:"company_mode,omitempty"`
	CompanyOption      string  `json:"company_option,omitempty"`
	CompanyName        string  `json:"company_name,omitempty"`
	Title              string  `json:"title"`
	TaxNumber          string  `json:"tax_number,omitempty"`
	RecipientEmail     string  `json:"recipient_email,omitempty"`
	Category           string  `json:"category"`
	InvoiceRemark      string  `json:"invoice_remark,omitempty"`
}

type InvoiceApplication struct {
	ID             int64           `json:"id"`
	ClientOrderNo  string          `json:"client_order_no"`
	RemoteOrderID  string          `json:"remote_order_id,omitempty"`
	Status         string          `json:"status"`
	InvoiceType    string          `json:"invoice_type"`
	Title          string          `json:"title"`
	Category       string          `json:"category"`
	Amount         string          `json:"amount"`
	ChargedAmount  string          `json:"charged_amount"`
	OrderIDs       []int64         `json:"order_ids"`
	RemoteData     json.RawMessage `json:"remote_data,omitempty"`
	ErrorCode      string          `json:"error_code,omitempty"`
	ErrorMessage   string          `json:"error_message,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	LastSubmitAt   *time.Time      `json:"last_submit_at,omitempty"`
}

type InvoiceApplicationService struct {
	db     *sql.DB
	client *invoice.Client
}

func NewInvoiceApplicationService(database *sql.DB, cfg config.InvoiceAPIConfig) *InvoiceApplicationService {
	return &InvoiceApplicationService{
		db: database,
		client: invoice.NewClient(invoice.Config{
			BaseURL: cfg.BaseURL,
			KeyID:   cfg.KeyID,
			Secret:  cfg.Secret,
		}),
	}
}

func (s *InvoiceApplicationService) Configured() bool {
	return s != nil && s.db != nil && s.client != nil && s.client.Configured()
}

func (s *InvoiceApplicationService) Options(ctx context.Context) (json.RawMessage, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	return s.callJSON(ctx, "GET", "/openapi/v1/invoice-options", nil)
}

func (s *InvoiceApplicationService) Preview(ctx context.Context, userID int64, input InvoiceApplicationInput) (json.RawMessage, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	amount, err := s.validateAndSumOrders(ctx, userID, input.PaymentOrderIDs, false)
	if err != nil {
		return nil, err
	}
	if err := s.ensureOrdersUnclaimed(ctx, input.PaymentOrderIDs); err != nil {
		return nil, err
	}
	body, err := marshalInvoicePayload(input, amount, "")
	if err != nil {
		return nil, err
	}
	data, err := s.callJSON(ctx, "POST", "/openapi/v1/orders/preview", body)
	if err != nil {
		return nil, err
	}
	return sanitizeInvoiceData(data), nil
}

func (s *InvoiceApplicationService) Create(ctx context.Context, userID int64, input InvoiceApplicationInput) (*InvoiceApplication, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	amount, orderIDs, err := s.reserveOrders(ctx, userID, input)
	if err != nil {
		return nil, err
	}
	clientOrderNo, err := newInvoiceClientOrderNo()
	if err != nil {
		return nil, infraerrors.InternalServer("INVOICE_ORDER_CREATE_FAILED", "could not create invoice application")
	}
	body, err := marshalInvoicePayload(input, amount, clientOrderNo)
	if err != nil {
		return nil, err
	}
	applicationID, err := s.persistApplication(ctx, userID, clientOrderNo, input, amount, orderIDs, body)
	if err != nil {
		return nil, err
	}
	return s.submit(ctx, applicationID, body)
}

func (s *InvoiceApplicationService) List(ctx context.Context, userID int64) ([]InvoiceApplication, error) {
	if err := s.requireDatabase(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, client_order_no, COALESCE(remote_order_id, ''), status, invoice_type, title,
		       category, amount::text, charged_amount::text, remote_data, error_code, error_message,
		       created_at, updated_at, last_submit_at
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
	orderRows, err := s.db.QueryContext(ctx, `SELECT application_id, payment_order_id FROM invoice_application_orders WHERE application_id IN (`+strings.Join(marks, ",")+")", args...)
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
		var applicationID, orderID int64
		if err := orderRows.Scan(&applicationID, &orderID); err != nil {
			return nil, err
		}
		if index, ok := byID[applicationID]; ok {
			applications[index].OrderIDs = append(applications[index].OrderIDs, orderID)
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
	return s.refresh(ctx, userID, application)
}

func (s *InvoiceApplicationService) DownloadPDF(ctx context.Context, userID, applicationID int64) (*invoice.PDF, error) {
	application, err := s.Get(ctx, userID, applicationID, true)
	if err != nil {
		return nil, err
	}
	if application.RemoteOrderID == "" {
		return nil, infraerrors.Conflict("INVOICE_NOT_READY", "invoice is still being submitted")
	}
	if application.Status != "issued" {
		return nil, infraerrors.Conflict("INVOICE_NOT_READY", "invoice PDF is not ready")
	}
	file, err := s.client.DownloadPDF(ctx, "/openapi/v1/orders/"+application.RemoteOrderID+"/pdf")
	if err != nil {
		return nil, mapInvoiceAPIError(err)
	}
	return file, nil
}

func (s *InvoiceApplicationService) refresh(ctx context.Context, userID int64, application *InvoiceApplication) (*InvoiceApplication, error) {
	target := "/openapi/v1/orders?clientOrderNo=" + url.QueryEscape(application.ClientOrderNo)
	if application.RemoteOrderID != "" {
		target = "/openapi/v1/orders/" + application.RemoteOrderID
	}
	data, err := s.client.CallJSON(ctx, "GET", target, nil)
	if err == nil {
		if updateErr := s.updateRemoteData(ctx, application.ID, data); updateErr != nil {
			return nil, updateErr
		}
		return s.loadApplication(ctx, userID, application.ID)
	}
	var apiErr *invoice.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 404 && application.RemoteOrderID == "" && application.LastSubmitAt != nil && time.Since(*application.LastSubmitAt) >= 5*time.Second {
		body, loadErr := s.loadApplicationRequestBody(ctx, application.ID)
		if loadErr != nil {
			return nil, loadErr
		}
		return s.submit(ctx, application.ID, body)
	}
	if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
		return application, nil
	}
	return nil, mapInvoiceAPIError(err)
}

func (s *InvoiceApplicationService) submit(ctx context.Context, applicationID int64, body []byte) (*InvoiceApplication, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE invoice_applications SET last_submit_at = NOW(), updated_at = NOW() WHERE id = $1`, applicationID); err != nil {
		return nil, fmt.Errorf("record invoice submission attempt: %w", err)
	}
	data, err := s.client.CallJSON(ctx, "POST", "/openapi/v1/orders", body)
	if err != nil {
		var apiErr *invoice.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode < 500 && apiErr.Code != "IDEMPOTENCY_CONFLICT" {
			if updateErr := s.rejectApplication(ctx, applicationID, apiErr); updateErr != nil {
				return nil, updateErr
			}
			return nil, mapInvoiceAPIError(err)
		}
		return s.loadApplicationByID(ctx, applicationID)
	}
	var result struct {
		OrderID      string `json:"orderId"`
		ChargedAmount string `json:"chargedAmount"`
	}
	if err := json.Unmarshal(data, &result); err != nil || !validInvoiceRemoteID(result.OrderID) {
		return s.loadApplicationByID(ctx, applicationID)
	}
	chargedAmount, err := parseInvoiceAmount(result.ChargedAmount)
	if err != nil {
		return s.loadApplicationByID(ctx, applicationID)
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE invoice_applications
		SET remote_order_id = $2, status = 'processing', charged_amount = $3,
		    remote_data = $4::jsonb, error_code = '', error_message = '', updated_at = NOW()
		WHERE id = $1`, applicationID, result.OrderID, chargedAmount.StringFixed(2), string(sanitizeInvoiceData(data))); err != nil {
		return nil, fmt.Errorf("save accepted invoice application: %w", err)
	}
	return s.loadApplicationByID(ctx, applicationID)
}

func (s *InvoiceApplicationService) reserveOrders(ctx context.Context, userID int64, input InvoiceApplicationInput) (decimal.Decimal, []int64, error) {
	if err := validateInvoiceInput(input); err != nil {
		return decimal.Zero, nil, err
	}
	orderIDs := uniquePositiveOrderIDs(input.PaymentOrderIDs)
	if len(orderIDs) == 0 || len(orderIDs) != len(input.PaymentOrderIDs) || len(orderIDs) > 100 {
		return decimal.Zero, nil, infraerrors.BadRequest("INVALID_INVOICE_ORDERS", "select between 1 and 100 distinct payment orders")
	}
	amount, err := sumEligibleOrders(ctx, s.db, userID, orderIDs, false)
	if err != nil {
		return decimal.Zero, nil, err
	}
	if err := s.ensureOrdersUnclaimed(ctx, orderIDs); err != nil {
		return decimal.Zero, nil, err
	}
	return amount, orderIDs, nil
}

func (s *InvoiceApplicationService) ensureOrdersUnclaimed(ctx context.Context, orderIDs []int64) error {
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

func (s *InvoiceApplicationService) validateAndSumOrders(ctx context.Context, userID int64, orderIDs []int64, lock bool) (decimal.Decimal, error) {
	if err := s.requireDatabase(); err != nil {
		return decimal.Zero, err
	}
	if len(orderIDs) == 0 || len(orderIDs) > 100 {
		return decimal.Zero, infraerrors.BadRequest("INVALID_INVOICE_ORDERS", "select between 1 and 100 payment orders")
	}
	ids := uniquePositiveOrderIDs(orderIDs)
	if len(ids) != len(orderIDs) {
		return decimal.Zero, infraerrors.BadRequest("INVALID_INVOICE_ORDERS", "payment order IDs must be distinct positive integers")
	}
	return sumEligibleOrders(ctx, s.db, userID, ids, lock)
}

type invoiceQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func sumEligibleOrders(ctx context.Context, queryer invoiceQueryer, userID int64, orderIDs []int64, lock bool) (decimal.Decimal, error) {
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
	if len(input.InvoiceRemark) > 1000 || strings.IndexByte(input.InvoiceRemark, 0) >= 0 {
		return infraerrors.BadRequest("INVALID_INVOICE_REMARK", "invoice remark must be at most 1000 characters")
	}
	if input.CompanyMode != "" && input.CompanyMode != "random" && input.CompanyMode != "fixed" {
		return infraerrors.BadRequest("INVALID_COMPANY_MODE", "company mode must be random or fixed")
	}
	return nil
}

type agentInvoiceRequest struct {
	ClientOrderNo      string `json:"clientOrderNo,omitempty"`
	InvoiceType        string `json:"invoiceType"`
	InvoiceSubjectType string `json:"invoiceSubjectType"`
	CompanyMode        string `json:"companyMode,omitempty"`
	CompanyOption      string `json:"companyOption,omitempty"`
	CompanyName        string `json:"companyName,omitempty"`
	Title              string `json:"title"`
	TaxNumber          string `json:"taxNumber,omitempty"`
	RecipientEmail     string `json:"recipientEmail,omitempty"`
	Category           string `json:"category"`
	Amount             string `json:"amount"`
	InvoiceRemark      string `json:"invoiceRemark,omitempty"`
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
	}
	return json.Marshal(payload)
}

func (s *InvoiceApplicationService) persistApplication(ctx context.Context, userID int64, clientOrderNo string, input InvoiceApplicationInput, amount decimal.Decimal, orderIDs []int64, body []byte) (int64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, fmt.Errorf("begin invoice persistence: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	currentAmount, err := sumEligibleOrders(ctx, tx, userID, orderIDs, true)
	if err != nil {
		return 0, err
	}
	if !currentAmount.Equal(amount) {
		return 0, infraerrors.Conflict("INVOICE_ORDER_CHANGED", "payment order amounts changed, refresh and try again")
	}
	applicationID, err := insertInvoiceApplication(ctx, tx, userID, clientOrderNo, input, amount, body)
	if err != nil {
		return 0, err
	}
	for _, orderID := range orderIDs {
		result, err := tx.ExecContext(ctx, `INSERT INTO invoice_application_orders(application_id, payment_order_id, reserved) VALUES ($1, $2, TRUE) ON CONFLICT DO NOTHING`, applicationID, orderID)
		if err != nil {
			return 0, fmt.Errorf("reserve payment order for invoice: %w", err)
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return 0, infraerrors.Conflict("INVOICE_ORDER_RESERVED", "one or more payment orders already belong to an invoice application")
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit invoice application: %w", err)
	}
	return applicationID, nil
}

func insertInvoiceApplication(ctx context.Context, tx *sql.Tx, userID int64, clientOrderNo string, input InvoiceApplicationInput, amount decimal.Decimal, body []byte) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO invoice_applications(user_id, client_order_no, status, invoice_type, title, category, amount, request_body, last_submit_at)
		VALUES ($1, $2, 'submitting', $3, $4, $5, $6, $7, NOW())
		RETURNING id`, userID, clientOrderNo, strings.TrimSpace(input.InvoiceType), strings.TrimSpace(input.Title), strings.TrimSpace(input.Category), amount.StringFixed(2), string(body)).Scan(&id)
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
		       created_at, updated_at, last_submit_at
		FROM invoice_applications WHERE id = $1 AND user_id = $2`, applicationID, userID)
	application, err := scanInvoiceApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("INVOICE_NOT_FOUND", "invoice application not found")
	}
	if err != nil {
		return nil, fmt.Errorf("load invoice application: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT payment_order_id FROM invoice_application_orders WHERE application_id = $1 ORDER BY payment_order_id`, applicationID)
	if err != nil {
		return nil, fmt.Errorf("load invoice application orders: %w", err)
	}
	defer rows.Close()
	application.OrderIDs = make([]int64, 0, 2)
	for rows.Next() {
		var orderID int64
		if err := rows.Scan(&orderID); err != nil {
			return nil, err
		}
		application.OrderIDs = append(application.OrderIDs, orderID)
	}
	return application, rows.Err()
}

func (s *InvoiceApplicationService) loadApplicationByID(ctx context.Context, applicationID int64) (*InvoiceApplication, error) {
	var userID int64
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM invoice_applications WHERE id = $1`, applicationID).Scan(&userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, infraerrors.NotFound("INVOICE_NOT_FOUND", "invoice application not found")
		}
		return nil, fmt.Errorf("load invoice application owner: %w", err)
	}
	return s.loadApplication(ctx, userID, applicationID)
}

type invoiceScanner interface {
	Scan(...any) error
}

func scanInvoiceApplication(row invoiceScanner) (*InvoiceApplication, error) {
	var application InvoiceApplication
	var remoteID, errorCode, errorMessage sql.NullString
	var remoteData []byte
	var lastSubmit sql.NullTime
	if err := row.Scan(&application.ID, &application.ClientOrderNo, &remoteID, &application.Status,
		&application.InvoiceType, &application.Title, &application.Category, &application.Amount,
		&application.ChargedAmount, &remoteData, &errorCode, &errorMessage, &application.CreatedAt,
		&application.UpdatedAt, &lastSubmit); err != nil {
		return nil, err
	}
	application.RemoteOrderID = remoteID.String
	application.ErrorCode = errorCode.String
	application.ErrorMessage = errorMessage.String
	if len(remoteData) > 0 {
		application.RemoteData = append(json.RawMessage(nil), remoteData...)
	}
	if lastSubmit.Valid {
		application.LastSubmitAt = &lastSubmit.Time
	}
	return &application, nil
}

func (s *InvoiceApplicationService) updateRemoteData(ctx context.Context, applicationID int64, data json.RawMessage) error {
	var remote struct {
		OrderID       string `json:"orderId"`
		Status        string `json:"status"`
		ChargedAmount string `json:"chargedAmount"`
	}
	if err := json.Unmarshal(data, &remote); err != nil {
		return fmt.Errorf("decode remote invoice status: %w", err)
	}
	status := "processing"
	if remote.Status == "issued" {
		status = "issued"
	} else if remote.Status == "failed" {
		status = "failed"
	}
	remoteID := strings.TrimSpace(remote.OrderID)
	if !validInvoiceRemoteID(remoteID) {
		remoteID = ""
	}
	chargedAmount := ""
	if value, err := parseInvoiceAmount(remote.ChargedAmount); err == nil {
		chargedAmount = value.StringFixed(2)
	}
	sanitized := sanitizeInvoiceData(data)
	_, err := s.db.ExecContext(ctx, `
		UPDATE invoice_applications
		SET remote_order_id = COALESCE(NULLIF($2, ''), remote_order_id), status = $3,
		    charged_amount = CASE WHEN $4::text = '' THEN charged_amount ELSE $4::numeric END,
		    remote_data = COALESCE(remote_data, '{}'::jsonb) || $5::jsonb,
		    error_code = '', error_message = '', updated_at = NOW()
		WHERE id = $1`, applicationID, remoteID, status, chargedAmount, string(sanitized))
	return err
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

func (s *InvoiceApplicationService) rejectApplication(ctx context.Context, applicationID int64, apiErr *invoice.APIError) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin rejected invoice update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE invoice_applications SET status = 'rejected', error_code = $2, error_message = $3, updated_at = NOW()
		WHERE id = $1`, applicationID, apiErr.Code, apiErr.Message); err != nil {
		return fmt.Errorf("save rejected invoice application: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invoice_application_orders SET reserved = FALSE WHERE application_id = $1`, applicationID); err != nil {
		return fmt.Errorf("release rejected invoice payment orders: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit rejected invoice update: %w", err)
	}
	return nil
}

func (s *InvoiceApplicationService) requireConfigured() error {
	if err := s.requireDatabase(); err != nil {
		return err
	}
	if s.client == nil || !s.client.Configured() {
		return infraerrors.ServiceUnavailable("INVOICE_API_NOT_CONFIGURED", "invoice service is not configured")
	}
	return nil
}

func (s *InvoiceApplicationService) requireDatabase() error {
	if s == nil || s.db == nil {
		return infraerrors.ServiceUnavailable("INVOICE_SERVICE_UNAVAILABLE", "invoice service is unavailable")
	}
	return nil
}

func (s *InvoiceApplicationService) callJSON(ctx context.Context, method, target string, body []byte) (json.RawMessage, error) {
	data, err := s.client.CallJSON(ctx, method, target, body)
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
	case 400:
		return infraerrors.BadRequest(apiErr.Code, message)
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
	amount, err := decimal.NewFromString(strings.TrimSpace(value))
	if err != nil || amount.IsNegative() || amount.GreaterThan(decimal.RequireFromString("9999999999.99")) {
		return decimal.Zero, errors.New("invalid invoice amount")
	}
	return amount.Round(2), nil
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

func (s *InvoiceApplicationService) loadApplicationRequestBody(ctx context.Context, applicationID int64) ([]byte, error) {
	var body string
	if err := s.db.QueryRowContext(ctx, `SELECT request_body FROM invoice_applications WHERE id = $1`, applicationID).Scan(&body); err != nil {
		return nil, fmt.Errorf("load invoice retry payload: %w", err)
	}
	return []byte(body), nil
}
