package loftbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestClient 는 httptest 서버를 가리키는 클라이언트를 만든다.
func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := New("lb_test_key", WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c, srv
}

func TestNewRequiresAPIKey(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatal("빈 apiKey 면 에러여야 함")
	}
}

func TestSendMessageBodyAndHeaders(t *testing.T) {
	var gotBody map[string]any
	var authHeader, uaHeader, acceptHeader, ctHeader, idemHeader, method, path string

	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		authHeader = r.Header.Get("Authorization")
		uaHeader = r.Header.Get("User-Agent")
		acceptHeader = r.Header.Get("Accept")
		ctHeader = r.Header.Get("Content-Type")
		idemHeader = r.Header.Get("Idempotency-Key")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","status":"queued","direction":"outbound"}`))
	})
	defer srv.Close()

	msg, err := c.Messages.Send(context.Background(), SendMessageParams{
		MailboxID:      "mb_1",
		To:             []string{"a@example.com"},
		Subject:        "hi",
		BodyText:       "hello",
		CC:             []string{"c@example.com"},
		IdempotencyKey: "key-42",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if msg.ID != "msg_1" || msg.Status != "queued" {
		t.Fatalf("응답 파싱 불일치: %+v", msg)
	}
	if method != "POST" || path != "/v1/messages" {
		t.Fatalf("method/path 불일치: %s %s", method, path)
	}
	if authHeader != "Bearer lb_test_key" {
		t.Fatalf("Authorization 불일치: %q", authHeader)
	}
	if uaHeader != "loftbox-go/0.1.0" {
		t.Fatalf("User-Agent 불일치: %q", uaHeader)
	}
	if acceptHeader != "application/json" {
		t.Fatalf("Accept 불일치: %q", acceptHeader)
	}
	if ctHeader != "application/json" {
		t.Fatalf("Content-Type 불일치: %q", ctHeader)
	}
	if idemHeader != "key-42" {
		t.Fatalf("Idempotency-Key 불일치: %q", idemHeader)
	}
	if gotBody["mailbox_id"] != "mb_1" || gotBody["subject"] != "hi" || gotBody["body_text"] != "hello" {
		t.Fatalf("바디 불일치: %+v", gotBody)
	}
	// 미지정 nullable 은 null 로 전송되어야 한다.
	if v, ok := gotBody["body_html"]; !ok || v != nil {
		t.Fatalf("body_html 은 null 이어야 함: %v", gotBody["body_html"])
	}
	// to/cc 는 배열.
	to, ok := gotBody["to"].([]any)
	if !ok || len(to) != 1 || to[0] != "a@example.com" {
		t.Fatalf("to 불일치: %v", gotBody["to"])
	}
}

func TestListPagination(t *testing.T) {
	calls := 0
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "" {
			if r.URL.Query().Get("limit") != "2" {
				t.Errorf("limit 쿼리 누락: %q", r.URL.Query().Get("limit"))
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"m1"},{"id":"m2"}],"next_cursor":"c2"}`))
		} else {
			if r.URL.Query().Get("cursor") != "c2" {
				t.Errorf("cursor 전달 안 됨: %q", r.URL.Query().Get("cursor"))
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"m3"}],"next_cursor":null}`))
		}
	})
	defer srv.Close()

	p1, err := c.Messages.List(context.Background(), ListMessagesParams{MailboxID: "mb_1", Limit: 2})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(p1.Data) != 2 || p1.NextCursor == nil || *p1.NextCursor != "c2" {
		t.Fatalf("1페이지 불일치: %+v", p1)
	}
	p2, err := c.Messages.List(context.Background(), ListMessagesParams{MailboxID: "mb_1", Limit: 2, Cursor: *p1.NextCursor})
	if err != nil {
		t.Fatalf("List 2: %v", err)
	}
	if len(p2.Data) != 1 || p2.Data[0].ID != "m3" || p2.NextCursor != nil {
		t.Fatalf("2페이지 불일치: %+v", p2)
	}
	if calls != 2 {
		t.Fatalf("호출 횟수 불일치: %d", calls)
	}
}

