package loftbox

import "fmt"

// LoftBoxError 는 LoftBox SDK 의 기본 에러 타입.
// 모든 API 에러는 LoftBoxError 를 임베드하므로 errors.As 로 분기 가능하다.
type LoftBoxError struct {
	// Message 는 사람이 읽을 수 있는 에러 메시지.
	Message string
	// StatusCode 는 HTTP 상태코드. 전송 실패(요청 자체가 안 감)면 0.
	StatusCode int
	// Body 는 파싱된 에러 응답 바디(JSON 이면 map, 아니면 string).
	Body any
	// RequestId 는 x-request-id 헤더 값(있으면).
	RequestId string
}

func (e *LoftBoxError) Error() string {
	if e.StatusCode != 0 {
		return fmt.Sprintf("loftbox: %s (status %d)", e.Message, e.StatusCode)
	}
	return fmt.Sprintf("loftbox: %s", e.Message)
}

// 각 타입 에러는 Unwrap 으로 임베드한 *LoftBoxError 를 노출한다.
// 이렇게 하면 errors.As(err, &target) 가 타입별(*NotFoundError 등)로도,
// 공통 *LoftBoxError 로도 분기 가능하다(임베딩만으로는 후자가 안 된다).

// AuthenticationError 는 401 — API 키 없음/유효하지 않음.
type AuthenticationError struct{ LoftBoxError }

func (e *AuthenticationError) Unwrap() error { return &e.LoftBoxError }

// PermissionError 는 403 — scope 부족.
type PermissionError struct{ LoftBoxError }

func (e *PermissionError) Unwrap() error { return &e.LoftBoxError }

// NotFoundError 는 404 — 리소스 없음.
type NotFoundError struct{ LoftBoxError }

func (e *NotFoundError) Unwrap() error { return &e.LoftBoxError }

// ConflictError 는 409 — 멱등/상태 충돌.
type ConflictError struct{ LoftBoxError }

func (e *ConflictError) Unwrap() error { return &e.LoftBoxError }

// ValidationError 는 400 / 422 — 요청 검증 실패.
type ValidationError struct{ LoftBoxError }

func (e *ValidationError) Unwrap() error { return &e.LoftBoxError }

// RateLimitError 는 429 — rate limit 초과. RetryAfterSecs 만큼 대기 후 재시도.
type RateLimitError struct {
	LoftBoxError
	// RetryAfterSecs 는 재시도까지 대기할 초. 없으면 nil.
	RetryAfterSecs *int
}

func (e *RateLimitError) Unwrap() error { return &e.LoftBoxError }

// errorForStatus 는 상태코드에 맞는 에러 타입을 생성한다.
func errorForStatus(statusCode int, message string, body any, requestId string, retryAfterSecs *int) error {
	base := LoftBoxError{
		Message:    message,
		StatusCode: statusCode,
		Body:       body,
		RequestId:  requestId,
	}
	switch statusCode {
	case 400, 422:
		return &ValidationError{base}
	case 401:
		return &AuthenticationError{base}
	case 403:
		return &PermissionError{base}
	case 404:
		return &NotFoundError{base}
	case 409:
		return &ConflictError{base}
	case 429:
		return &RateLimitError{LoftBoxError: base, RetryAfterSecs: retryAfterSecs}
	default:
		return &base
	}
}
