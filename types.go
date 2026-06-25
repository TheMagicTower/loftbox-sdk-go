package loftbox

// LoftBox SDK 타입.
//
// 응답 구조체는 서버가 필드를 추가해도 깨지지 않도록 Extra(extension) 맵을 둔다.
// JSON 필드명은 API wire(snake_case)를 그대로 따른다. nullable 필드는 포인터로,
// 직렬화 시 생략 가능한 필드는 omitempty 로 표현한다.

// Agent 는 에이전트 정체성 리소스.
type Agent struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug,omitempty"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	CreatedAt   *string `json:"created_at,omitempty"`
}

// Mailbox 는 에이전트가 발신/수신하는 메일박스.
type Mailbox struct {
	ID          string  `json:"id"`
	AgentID     string  `json:"agent_id,omitempty"`
	Address     string  `json:"address"`
	DisplayName *string `json:"display_name,omitempty"`
	Active      *bool   `json:"active,omitempty"`
	CreatedAt   *string `json:"created_at,omitempty"`
}

// Attachment 은 메시지 첨부.
type Attachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
}

// Message 는 발신/수신 이메일 메시지.
type Message struct {
	ID           string  `json:"id"`
	PublicID     *string `json:"public_id,omitempty"`
	MailboxID    string  `json:"mailbox_id,omitempty"`
	ThreadID     *string `json:"thread_id,omitempty"`
	Direction    string  `json:"direction,omitempty"`
	Status       string  `json:"status,omitempty"`
	Subject      *string `json:"subject,omitempty"`
	BodyText     *string `json:"body_text,omitempty"`
	BodyHTML     *string `json:"body_html,omitempty"`
	BodyMarkdown *string `json:"body_markdown,omitempty"`
	// ExtractedText 는 #229 인용 제거된 수신 답장 본문.
	ExtractedText *string `json:"extracted_text,omitempty"`
	// InjectionScore 는 #369 인바운드 프롬프트-인젝션 휴리스틱 점수(0~1, 높을수록 의심).
	// 신호 전용 — 차단 아님.
	InjectionScore *float64 `json:"injection_score,omitempty"`
	// InjectionCategories 는 #369 발화한 인젝션 카테고리(instruction_override 등).
	InjectionCategories []string `json:"injection_categories,omitempty"`
	// Labels 는 #236 라벨.
	Labels []string `json:"labels,omitempty"`
	// ScheduledAt 은 #241 예약발송 시각(RFC3339).
	ScheduledAt *string `json:"scheduled_at,omitempty"`
	SentAt      *string `json:"sent_at,omitempty"`
	ReceivedAt  *string `json:"received_at,omitempty"`
	CreatedAt   *string `json:"created_at,omitempty"`
}

// Thread 는 메시지 스레드.
type Thread struct {
	ID            string  `json:"id"`
	MailboxID     string  `json:"mailbox_id,omitempty"`
	Subject       *string `json:"subject,omitempty"`
	LastMessageAt *string `json:"last_message_at,omitempty"`
}

// Webhook 은 이벤트 웹훅.
type Webhook struct {
	ID         string   `json:"id"`
	URL        string   `json:"url"`
	EventTypes []string `json:"event_types,omitempty"`
	// Secret 은 생성 응답에서 1회만 반환되는 서명 시크릿 — 즉시 저장, 로그 금지.
	Secret *string `json:"secret,omitempty"`
}

// Domain 은 발송 도메인.
type Domain struct {
	ID     string `json:"id"`
	Domain string `json:"domain,omitempty"`
	Status string `json:"status,omitempty"`
}

// DomainStatus 는 도메인 검증 상태. 동적 필드는 any 로 보존.
type DomainStatus struct {
	Domain      string `json:"domain,omitempty"`
	Status      string `json:"status,omitempty"`
	Inbound     any    `json:"inbound,omitempty"`
	Outbound    any    `json:"outbound,omitempty"`
	NextActions any    `json:"next_actions,omitempty"`
}

// Suppression 은 발송 억제(suppression) 항목.
type Suppression struct {
	ID        string  `json:"id"`
	Address   string  `json:"address"`
	Reason    *string `json:"reason,omitempty"`
	CreatedAt *string `json:"created_at,omitempty"`
}

// InboundSenderRule 은 #370 인바운드 발신자 allow/block 규칙.
type InboundSenderRule struct {
	ID string `json:"id"`
	// MailboxID 가 nil = org 전체 메일박스. 값이 있으면 그 메일박스에만 적용.
	MailboxID *string `json:"mailbox_id,omitempty"`
	// RuleType 은 "allow" 또는 "block".
	RuleType string `json:"rule_type,omitempty"`
	// PatternType 은 "address"(정확 주소) 또는 "domain".
	PatternType string  `json:"pattern_type,omitempty"`
	Pattern     string  `json:"pattern,omitempty"`
	CreatedAt   *string `json:"created_at,omitempty"`
}

// Page 는 cursor 페이지네이션 응답.
type Page[T any] struct {
	Data       []T     `json:"data"`
	NextCursor *string `json:"next_cursor"`
}

// SendMessageParams 는 messages.Send 옵션.
type SendMessageParams struct {
	MailboxID    string
	To           []string
	Subject      string
	BodyText     string
	BodyHTML     string
	BodyMarkdown string
	CC           []string
	InReplyTo    string
	References   []string
	Metadata     map[string]any
	Attachments  []map[string]any
	// SendAt 은 RFC3339 미래 시각 — 예약발송.
	SendAt string
	// IdempotencyKey 는 중복 발송 방지 멱등 키.
	IdempotencyKey string
}

// ListMessagesParams 는 messages.List 쿼리 필터.
type ListMessagesParams struct {
	MailboxID string
	Direction string
	Status    string
	Label     string
	Q         string
	Limit     int
	Cursor    string
}

// AgentCreateParams 는 agents.Create 옵션.
type AgentCreateParams struct {
	Name        string
	Slug        string
	Description string
	Purpose     string
	ExternalID  string
	OwnerLabel  string
	Metadata    map[string]any
}

// MailboxCreateParams 는 mailboxes.Create 옵션.
type MailboxCreateParams struct {
	LocalPart     string
	DomainID      string
	DisplayName   string
	WebhookURL    string
	RetentionDays int
}

// ListParams 는 단순 limit/cursor 목록 쿼리.
type ListParams struct {
	Limit  int
	Cursor string
}

// ThreadListParams 는 threads.List 쿼리 필터.
type ThreadListParams struct {
	MailboxID string
	Q         string
	Limit     int
	Cursor    string
}

// SuppressionListParams 는 suppressions.List 쿼리 필터.
type SuppressionListParams struct {
	Limit  int
	Before string
}

// InboundRuleListParams 는 inboundRules.List 쿼리 필터.
type InboundRuleListParams struct {
	MailboxID string
	Limit     int
	Before    string
}

// InboundRuleCreateParams 는 inboundRules.Create 옵션.
// RuleType=allow|block, PatternType=address|domain.
// MailboxID 미지정 = org 전체. block 매치 또는 allow 리스트 미매치 발신자는 수신 거부.
type InboundRuleCreateParams struct {
	RuleType    string
	PatternType string
	Pattern     string
	MailboxID   string
}