func TestListPaginationBareArray(t *testing.T) {
	// 서버가 배열을 직접 반환하면 next_cursor=nil 페이지로 감싸야 한다(TS page() 미러).
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"a1","name":"A"}]`))
	})
	defer srv.Close()

	p, err := c.Agents.List(context.Background(), ListParams{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(p.Data) != 1 || p.Data[0].ID != "a1" || p.NextCursor != nil {
		t.Fatalf("bare array 처리 불일치: %+v", p)
	}
}

func TestInboundRulesCreateListRemove(t *testing.T) {
	var createBody map[string]any
	var listMailbox, deletePath string
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/v1/inbound-rules":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &createBody)
			_, _ = w.Write([]byte(`{"id":"rule_1","rule_type":"block","pattern_type":"domain","pattern":"evil.com"}`))
		case r.Method == "GET" && r.URL.Path == "/v1/inbound-rules":
			listMailbox = r.URL.Query().Get("mailbox_id")
			_, _ = w.Write([]byte(`{"data":[{"id":"rule_1","rule_type":"block","pattern_type":"domain","pattern":"evil.com","mailbox_id":"mb_9"}],"next_cursor":null}`))
		case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/v1/inbound-rules/"):
			deletePath = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("예상치 못한 요청: %s %s", r.Method, r.URL.Path)
		}
	})
	defer srv.Close()

	rule, err := c.InboundRules.Create(context.Background(), InboundRuleCreateParams{
		RuleType: "block", PatternType: "domain", Pattern: "evil.com",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if rule.ID != "rule_1" || rule.RuleType != "block" || rule.PatternType != "domain" {
		t.Fatalf("규칙 응답 불일치: %+v", rule)
	}
	if createBody["rule_type"] != "block" || createBody["pattern_type"] != "domain" || createBody["pattern"] != "evil.com" {
		t.Fatalf("create 바디 불일치: %+v", createBody)
	}
	// mailbox_id 미지정 → null.
	if v, ok := createBody["mailbox_id"]; !ok || v != nil {
		t.Fatalf("mailbox_id 는 null 이어야 함: %v", createBody["mailbox_id"])
	}

	page, err := c.InboundRules.List(context.Background(), InboundRuleListParams{MailboxID: "mb_9"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if listMailbox != "mb_9" {
		t.Fatalf("mailbox_id 쿼리 전달 안 됨: %q", listMailbox)
	}
	if len(page.Data) != 1 || page.Data[0].MailboxID == nil || *page.Data[0].MailboxID != "mb_9" {
		t.Fatalf("list 응답 불일치: %+v", page)
	}

	if err := c.InboundRules.Remove(context.Background(), "rule_1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if deletePath != "/v1/inbound-rules/rule_1" {
		t.Fatalf("delete path 불일치: %q", deletePath)
	}
}

func TestMessageInjectionScoreParsing(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"m1","injection_score":0.83,"injection_categories":["instruction_override","exfiltration"]},
			{"id":"m2"}
		],"next_cursor":null}`))
	})
	defer srv.Close()

	page, err := c.Mailboxes.ListInbox(context.Background(), "mb_1", ListParams{})
	if err != nil {
		t.Fatalf("ListInbox: %v", err)
	}
	if len(page.Data) != 2 {
		t.Fatalf("메시지 수 불일치: %d", len(page.Data))
	}
	m1 := page.Data[0]
	if m1.InjectionScore == nil || *m1.InjectionScore != 0.83 {
		t.Fatalf("injection_score 파싱 실패: %+v", m1.InjectionScore)
	}
	if len(m1.InjectionCategories) != 2 || m1.InjectionCategories[0] != "instruction_override" {
		t.Fatalf("injection_categories 파싱 실패: %+v", m1.InjectionCategories)
	}
	// 필드 없는 메시지는 nil 이어야 한다.
	if page.Data[1].InjectionScore != nil {
		t.Fatalf("미지정 injection_score 는 nil 이어야 함: %v", page.Data[1].InjectionScore)
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		status      int
		body        string
		retryHeader string
		check       func(t *testing.T, err error)
	}{
		{
			status: 401, body: `{"error":{"message":"invalid key"}}`,
			check: func(t *testing.T, err error) {
				var ae *AuthenticationError
				if !errors.As(err, &ae) {
					t.Fatalf("AuthenticationError 여야 함: %T", err)
				}
				if ae.Message != "invalid key" || ae.StatusCode != 401 {
					t.Fatalf("필드 불일치: %+v", ae)
				}
			},
		},
		{
			status: 404, body: `{"error":{"message":"not found"}}`,
			check: func(t *testing.T, err error) {
				var nf *NotFoundError
				if !errors.As(err, &nf) {
					t.Fatalf("NotFoundError 여야 함: %T", err)
				}
			},
		},
		{
			status: 422, body: `{"error":{"message":"bad field"}}`,
			check: func(t *testing.T, err error) {
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("ValidationError 여야 함: %T", err)
				}
				if ve.Message != "bad field" {
					t.Fatalf("메시지 불일치: %q", ve.Message)
				}
			},
		},
		{
			status: 429, body: `{"error":{"message":"slow down","retry_after":7}}`,
			check: func(t *testing.T, err error) {
				var re *RateLimitError
				if !errors.As(err, &re) {
					t.Fatalf("RateLimitError 여야 함: %T", err)
				}
				if re.RetryAfterSecs == nil || *re.RetryAfterSecs != 7 {
					t.Fatalf("retry_after 바디 파싱 실패: %v", re.RetryAfterSecs)
				}
			},
		},
		{
			status: 429, body: `{"error":{"message":"slow down"}}`, retryHeader: "12",
			check: func(t *testing.T, err error) {
				var re *RateLimitError
				if !errors.As(err, &re) {
					t.Fatalf("RateLimitError 여야 함: %T", err)
				}
				if re.RetryAfterSecs == nil || *re.RetryAfterSecs != 12 {
					t.Fatalf("Retry-After 헤더 파싱 실패: %v", re.RetryAfterSecs)
				}
			},
		},
	}

	for _, tc := range cases {
		c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if tc.retryHeader != "" {
				w.Header().Set("Retry-After", tc.retryHeader)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("x-request-id", "req_abc")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		_, err := c.Messages.Get(context.Background(), "m_x")
		if err == nil {
			srv.Close()
			t.Fatalf("status %d: 에러여야 함", tc.status)
		}
		tc.check(t, err)
		// 모든 에러는 *LoftBoxError 로도 분기 가능해야 한다(공통 필드 접근).
		var lb *LoftBoxError
		if !errors.As(err, &lb) {
			t.Fatalf("status %d: *LoftBoxError 로 분기 가능해야 함", tc.status)
		}
		if lb.RequestId != "req_abc" {
			t.Fatalf("status %d: request id 보존 실패: %q", tc.status, lb.RequestId)
		}
		srv.Close()
	}
}

