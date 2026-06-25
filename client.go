// Package loftbox 는 LoftBox(AI 에이전트용 이메일 인프라) API 의 Go 클라이언트다.
// 표준 라이브러리(net/http)만 사용하며 외부 의존성이 없다.
package loftbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.loftbox.net"
	defaultTimeout = 30 * time.Second
	userAgent      = "loftbox-go/0.1.0"
)

// Client 는 LoftBox API 클라이언트.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client

	Auth         *AuthResource
	Agents       *AgentsResource
	Mailboxes    *MailboxesResource
	Messages     *MessagesResource
	Threads      *ThreadsResource
	Webhooks     *WebhooksResource
	Domains      *DomainsResource
	Suppressions *SuppressionsResource
	InboundRules *InboundRulesResource
	Attachments  *AttachmentsResource
}

// Option 은 New 의 동작을 변경하는 함수형 옵션.
type Option func(*Client)

// WithBaseURL 은 API base URL 을 변경한다(기본 https://api.loftbox.net).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(baseURL, "/")
	}
}

// WithTimeout 은 요청 타임아웃을 변경한다(기본 30s).
// 커스텀 *http.Client 를 주입한 경우엔 무시된다(그 클라이언트의 타임아웃을 따른다).
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if c.httpClient != nil {
			c.httpClient.Timeout = d
		}
	}
}

// WithHTTPClient 는 커스텀 *http.Client 를 주입한다(프록시/테스트용).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		c.httpClient = hc
	}
}

// New 는 API 키와 옵션으로 클라이언트를 생성한다. apiKey 는 필수다.
func New(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		return nil, errors.New("loftbox: apiKey 는 필수입니다")
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: defaultTimeout}
	}

	c.Auth = &AuthResource{c}
	c.Agents = &AgentsResource{c}
	c.Mailboxes = &MailboxesResource{c}
	c.Messages = &MessagesResource{c}
	c.Threads = &ThreadsResource{c}
	c.Webhooks = &WebhooksResource{c}
	c.Domains = &DomainsResource{c}
	c.Suppressions = &SuppressionsResource{c}
	c.InboundRules = &InboundRulesResource{c}
	c.Attachments = &AttachmentsResource{c}
	return c, nil
}

// requestOptions 는 단일 요청의 바디/쿼리/헤더.
type requestOptions struct {
	json    any
	query   url.Values
	headers map[string]string
}

// request 는 HTTP 요청을 수행하고 응답 바디를 out 으로 언마샬한다.
// out 이 nil 이면 바디를 버린다. 에러는 errorForStatus 로 매핑된다.
func (c *Client) request(ctx context.Context, method, path string, opts *requestOptions, out any) error {
	u := c.baseURL + path
	if opts != nil && len(opts.query) > 0 {
		u += "?" + opts.query.Encode()
	}

	var bodyReader io.Reader
	var hasBody bool
	if opts != nil && opts.json != nil {
		raw, err := json.Marshal(opts.json)
		if err != nil {
			return &LoftBoxError{Message: fmt.Sprintf("요청 직렬화 실패: %v", err)}
		}
		bodyReader = bytes.NewReader(raw)
		hasBody = true
	}

	req, err := http.NewRequestWithContext(ctx, method, u, bodyReader)
	if err != nil {
		return &LoftBoxError{Message: fmt.Sprintf("요청 생성 실패: %v", err)}
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
	if opts != nil {
		for k, v := range opts.headers {
			req.Header.Set(k, v)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &LoftBoxError{Message: fmt.Sprintf("요청 실패: %v", err)}
	}
	defer resp.Body.Close()

	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return &LoftBoxError{Message: fmt.Sprintf("요청 실패: %v", err)}
	}

	requestId := resp.Header.Get("x-request-id")

	// 바디를 JSON 으로 파싱 시도. 실패하면 raw string 으로 둔다.
	var body any
	if len(text) > 0 {
		if err := json.Unmarshal(text, &body); err != nil {
			body = string(text)
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.buildError(resp, body, text, requestId)
	}

	if out != nil && len(text) > 0 {
		if err := json.Unmarshal(text, out); err != nil {
			return &LoftBoxError{
				Message:    fmt.Sprintf("응답 파싱 실패: %v", err),
				StatusCode: resp.StatusCode,
				Body:       body,
				RequestId:  requestId,
			}
		}
	}
	return nil
}

// buildError 는 에러 응답을 TS SDK 와 동일한 규칙으로 파싱한다.
// `{"error":{message,retry_after}}` 우선 + Retry-After 헤더.
func (c *Client) buildError(resp *http.Response, body any, text []byte, requestId string) error {
	message := fmt.Sprintf("HTTP %d", resp.StatusCode)
	var retryAfterSecs *int

	if m, ok := body.(map[string]any); ok {
		if errVal, ok := m["error"]; ok {
			switch ev := errVal.(type) {
			case map[string]any:
				if msg, ok := ev["message"].(string); ok {
					message = msg
				}
				if ra, ok := ev["retry_after"].(float64); ok {
					v := int(ra)
					retryAfterSecs = &v
				}
			case string:
				message = ev
			}
		} else if msg, ok := m["message"].(string); ok {
			message = msg
		} else if detail, ok := m["detail"].(string); ok {
			message = detail
		}
	} else if s, ok := body.(string); ok && s != "" {
		message = s
	}

	if headerRa := resp.Header.Get("Retry-After"); headerRa != "" {
		if v, err := strconv.Atoi(headerRa); err == nil {
			retryAfterSecs = &v
		}
	}

	return errorForStatus(resp.StatusCode, message, body, requestId, retryAfterSecs)
}

// decodePage 는 목록 응답을 Page[T] 로 정규화한다.
// 서버가 배열을 직접 반환하면 next_cursor=nil 인 페이지로 감싼다(TS page() 미러).
func decodePage[T any](c *Client, ctx context.Context, method, path string, opts *requestOptions) (*Page[T], error) {
	var raw json.RawMessage
	if err := c.request(ctx, method, path, opts, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return &Page[T]{Data: []T{}}, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var arr []T
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, &LoftBoxError{Message: fmt.Sprintf("응답 파싱 실패: %v", err)}
		}
		return &Page[T]{Data: arr}, nil
	}
	var p Page[T]
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, &LoftBoxError{Message: fmt.Sprintf("응답 파싱 실패: %v", err)}
	}
	if p.Data == nil {
		p.Data = []T{}
	}
	return &p, nil
}

// setQueryStr/setQueryInt 는 비어있지 않은 값만 쿼리에 추가한다(TS 의 undefined 스킵 미러).
func setQueryStr(q url.Values, key, val string) {
	if val != "" {
		q.Set(key, val)
	}
}

func setQueryInt(q url.Values, key string, val int) {
	if val != 0 {
		q.Set(key, strconv.Itoa(val))
	}
}
