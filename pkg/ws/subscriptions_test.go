package ws

import (
	"errors"
	"testing"

	"github.com/lxzan/gws"
)

func TestSendDoesNotRememberSubscriptions(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Send(payload); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	subs := client.snapshotSubscriptions()
	if len(subs) != 0 {
		t.Fatalf("subscription count = %d, want 0", len(subs))
	}

	msg := <-client.sendQueue
	if msg.opcode != gws.OpcodeText {
		t.Fatalf("opcode = %v, want %v", msg.opcode, gws.OpcodeText)
	}
	if string(msg.payload) != string(payload) {
		t.Fatalf("payload mismatch\n got: %s\nwant: %s", msg.payload, payload)
	}

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if got := len(client.sendQueue); got != 0 {
		t.Fatalf("replay enqueued = %d, want 0", got)
	}
}

func TestSubscribeDeduplicatesSubscriptionAndReplayEnqueuesOnce(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("first Subscribe() error = %v", err)
	}
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("second Subscribe() error = %v", err)
	}

	subs := client.snapshotSubscriptions()
	if len(subs) != 1 {
		t.Fatalf("subscription count = %d, want 1", len(subs))
	}

	<-client.sendQueue
	<-client.sendQueue

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}

	if got := len(client.sendQueue); got != 1 {
		t.Fatalf("replay enqueued = %d, want 1", got)
	}

	msg := <-client.sendQueue
	if msg.opcode != gws.OpcodeText {
		t.Fatalf("opcode = %v, want %v", msg.opcode, gws.OpcodeText)
	}
	if string(msg.payload) != string(payload) {
		t.Fatalf("payload mismatch\n got: %s\nwant: %s", msg.payload, payload)
	}
}

