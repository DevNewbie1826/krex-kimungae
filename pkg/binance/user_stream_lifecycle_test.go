package binance

import (
	"bytes"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"
)

// TestUserDataStreamSubscriberLifecycle 은 구독 필터 스냅샷, 재구독 실패 시 이전 등록 유지,
// 같은 requestID 재구독 시 이전 ws 페이로드 해제, 전체 해제 시 로컬/ws 등록 정리를 확인합니다.
func TestUserDataStreamSubscriberLifecycle(t *testing.T) {
	t.Run("filter mutation does not leak into replay", func(t *testing.T) {
		var nowMillis atomic.Int64
		nowMillis.Store(1_700_000_000_000)

		client := NewClient("TESTKEY", "TESTSECRET", withClock(func() time.Time {
			return time.UnixMilli(nowMillis.Load())
		}))
		wsClient := newConnectedTestClient(t)
		subscriber := NewUserDataStreamSubscriber(wsClient, client)

		filter := &UserDataStreamFilter{Symbols: []string{"ETHUSDT"}}
		original, err := subscriber.Subscribe("acct-1", filter)
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		if got := filter.Symbols; len(got) != 1 || got[0] != "ETHUSDT" {
			t.Fatalf("Subscribe mutated caller filter: %v", filter)
		}

		// 호출자가 구독 후 필터를 바꿉니다.
		filter.Symbols[0] = "BTCUSDT"
		filter.EventTypes = append(filter.EventTypes, "executionReport")
		filter.Assets = append(filter.Assets, "USDT")

		nowMillis.Add(60_000)
		replayed, err := subscriber.ReplayTransform(original)
		if err != nil {
			t.Fatalf("ReplayTransform: %v", err)
		}

		got := replayFilterJSON(t, replayed)
		const want = `{"s":["ETHUSDT"]}`
		if got != want {
			t.Fatalf("replayed filter=%s; mutation leaked (want %s)", got, want)
		}
	})

	t.Run("failed resubscribe keeps previous registration", func(t *testing.T) {
		wsClient := newConnectedTestClient(t)
		subscriber := NewUserDataStreamSubscriber(wsClient, NewClient("TESTKEY", "TESTSECRET"))

		previous, err := subscriber.Subscribe("acct-1", &UserDataStreamFilter{Symbols: []string{"BTCUSDT"}})
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}

		// 연결이 끊긴 상태에서 같은 requestID 재구독 전송이 실패하게 만듭니다.
		if err := wsClient.Disconnect(); err != nil {
			t.Fatalf("Disconnect: %v", err)
		}
		if _, err := subscriber.Subscribe("acct-1", &UserDataStreamFilter{Symbols: []string{"ETHUSDT"}}); err == nil {
			t.Fatal("resubscribe on a stopped client must fail")
		}

		if _, err := subscriber.ReplayTransform(previous); err != nil {
			t.Fatalf("failed resubscribe deleted earlier registration: %v", err)
		}
		if !wsClient.Unsubscribe(previous) {
			t.Fatal("failed resubscribe removed the earlier ws payload")
		}
	})

	t.Run("resubscribe same requestID drops stale ws payload", func(t *testing.T) {
		var nowMillis atomic.Int64
		nowMillis.Store(1_700_000_000_000)

		client := NewClient("TESTKEY", "TESTSECRET", withClock(func() time.Time {
			return time.UnixMilli(nowMillis.Load())
		}))
		wsClient := newConnectedTestClient(t)
		subscriber := NewUserDataStreamSubscriber(wsClient, client)

		oldPayload, err := subscriber.Subscribe("acct-1", &UserDataStreamFilter{Symbols: []string{"BTCUSDT"}})
		if err != nil {
			t.Fatalf("first Subscribe: %v", err)
		}
		nowMillis.Add(1_000)
		newPayload, err := subscriber.Subscribe("acct-1", &UserDataStreamFilter{Symbols: []string{"ETHUSDT"}})
		if err != nil {
			t.Fatalf("second Subscribe: %v", err)
		}
		if bytes.Equal(oldPayload, newPayload) {
			t.Fatal("test precondition failed: payloads must differ")
		}

		if wsClient.Unsubscribe(oldPayload) {
			t.Fatal("stale payload still registered in ws")
		}
		if !wsClient.Unsubscribe(newPayload) {
			t.Fatal("current payload missing from ws registry")
		}
	})

	t.Run("unsubscribe-all clears every registration and ws payload", func(t *testing.T) {
		wsClient := newConnectedTestClient(t)
		subscriber := NewUserDataStreamSubscriber(wsClient, NewClient("TESTKEY", "TESTSECRET"))

		payloadA, err := subscriber.Subscribe("acct-1", &UserDataStreamFilter{Symbols: []string{"BTCUSDT"}})
		if err != nil {
			t.Fatalf("Subscribe a: %v", err)
		}
		payloadB, err := subscriber.Subscribe("acct-2", &UserDataStreamFilter{Symbols: []string{"ETHUSDT"}})
		if err != nil {
			t.Fatalf("Subscribe b: %v", err)
		}

		if err := subscriber.Unsubscribe("acct-1", nil); err != nil {
			t.Fatalf("Unsubscribe all: %v", err)
		}

		if _, err := subscriber.ReplayTransform(payloadA); err == nil {
			t.Fatal("subscription a still registered after unsubscribe-all")
		}
		if _, err := subscriber.ReplayTransform(payloadB); err == nil {
			t.Fatal("subscription b still registered after unsubscribe-all")
		}
		if wsClient.Unsubscribe(payloadA) {
			t.Fatal("ws payload a still registered after unsubscribe-all")
		}
		if wsClient.Unsubscribe(payloadB) {
			t.Fatal("ws payload b still registered after unsubscribe-all")
		}
	})
}

func replayFilterJSON(t *testing.T, payload []byte) string {
	t.Helper()

	var frame struct {
		Params struct {
			Filter json.RawMessage `json:"filter"`
		} `json:"params"`
	}
	if err := json.Unmarshal(payload, &frame); err != nil {
		t.Fatalf("unmarshal replayed payload: %v", err)
	}
	if len(frame.Params.Filter) == 0 {
		t.Fatalf("replayed payload has no filter: %s", payload)
	}

	return string(frame.Params.Filter)
}
