package loftbox

import (
	"context"
	"net/url"
)

// nullable 는 빈 문자열을 JSON null 로, 값이 있으면 그 값을 보내는 헬퍼.
// TS SDK 가 `params.x ?? null` 로 명시적 null 을 바디에 넣는 동작을 미러한다.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullableInt 는 0 을 null 로 보내는 헬퍼.
func nullableInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

// nullableMap 은 nil 맵을 null 로 보내는 헬퍼.
func nullableMap(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

// orEmptySlice 는 nil 슬라이스를 빈 배열로 보내는 헬퍼([] 직렬화 미러).
func orEmptyStrSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orEmptyMapSlice(s []map[string]any) []map[string]any {
	if s == nil {
		return []map[string]any{}
	}
	return s
}

// ---------- auth ----------

// AuthResource 는 자가 가입 엔드포인트.
type AuthResource struct{ c *Client }

// Signup 은 조직 가입을 시작한다(검증 토큰 발송).
// slug 가 비면 null 로 전송된다.
func (r *AuthResource) Signup(ctx context.Context, email, organizationName, slug string) (map[string]any, error) {
	var out map[string]any
	err := r.c.request(ctx, "POST", "/v1/auth/signup", &requestOptions{
		json: map[string]any{
			"email":             email,
			"organization_name": organizationName,
			"slug":              nullable(slug),
		},
	}, &out)
	return out, err
}

// VerifySignup 은 발송된 검증 토큰으로 가입을 완료한다.
func (r *AuthResource) VerifySignup(ctx context.Context, email, verificationToken string) (map[string]any, error) {
	var out map[string]any
	err := r.c.request(ctx, "POST", "/v1/auth/signup/verify", &requestOptions{
		json: map[string]any{
			"email":              email,
			"verification_token": verificationToken,
		},
	}, &out)
	return out, err
}

// ---------- agents ----------

// AgentsResource 는 에이전트 정체성 리소스.
type AgentsResource struct{ c *Client }

// Create 는 에이전트를 생성한다.
func (r *AgentsResource) Create(ctx context.Context, params AgentCreateParams) (*Agent, error) {
	var out Agent
	err := r.c.request(ctx, "POST", "/v1/agents", &requestOptions{
		json: map[string]any{
			"name":        params.Name,
			"slug":        params.Slug,
			"description": nullable(params.Description),
			"purpose":     nullable(params.Purpose),
			"external_id": nullable(params.ExternalID),
			"owner_label": nullable(params.OwnerLabel),
			"metadata":    nullableMap(params.Metadata),
		},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Get 은 ID 로 에이전트를 조회한다.
func (r *AgentsResource) Get(ctx context.Context, agentID string) (*Agent, error) {
	var out Agent
	err := r.c.request(ctx, "GET", "/v1/agents/"+url.PathEscape(agentID), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// List 는 에이전트 목록을 페이지네이션으로 조회한다.
func (r *AgentsResource) List(ctx context.Context, params ListParams) (*Page[Agent], error) {
	q := url.Values{}
	setQueryInt(q, "limit", params.Limit)
	setQueryStr(q, "cursor", params.Cursor)
	return decodePage[Agent](r.c, ctx, "GET", "/v1/agents", &requestOptions{query: q})
}

// ---------- mailboxes ----------

// MailboxesResource 는 메일박스 리소스.
type MailboxesResource struct{ c *Client }

// Create 는 에이전트에 메일박스를 생성한다.
func (r *MailboxesResource) Create(ctx context.Context, agentID string, params MailboxCreateParams) (*Mailbox, error) {
	var out Mailbox
	err := r.c.request(ctx, "POST", "/v1/agents/"+url.PathEscape(agentID)+"/mailboxes", &requestOptions{
		json: map[string]any{
			"local_part":     params.LocalPart,
			"domain_id":      nullable(params.DomainID),
			"display_name":   nullable(params.DisplayName),
			"webhook_url":    nullable(params.WebhookURL),
			"retention_days": nullableInt(params.RetentionDays),
		},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListByAgent 는 에이전트의 메일박스 목록을 조회한다.
func (r *MailboxesResource) ListByAgent(ctx context.Context, agentID string) (*Page[Mailbox], error) {
	return decodePage[Mailbox](r.c, ctx, "GET", "/v1/agents/"+url.PathEscape(agentID)+"/mailboxes", nil)
}

// ListInbox 는 메일박스 수신함을 페이지네이션으로 조회한다.
func (r *MailboxesResource) ListInbox(ctx context.Context, mailboxID string, params ListParams) (*Page[Message], error) {
	q := url.Values{}
	setQueryInt(q, "limit", params.Limit)
	setQueryStr(q, "cursor", params.Cursor)
	return decodePage[Message](r.c, ctx, "GET", "/v1/mailboxes/"+url.PathEscape(mailboxID)+"/inbox", &requestOptions{query: q})
}

// AckInbox 는 수신 메시지를 확인 처리한다.
func (r *MailboxesResource) AckInbox(ctx context.Context, mailboxID string, messageIDs []string) error {
	return r.c.request(ctx, "POST", "/v1/mailboxes/"+url.PathEscape(mailboxID)+"/inbox/ack", &requestOptions{
		json: map[string]any{"message_ids": orEmptyStrSlice(messageIDs)},
	}, nil)
}

// ---------- messages ----------

// MessagesResource 는 메시지 리소스.
type MessagesResource struct{ c *Client }

// Send 는 메시지를 발송한다. IdempotencyKey 가 있으면 Idempotency-Key 헤더로 전송된다.
func (r *MessagesResource) Send(ctx context.Context, params SendMessageParams) (*Message, error) {
	var headers map[string]string
	if params.IdempotencyKey != "" {
		headers = map[string]string{"Idempotency-Key": params.IdempotencyKey}
	}
	var out Message
	err := r.c.request(ctx, "POST", "/v1/messages", &requestOptions{
		json: map[string]any{
			"mailbox_id":    params.MailboxID,
			"to":            orEmptyStrSlice(params.To),
			"subject":       params.Subject,
			"body_text":     nullable(params.BodyText),
			"body_html":     nullable(params.BodyHTML),
			"body_markdown": nullable(params.BodyMarkdown),
			"cc":            orEmptyStrSlice(params.CC),
			"in_reply_to":   nullable(params.InReplyTo),
			"references":    orEmptyStrSlice(params.References),
			"metadata":      nullableMap(params.Metadata),
			"attachments":   orEmptyMapSlice(params.Attachments),
			"send_at":       nullable(params.SendAt),
		},
		headers: headers,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Get 은 ID 로 메시지를 조회한다.
func (r *MessagesResource) Get(ctx context.Context, messageID string) (*Message, error) {
	var out Message
	err := r.c.request(ctx, "GET", "/v1/messages/"+url.PathEscape(messageID), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// List 는 메시지 목록을 필터/페이지네이션으로 조회한다.
func (r *MessagesResource) List(ctx context.Context, params ListMessagesParams) (*Page[Message], error) {
	q := url.Values{}
	setQueryStr(q, "mailbox_id", params.MailboxID)
	setQueryStr(q, "direction", params.Direction)
	setQueryStr(q, "status", params.Status)
	setQueryStr(q, "label", params.Label)
	setQueryStr(q, "q", params.Q)
	setQueryInt(q, "limit", params.Limit)
	setQueryStr(q, "cursor", params.Cursor)
	return decodePage[Message](r.c, ctx, "GET", "/v1/messages", &requestOptions{query: q})
}

// AddLabels 는 메시지에 라벨을 추가한다.
func (r *MessagesResource) AddLabels(ctx context.Context, messageID string, labels []string) (*Message, error) {
	var out Message
	err := r.c.request(ctx, "POST", "/v1/messages/"+url.PathEscape(messageID)+"/labels", &requestOptions{
		json: map[string]any{"labels": orEmptyStrSlice(labels)},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// RemoveLabel 은 메시지에서 라벨 하나를 제거한다.
func (r *MessagesResource) RemoveLabel(ctx context.Context, messageID, label string) (*Message, error) {
	var out Message
	err := r.c.request(ctx, "DELETE", "/v1/messages/"+url.PathEscape(messageID)+"/labels/"+url.PathEscape(label), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Approve 는 승인 대기 메시지를 승인한다.
func (r *MessagesResource) Approve(ctx context.Context, messageID, reason string) (*Message, error) {
	var out Message
	err := r.c.request(ctx, "POST", "/v1/messages/"+url.PathEscape(messageID)+"/approve", &requestOptions{
		json: map[string]any{"reason": reason},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Reject 는 승인 대기 메시지를 거부한다.
func (r *MessagesResource) Reject(ctx context.Context, messageID, reason string) (*Message, error) {
	var out Message
	err := r.c.request(ctx, "POST", "/v1/messages/"+url.PathEscape(messageID)+"/reject", &requestOptions{
		json: map[string]any{"reason": reason},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------- threads ----------

// ThreadsResource 는 스레드 리소스.
type ThreadsResource struct{ c *Client }

// List 는 스레드 목록을 필터/페이지네이션으로 조회한다.
func (r *ThreadsResource) List(ctx context.Context, params ThreadListParams) (*Page[Thread], error) {
	q := url.Values{}
	setQueryStr(q, "mailbox_id", params.MailboxID)
	setQueryStr(q, "q", params.Q)
	setQueryInt(q, "limit", params.Limit)
	setQueryStr(q, "cursor", params.Cursor)
	return decodePage[Thread](r.c, ctx, "GET", "/v1/threads", &requestOptions{query: q})
}

// ListMessages 는 스레드의 메시지 목록을 조회한다.
func (r *ThreadsResource) ListMessages(ctx context.Context, threadID string) (*Page[Message], error) {
	return decodePage[Message](r.c, ctx, "GET", "/v1/threads/"+url.PathEscape(threadID)+"/messages", nil)
}

// ---------- webhooks ----------

// WebhooksResource 는 웹훅 리소스.
type WebhooksResource struct{ c *Client }

// Create 는 에이전트에 웹훅을 등록한다. 응답의 Secret 은 1회만 반환된다.
func (r *WebhooksResource) Create(ctx context.Context, agentID, webhookURL string, eventTypes []string) (*Webhook, error) {
	var out Webhook
	err := r.c.request(ctx, "POST", "/v1/agents/"+url.PathEscape(agentID)+"/webhooks", &requestOptions{
		json: map[string]any{"url": webhookURL, "event_types": orEmptyStrSlice(eventTypes)},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------- domains ----------

// DomainsResource 는 도메인 리소스.
type DomainsResource struct{ c *Client }

// Create 는 발송 도메인을 등록한다.
func (r *DomainsResource) Create(ctx context.Context, domain string) (*Domain, error) {
	var out Domain
	err := r.c.request(ctx, "POST", "/v1/domains", &requestOptions{
		json: map[string]any{"domain": domain},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// List 는 도메인 목록을 조회한다.
func (r *DomainsResource) List(ctx context.Context) (*Page[Domain], error) {
	return decodePage[Domain](r.c, ctx, "GET", "/v1/domains", nil)
}

// Status 는 도메인 검증 상태를 조회한다.
func (r *DomainsResource) Status(ctx context.Context, domainID string) (*DomainStatus, error) {
	var out DomainStatus
	err := r.c.request(ctx, "GET", "/v1/domains/"+url.PathEscape(domainID)+"/status", nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ---------- suppressions ----------

// SuppressionsResource 는 발송 억제 리소스.
type SuppressionsResource struct{ c *Client }

// List 는 억제 목록을 조회한다.
func (r *SuppressionsResource) List(ctx context.Context, params SuppressionListParams) (*Page[Suppression], error) {
	q := url.Values{}
	setQueryInt(q, "limit", params.Limit)
	setQueryStr(q, "before", params.Before)
	return decodePage[Suppression](r.c, ctx, "GET", "/v1/suppressions", &requestOptions{query: q})
}

// Create 는 주소를 억제 목록에 추가한다.
func (r *SuppressionsResource) Create(ctx context.Context, address string) (*Suppression, error) {
	var out Suppression
	err := r.c.request(ctx, "POST", "/v1/suppressions", &requestOptions{
		json: map[string]any{"address": address},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Remove 는 억제 항목을 제거한다.
func (r *SuppressionsResource) Remove(ctx context.Context, suppressionID string) error {
	return r.c.request(ctx, "DELETE", "/v1/suppressions/"+url.PathEscape(suppressionID), nil, nil)
}

// ---------- inbound rules (#370) ----------

// InboundRulesResource 는 #370 인바운드 발신자 allow/block 리스트 — 수신 통제.
type InboundRulesResource struct{ c *Client }

// List 는 인바운드 규칙 목록을 조회한다.
func (r *InboundRulesResource) List(ctx context.Context, params InboundRuleListParams) (*Page[InboundSenderRule], error) {
	q := url.Values{}
	setQueryStr(q, "mailbox_id", params.MailboxID)
	setQueryInt(q, "limit", params.Limit)
	setQueryStr(q, "before", params.Before)
	return decodePage[InboundSenderRule](r.c, ctx, "GET", "/v1/inbound-rules", &requestOptions{query: q})
}

// Create 는 규칙을 생성한다. RuleType=allow|block, PatternType=address|domain.
// MailboxID 미지정 = org 전체. block 매치 또는 allow 리스트 미매치 발신자는 수신 거부.
func (r *InboundRulesResource) Create(ctx context.Context, params InboundRuleCreateParams) (*InboundSenderRule, error) {
	var out InboundSenderRule
	err := r.c.request(ctx, "POST", "/v1/inbound-rules", &requestOptions{
		json: map[string]any{
			"rule_type":    params.RuleType,
			"pattern_type": params.PatternType,
			"pattern":      params.Pattern,
			"mailbox_id":   nullable(params.MailboxID),
		},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Remove 는 인바운드 규칙을 제거한다.
func (r *InboundRulesResource) Remove(ctx context.Context, ruleID string) error {
	return r.c.request(ctx, "DELETE", "/v1/inbound-rules/"+url.PathEscape(ruleID), nil, nil)
}

// ---------- attachments ----------

// AttachmentsResource 는 첨부 리소스.
type AttachmentsResource struct{ c *Client }

// ListForMessage 는 메시지의 첨부 목록을 조회한다.
func (r *AttachmentsResource) ListForMessage(ctx context.Context, messageID string) (*Page[Attachment], error) {
	return decodePage[Attachment](r.c, ctx, "GET", "/v1/messages/"+url.PathEscape(messageID)+"/attachments", nil)
}

// PresignedURL 은 첨부 다운로드용 presigned URL 을 조회한다.
func (r *AttachmentsResource) PresignedURL(ctx context.Context, attachmentID string) (map[string]any, error) {
	var out map[string]any
	err := r.c.request(ctx, "GET", "/v1/attachments/"+url.PathEscape(attachmentID)+"/url", nil, &out)
	return out, err
}
