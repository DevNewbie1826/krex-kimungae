package main

import (
	"context"
	"fmt"
	"time"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/ws"
)

const streamTimeout = 10 * time.Second

// testMarketStream 은 실제 Binance 시세 스트림에 접속해 이벤트를 수신하는지 확인합니다.
// 스트림은 24시간 후 끊기며 서버는 20초마다 ping 을 보냅니다(gws 가 자동 pong).
func testMarketStream(streams []string) error {
	messages := make(chan []byte, 16)
	errs := make(chan error, 4)

	client := binance.NewMarketStreamClient(
		binance.MarketStreamURL(streams, true),
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			// 버퍼는 핸들러 종료 후 풀로 반환되므로 반드시 복사해야 합니다.
			select {
			case messages <- append([]byte(nil), ev.Buffer.Bytes()...):
			default: // 채널이 가득 차면 이벤트를 버립니다(검증 목적).
			}
		}),
		ws.WithErrorFunc(func(err error) {
			select {
			case errs <- err:
			default:
			}
		}),
	)
	defer client.Disconnect()

	if err := client.Connect(); err != nil {
		return err
	}

	// combined 스트림은 URL 에 스트림이 포함되므로 구독 메시지를 보내지 않습니다.
	timer := time.NewTimer(streamTimeout)
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			return fmt.Errorf("%v 내 이벤트를 수신하지 못했습니다", streamTimeout)
		case err := <-errs:
			return err
		case data := <-messages:
			fmt.Printf("   ✅ 스트림 수신 (%d bytes): %s\n", len(data), truncate(data, 120))
			return nil
		}
	}
}

// testUserDataStream 은 WebSocket API 로 계좌 스트림을 구독하고 응답을 확인합니다.
// 2026년부터 listenKey 대신 서명 구독(userDataStream.subscribe.signature)을 씁니다.
func testUserDataStream(rest *binance.Client) error {
	messages := make(chan []byte, 16)
	errs := make(chan error, 4)

	client := binance.NewUserDataStreamClient(
		ws.WithHandlerFunc(func(ev *ws.WrappedEvent) {
			select {
			case messages <- append([]byte(nil), ev.Buffer.Bytes()...):
			default:
			}
		}),
		ws.WithErrorFunc(func(err error) {
			select {
			case errs <- err:
			default:
			}
		}),
	)
	defer client.Disconnect()

	if err := client.Connect(); err != nil {
		return err
	}

	// 서명 타임스탬프는 서버 시각 기준이어야 합니다(로컬 시계 오차로 -1021 방지).
	if _, err := rest.SyncTime(context.Background()); err != nil {
		return fmt.Errorf("서버 시각 동기화 실패: %w", err)
	}

	// 고정 페이로드를 client.Subscribe 로 직접 보내면 재연결 시 만료된 timestamp 가
	// 그대로 재전송됩니다. Subscriber 를 써서 재전송 직전에 다시 서명합니다.
	subscriber := binance.NewUserDataStreamSubscriber(client, rest)
	if _, err := subscriber.Subscribe(fmt.Sprintf("krex-%d", time.Now().UnixNano()), nil); err != nil {
		return err
	}

	timer := time.NewTimer(streamTimeout)
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			return fmt.Errorf("%v 내 응답을 수신하지 못했습니다", streamTimeout)
		case err := <-errs:
			return err
		case data := <-messages:
			res, err := binance.ParseUserDataStreamResponse(data)
			if err != nil {
				return err
			}

			fmt.Printf("   ✅ 구독 응답: subscriptionId=%d\n", res.Result.SubscriptionID)
			return nil
		}
	}
}

func truncate(data []byte, max int) string {
	if len(data) <= max {
		return string(data)
	}
	return string(data[:max]) + "..."
}
