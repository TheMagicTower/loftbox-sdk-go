# LoftBox Go SDK

AI 에이전트를 위한 이메일 인프라 SDK. 외부 의존성 없음(표준 라이브러리 `net/http` 만 사용).

## 설치

```bash
go get github.com/TheMagicTower/loftbox-sdk-go
```

```go
import loftbox "github.com/TheMagicTower/loftbox-sdk-go"
```

## 빠른 시작

```go
package main

import (
	"context"
	"log"

	loftbox "github.com/TheMagicTower/loftbox-sdk-go"
)

func main() {
	client, err := loftbox.New("lb_live_xxx")
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// 에이전트 + 메일박스
	agent, _ := client.Agents.Create(ctx, loftbox.AgentCreateParams{
		Name: "Support Bot", Slug: "support-bot",
	})
	mailbox, _ := client.Mailboxes.Create(ctx, agent.ID, loftbox.MailboxCreateParams{
		LocalPart: "support",
	})

	// 발송 (멱등 키로 중복 방지)
	msg, err := client.Messages.Send(ctx, loftbox.SendMessageParams{
		MailboxID:      mailbox.ID,
		To:             []string{"recipient@example.com"},
		Subject:        "Hello",
		BodyText:       "World",
		IdempotencyKey: "welcome-42",
	})
	if err != nil {
		log.Fatal(err)
	}

	// 수신 폴링 → ack
	inbox, _ := client.Mailboxes.ListInbox(ctx, mailbox.ID, loftbox.ListParams{})
	ids := make([]string, len(inbox.Data))
	for i, m := range inbox.Data {
		ids[i] = m.ID
	}
	_ = client.Mailboxes.AckInbox(ctx, mailbox.ID, ids)
	_ = msg
}
```

모든 요청 메서드는 첫 인자로 `context.Context` 를 받는다(취소·타임아웃 제어).

## 설정

```go
client, err := loftbox.New("lb_live_xxx",
	loftbox.WithBaseURL("https://api.loftbox.net"), // 기본값
	loftbox.WithTimeout(30*time.Second),            // 기본 30s
	loftbox.WithHTTPClient(myHTTPClient),           // 커스텀 *http.Client 주입(프록시/테스트)
)
```

`apiKey` 는 필수다. 커스텀 `*http.Client` 를 주입하면 `WithTimeout` 대신 그 클라이언트의 타임아웃을 따른다.

## 기능

- **발송** `Messages.Send(...)` — 텍스트/HTML/Markdown, 첨부, cc, 답장 헤더
- **예약 발송** `Send(ctx, SendMessageParams{ ..., SendAt: "2030-01-01T09:00:00Z" })`
- **멱등 발송** `Send(ctx, SendMessageParams{ ..., IdempotencyKey: "..." })`
- **수신** `Mailboxes.ListInbox()` + `AckInbox()`, `Message.ExtractedText`(인용 제거 본문)
- **라벨** `Messages.AddLabels()`, `RemoveLabel()`, `List({ Label })`
- **전문검색** `Messages.List({ Q })`, `Threads.List({ Q })`
- **스레드** `Threads.List()`, `ListMessages()`
- **승인** `Messages.Approve(id, reason)`, `Reject(...)`
- **웹훅** `Webhooks.Create(agentID, url, eventTypes)`
- **도메인 / suppression** `Domains.*`, `Suppressions.*`
- **인바운드 안전 (#369/#370)** `Message.InjectionScore`/`InjectionCategories`(프롬프트-인젝션 신호, 차단 아님) + `InboundRules.*`(발신자 allow/block)

## 인바운드 안전 (프롬프트-인젝션 신호 + 발신자 통제)

수신 메일은 임의 외부 발신자가 보낸 untrusted 입력이다. 두 가지 통제를 제공한다.

```go
// #369: 수신 메시지마다 프롬프트-인젝션 휴리스틱 점수(0~1) + 발화 카테고리.
//       신호 전용 — LoftBox 는 차단하지 않으며, 에이전트가 판단한다.
inbox, _ := client.Mailboxes.ListInbox(ctx, "mb_xxx", loftbox.ListParams{})
for _, msg := range inbox.Data {
	if msg.InjectionScore != nil && *msg.InjectionScore >= 0.7 {
		// 예: 사람 승인 후에만 메일 내 지시를 따른다.
		requireHumanReview(msg)
	}
}

// #370: 발신자 allow/block 리스트로 수신 자체를 통제(SMTP 550 거부).
client.InboundRules.Create(ctx, loftbox.InboundRuleCreateParams{
	RuleType: "block", PatternType: "domain", Pattern: "evil.com",
})
client.InboundRules.Create(ctx, loftbox.InboundRuleCreateParams{
	RuleType: "allow", PatternType: "address", Pattern: "partner@trusted.com",
	MailboxID: "mb_xxx", // 미지정 시 org 전체
})
rules, _ := client.InboundRules.List(ctx, loftbox.InboundRuleListParams{MailboxID: "mb_xxx"})
client.InboundRules.Remove(ctx, "rule_id")
```

allow 리스트가 하나라도 있으면 미매치 발신자는 거부된다(화이트리스트). 평가는 위조 가능한
`From` 헤더가 아니라 SMTP envelope sender 로 한다.

## 오류 처리

모든 API 에러는 `*LoftBoxError` 를 임베드하므로 `errors.As` 로 분기한다.

```go
import "errors"

_, err := client.Messages.Send(ctx, loftbox.SendMessageParams{ /* ... */ })

var rl *loftbox.RateLimitError
var nf *loftbox.NotFoundError
switch {
case errors.As(err, &rl):
	if rl.RetryAfterSecs != nil {
		log.Printf("%ds 후 재시도", *rl.RetryAfterSecs)
	}
case errors.As(err, &nf):
	log.Printf("%d %s", nf.StatusCode, nf.Message)
}

// 공통 필드(StatusCode/Message/RequestId/Body)는 LoftBoxError 로 접근.
var lb *loftbox.LoftBoxError
if errors.As(err, &lb) {
	log.Printf("request=%s status=%d", lb.RequestId, lb.StatusCode)
}
```

에러 타입 매핑: 400/422 → `ValidationError`, 401 → `AuthenticationError`,
403 → `PermissionError`, 404 → `NotFoundError`, 409 → `ConflictError`,
429 → `RateLimitError`(`RetryAfterSecs`), 그 외 → `LoftBoxError`.

## 페이지네이션

목록 메서드는 `*Page[T]{ Data, NextCursor }` 를 반환한다(`NextCursor` 는 `*string`).

```go
page, _ := client.Messages.List(ctx, loftbox.ListMessagesParams{MailboxID: mb.ID, Limit: 50})
for {
	for _, m := range page.Data {
		// ...
		_ = m
	}
	if page.NextCursor == nil {
		break
	}
	page, _ = client.Messages.List(ctx, loftbox.ListMessagesParams{
		MailboxID: mb.ID, Limit: 50, Cursor: *page.NextCursor,
	})
}
```

## 예제

`examples/quickstart.go` 참고(발송 + 수신 폴링).

## 라이선스

MIT
