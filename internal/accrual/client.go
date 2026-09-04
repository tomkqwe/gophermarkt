package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNoContent reports that the accrual system has no data for an order yet.
var ErrNoContent = errors.New("accrual order not found")

// ExternalStatus is a status returned by the accrual system.
type ExternalStatus string

const (
	// ExternalStatusRegistered means the accrual system knows the order but has not started calculation.
	ExternalStatusRegistered ExternalStatus = "REGISTERED"
	// ExternalStatusInvalid means the order is rejected by the accrual system.
	ExternalStatusInvalid ExternalStatus = "INVALID"
	// ExternalStatusProcessing means accrual calculation is still running.
	ExternalStatusProcessing ExternalStatus = "PROCESSING"
	// ExternalStatusProcessed means accrual calculation has completed.
	ExternalStatusProcessed ExternalStatus = "PROCESSED"
)

// OrderInfo contains an accrual response for one order.
type OrderInfo struct {
	Order   string
	Status  ExternalStatus
	Accrual *float64
}

// RateLimitError reports a 429 response from the accrual system.
type RateLimitError struct {
	RetryAfter time.Duration
}

// Error implements the error interface.
func (e *RateLimitError) Error() string {
	return fmt.Sprintf("accrual rate limited for %s", e.RetryAfter)
}

// Client calls the external accrual HTTP API.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates an accrual HTTP client.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return &Client{baseURL: baseURL, httpClient: httpClient}
}

// GetOrder requests accrual calculation data for an order number.
func (c *Client) GetOrder(ctx context.Context, number string) (OrderInfo, error) {
	if c.baseURL == "" {
		return OrderInfo{}, errors.New("accrual base url is empty")
	}

	endpoint := c.baseURL + "/api/orders/" + url.PathEscape(number)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return OrderInfo{}, fmt.Errorf("create accrual request: %w", err)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return OrderInfo{}, fmt.Errorf("call accrual system: %w", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()

	switch response.StatusCode {
	case http.StatusOK:
		var payload orderResponse
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			return OrderInfo{}, fmt.Errorf("decode accrual response: %w", err)
		}
		return OrderInfo(payload), nil
	case http.StatusNoContent:
		return OrderInfo{}, ErrNoContent
	case http.StatusTooManyRequests:
		return OrderInfo{}, &RateLimitError{RetryAfter: parseRetryAfter(response.Header.Get("Retry-After"))}
	default:
		return OrderInfo{}, fmt.Errorf("unexpected accrual status: %d", response.StatusCode)
	}
}

type orderResponse struct {
	Order   string         `json:"order"`
	Status  ExternalStatus `json:"status"`
	Accrual *float64       `json:"accrual,omitempty"`
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Second
	}

	seconds, err := strconv.Atoi(value)
	if err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}

	when, err := http.ParseTime(value)
	if err != nil {
		return time.Second
	}
	duration := time.Until(when)
	if duration <= 0 {
		return time.Second
	}
	return duration
}