func TestErrorPlainTextBody(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("internal boom"))
	})
	defer srv.Close()
	_, err := c.Messages.Get(context.Background(), "m_x")
	var lb *LoftBoxError
	if !errors.As(err, &lb) {
		t.Fatalf("LoftBoxError 여야 함: %T", err)
	}
	if lb.Message != "internal boom" || lb.StatusCode != 500 {
		t.Fatalf("plain text 에러 파싱 불일치: %+v", lb)
	}
}

func TestContextTimeout(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := c.Messages.Get(ctx, "m_x")
	if err == nil {
		t.Fatal("타임아웃 에러여야 함")
	}
	var lb *LoftBoxError
	if !errors.As(err, &lb) {
		t.Fatalf("LoftBoxError 여야 함: %T (%v)", err, err)
	}
}

func TestClientTimeoutOption(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	// WithTimeout 적용 확인을 위해 별도 클라이언트 생성.
	tc, err := New("k", WithBaseURL(srv.URL), WithTimeout(30*time.Millisecond))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := tc.Messages.Get(context.Background(), "m_x"); err == nil {
		t.Fatal("타임아웃 에러여야 함")
	}
}

func TestAckInboxBody(t *testing.T) {
	var body map[string]any
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/mailboxes/mb_1/inbox/ack" {
			t.Errorf("path 불일치: %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()
	if err := c.Mailboxes.AckInbox(context.Background(), "mb_1", []string{"a", "b"}); err != nil {
		t.Fatalf("AckInbox: %v", err)
	}
	ids, ok := body["message_ids"].([]any)
	if !ok || len(ids) != 2 {
		t.Fatalf("message_ids 불일치: %v", body["message_ids"])
	}
}

func TestSuppressionRemove(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" || r.URL.Path != "/v1/suppressions/sup_1" {
			t.Errorf("요청 불일치: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()
	if err := c.Suppressions.Remove(context.Background(), "sup_1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
}
