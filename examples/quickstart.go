// quickstart 는 LoftBox Go SDK 로 메시지를 발송하고 수신함을 폴링하는 예제다.
//
// 실행:
//
//	LOFTBOX_API_KEY=lb_live_xxx go run ./examples/quickstart.go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	loftbox "github.com/TheMagicTower/loftbox-sdk-go"
)

func main() {
	apiKey := os.Getenv("LOFTBOX_API_KEY")
	if apiKey == "" {
		log.Fatal("LOFTBOX_API_KEY 환경변수가 필요합니다")
	}

	client, err := loftbox.New(apiKey)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 에이전트 + 메일박스 생성.
	agent, err := client.Agents.Create(ctx, loftbox.AgentCreateParams{
		Name: "Support Bot",
		Slug: "support-bot",
	})
	if err != nil {
		log.Fatalf("agent 생성 실패: %v", err)
	}
	mailbox, err := client.Mailboxes.Create(ctx, agent.ID, loftbox.MailboxCreateParams{
		LocalPart: "support",
	})
	if err != nil {
		log.Fatalf("mailbox 생성 실패: %v", err)
	}

	// 발송(멱등 키로 중복 방지).
	msg, err := client.Messages.Send(ctx, loftbox.SendMessageParams{
		MailboxID:      mailbox.ID,
		To:             []string{"recipient@example.com"},
		Subject:        "Hello",
		BodyText:       "World",
		IdempotencyKey: "welcome-42",
	})
	if err != nil {
		var rl *loftbox.RateLimitError
		if errors.As(err, &rl) && rl.RetryAfterSecs != nil {
			log.Fatalf("rate limit — %ds 후 재시도", *rl.RetryAfterSecs)
		}
		log.Fatalf("발송 실패: %v", err)
	}
	fmt.Printf("발송됨: %s (status=%s)\n", msg.ID, msg.Status)

	// 수신 폴링 → ack. injection_score 신호 확인.
	inbox, err := client.Mailboxes.ListInbox(ctx, mailbox.ID, loftbox.ListParams{Limit: 50})
	if err != nil {
		log.Fatalf("수신 조회 실패: %v", err)
	}
	ids := make([]string, 0, len(inbox.Data))
	for _, m := range inbox.Data {
		if m.InjectionScore != nil && *m.InjectionScore >= 0.7 {
			fmt.Printf("의심 메일 %s — injection_score=%.2f, 사람 검토 필요\n", m.ID, *m.InjectionScore)
		}
		ids = append(ids, m.ID)
	}
	if len(ids) > 0 {
		if err := client.Mailboxes.AckInbox(ctx, mailbox.ID, ids); err != nil {
			log.Fatalf("ack 실패: %v", err)
		}
		fmt.Printf("%d개 메시지 ack 완료\n", len(ids))
	}
}