func TestUnsubscribeRemovesOnlyTargetAndPreventsReplay(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payloadA := []byte(`[ {"ticket":"a"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	payloadB := []byte(`[ {"ticket":"b"}, {"type":"ticker","codes":["KRW-ETH"]} ]`)

	if err := client.Subscribe(payloadA); err != nil {
		t.Fatalf("Subscribe(payloadA) error = %v", err)
	}
	if err := client.Subscribe(payloadB); err != nil {
		t.Fatalf("Subscribe(payloadB) error = %v", err)
	}

	<-client.sendQueue
	<-client.sendQueue

	if !client.Unsubscribe(payloadA) {
		t.Fatal("Unsubscribe(payloadA) must return true")
	}
	if client.Unsubscribe(payloadA) {
		t.Fatal("second Unsubscribe(payloadA) must return false")
	}

	subs := client.snapshotSubscriptions()
	if len(subs) != 1 {
		t.Fatalf("subscription count = %d, want 1", len(subs))
	}
	if string(subs[0]) != string(payloadB) {
		t.Fatalf("remaining subscription mismatch\n got: %s\nwant: %s", subs[0], payloadB)
	}

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}

	if got := len(client.sendQueue); got != 1 {
		t.Fatalf("replay enqueued = %d, want 1", got)
	}
	msg := <-client.sendQueue
	if string(msg.payload) != string(payloadB) {
		t.Fatalf("replay payload mismatch\n got: %s\nwant: %s", msg.payload, payloadB)
	}

	if !client.Unsubscribe(payloadB) {
		t.Fatal("Unsubscribe(payloadB) must return true")
	}
	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if got := len(client.sendQueue); got != 0 {
		t.Fatalf("replay after removing all = %d, want 0", got)
	}
}

func TestUnsubscribeReturnsFalseForEmptyOrUnknownPayload(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	if client.Unsubscribe(nil) {
		t.Fatal("Unsubscribe(nil) must return false")
	}
	if client.Unsubscribe([]byte{}) {
		t.Fatal("Unsubscribe(empty) must return false")
	}
	if client.Unsubscribe([]byte("not-found")) {
		t.Fatal("Unsubscribe(unknown) must return false")
	}
}

func TestSubscribeDoesNotRegisterWhenSendFails(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); !errors.Is(err, ErrClosed) {
		t.Fatalf("Subscribe() error = %v, want %v", err, ErrClosed)
	}
	if got := len(client.snapshotSubscriptions()); got != 0 {
		t.Fatalf("subscription count = %d, want 0 after failed Subscribe", got)
	}
}

func TestSubscribeRollsBackRegistrationWhenQueueIsFull(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid")
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	for i := 0; i < cap(client.sendQueue); i++ {
		client.sendQueue <- queuedMessage{opcode: gws.OpcodeText, payload: []byte("occupied")}
	}

	payload := []byte(`[ {"ticket":"x"}, {"type":"ticker","codes":["KRW-BTC"]} ]`)
	if err := client.Subscribe(payload); !errors.Is(err, ErrSendQueueFull) {
		t.Fatalf("Subscribe() error = %v, want %v", err, ErrSendQueueFull)
	}
	if got := len(client.snapshotSubscriptions()); got != 0 {
		t.Fatalf("subscription count = %d, want 0 after failed Subscribe", got)
	}
}

// TestReplayTransformRegeneratesPayloadOnReplay 는 재연결 재전송 시 등록된 원본
// 바이트가 그대로 나가지 않고 훅이 만든 새 바이트가 나가는지 확인합니다.
// 서명 timestamp 처럼 만료되는 값이 든 구독은 원본 재전송이 곧 실패입니다.
func TestReplayTransformRegeneratesPayloadOnReplay(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid",
		WithReplayTransform(func(payload []byte) ([]byte, error) {
			return append(append([]byte(nil), payload...), "-refreshed"...), nil
		}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`{"id":"r1"}`)
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	<-client.sendQueue

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}

	msg := <-client.sendQueue
	if got, want := string(msg.payload), `{"id":"r1"}-refreshed`; got != want {
		t.Fatalf("replayed payload = %q, want the transformed %q", got, want)
	}
}

// TestReplayTransformSkipsRejectedPayload 는 훅이 거부한 구독을 만료된 원본으로
// 재전송하지 않는지 확인합니다. 재전송하지 않는 편이 틀린 자격 증명을 보내는 것보다 낫습니다.
func TestReplayTransformSkipsRejectedPayload(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid",
		WithReplayTransform(func(payload []byte) ([]byte, error) {
			return nil, errors.New("cannot re-sign")
		}),
		WithErrorFunc(func(error) {}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	if err := client.Subscribe([]byte(`{"id":"r1"}`)); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	<-client.sendQueue

	if err := client.replaySubscriptions(); err != nil {
		t.Fatalf("replaySubscriptions() error = %v", err)
	}
	if got := len(client.sendQueue); got != 0 {
		t.Fatalf("replay enqueued = %d, want 0 (rejected payload must not be replayed)", got)
	}
}

// TestReplayTransformNotAppliedToInitialSend 는 훅이 최초 전송이 아니라
// 재전송에만 적용되는지 확인합니다. 최초 전송은 호출자가 만든 바이트 그대로여야 합니다.
func TestReplayTransformNotAppliedToInitialSend(t *testing.T) {
	client := NewBaseWsClient("ws://example.invalid",
		WithReplayTransform(func(payload []byte) ([]byte, error) {
			return []byte("transformed"), nil
		}),
	)
	t.Cleanup(func() {
		if err := client.Disconnect(); err != nil {
			t.Errorf("cleanup Disconnect() error = %v", err)
		}
	})

	client.stateMu.Lock()
	client.conn = new(gws.Conn)
	client.stateMu.Unlock()
	client.isConnected.Store(true)

	payload := []byte(`{"id":"r1"}`)
	if err := client.Subscribe(payload); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}

	msg := <-client.sendQueue
	if string(msg.payload) != string(payload) {
		t.Fatalf("initial send = %q, want the caller's bytes %q", msg.payload, payload)
	}
}
