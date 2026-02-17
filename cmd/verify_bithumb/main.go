package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/devNewbie1826/krex/pkg/bithumb"
	"github.com/joho/godotenv"
)

// 테스트 결과 추적
type TestResult struct {
	Total   int
	Passed  int
	Failed  int
	Skipped int
}

var result = TestResult{}

func main() {
	// .env 파일 로드
	err := godotenv.Load()
	if err != nil {
		log.Printf("⚠️  .env 파일 로드 실패: %v (환경변수 사용)", err)
	}

	accessKey := os.Getenv("BITHUMB_ACCESS_KEY")
	secretKey := os.Getenv("BITHUMB_SECRET_KEY")

	if accessKey == "" || secretKey == "" {
		log.Fatal("❌ BITHUMB_ACCESS_KEY 또는 BITHUMB_SECRET_KEY가 설정되지 않았습니다")
	}

	// 클라이언트 초기화
	client := bithumb.NewClient(accessKey, secretKey)
	ctx := context.Background()

	fmt.Println("============================================")
	fmt.Println("   Bithumb API 검증 테스트 시작")
	fmt.Println("============================================")
	fmt.Println()

	// ============================================================
	// 1. Account API (1개)
	// ============================================================
	fmt.Println("📌 [Account API] 계좌 관련 API 테스트")

	// 1-1. GetAccounts
	testAPI("GetAccounts", func() error {
		accounts, err := client.GetAccounts(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 계좌 수: %d개\n", len(accounts))
		for i, acc := range accounts {
			if i >= 3 {
				fmt.Printf("   ... 그 외 %d개\n", len(accounts)-3)
				break
			}
			fmt.Printf("      - %s: %s (Locked: %s)\n", acc.Currency, acc.Balance, acc.Locked)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 2. Market API (6개)
	// ============================================================
	fmt.Println("\n📌 [Market API] 마켓 관련 API 테스트")

	// 2-1. AlertSystem
	testAPI("AlertSystem", func() error {
		warnings, err := client.AlertSystem(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 경보제 정보 수: %d개\n", len(warnings))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-2. CurrentPriceInformation
	testAPI("CurrentPriceInformation", func() error {
		tickers, err := client.CurrentPriceInformation(ctx, "KRW-BTC,KRW-ETH")
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 티커 수: %d개\n", len(tickers))
		for _, t := range tickers {
			fmt.Printf("      - %s: %d원\n", t.Market, t.TradePrice)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-3. GetOrderbookInformation
	testAPI("GetOrderbookInformation", func() error {
		orderbooks, err := client.GetOrderbookInformation(ctx, "KRW-BTC")
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 호가 정보 수: %d개\n", len(orderbooks))
		if len(orderbooks) > 0 {
			ob := orderbooks[0]
			fmt.Printf("      - %s: 매도잔량 %.4f / 매수잔량 %.4f\n", ob.Market, ob.TotalAskSize, ob.TotalBidSize)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-4. ListMarketCodes
	testAPI("ListMarketCodes", func() error {
		markets, err := client.ListMarketCodes(ctx, false)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 마켓 코드 수: %d개\n", len(markets))
		for i, m := range markets {
			if i >= 3 {
				fmt.Printf("   ... 그 외 %d개\n", len(markets)-3)
				break
			}
			fmt.Printf("      - %s: %s\n", m.Market, m.KoreanName)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-5. ListNotices
	testAPI("ListNotices", func() error {
		notices, err := client.ListNotices(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 공지사항 수: %d개\n", len(notices))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-6. RecentTradesHistory
	testAPI("RecentTradesHistory", func() error {
		trades, err := client.RecentTradesHistory(ctx, bithumb.RecentTradesHistoryRequest{
			Market: "KRW-BTC",
			Count:  5,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 체결 내역 수: %d개\n", len(trades))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 3. Candle API (4개)
	// ============================================================
	fmt.Println("\n📌 [Candle API] 캔들 관련 API 테스트")

	// 3-1. DailyCandles
	testAPI("DailyCandles", func() error {
		candles, err := client.DailyCandles(ctx, bithumb.DailyCandlesRequest{
			Market: "KRW-BTC",
			Count:  3,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 일봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-2. MinuteCandles
	testAPI("MinuteCandles", func() error {
		candles, err := client.MinuteCandles(ctx, bithumb.MinuteCandlesRequest{
			Unit:   15,
			Market: "KRW-BTC",
			Count:  3,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 분봉(15분) 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-3. WeeklyCandles
	testAPI("WeeklyCandles", func() error {
		candles, err := client.WeeklyCandles(ctx, bithumb.WeeklyCandlesRequest{
			Market: "KRW-BTC",
			Count:  3,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 주봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-4. MonthlyCandles
	testAPI("MonthlyCandles", func() error {
		candles, err := client.MonthlyCandles(ctx, bithumb.MonthlyCandlesRequest{
			Market: "KRW-BTC",
			Count:  3,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 월봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 4. Status API (3개)
	// ============================================================
	fmt.Println("\n📌 [Status API] 상태 관련 API 테스트")

	// 4-1. DepositWithdrawStatus
	testAPI("DepositWithdrawStatus", func() error {
		statuses, err := client.DepositWithdrawStatus(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입출금 현황 수: %d개\n", len(statuses))
		for i, s := range statuses {
			if i >= 3 {
				break
			}
			fmt.Printf("      - %s: %s\n", s.Currency, s.WalletState)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 4-2. GetDepositWithdrawFee (API 미지원 - 스킵)
	skipAPI("GetDepositWithdrawFee", "Bithumb API에서 미지원")
	time.Sleep(100 * time.Millisecond)

	// 4-3. ListApiKeys
	testAPI("ListApiKeys", func() error {
		keys, err := client.ListApiKeys(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ API Key 수: %d개\n", len(keys))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 5. Deposit API (7개)
	// ============================================================
	fmt.Println("\n📌 [Deposit API] 입금 관련 API 테스트")

	// 5-1. CreateDepositAddress (위험 - 스킵)
	skipAPI("CreateDepositAddress", "실제 입금 주소 생성 방지")

	// 5-2. GetIndividualDepositAddress
	testAPI("GetIndividualDepositAddress", func() error {
		addr, err := client.GetIndividualDepositAddress(ctx, bithumb.GetIndividualDepositAddressRequest{
			Currency: "BTC",
			NetType:  "BTC",
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 주소: %s\n", addr.DepositAddress)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-3. ListAllDepositAddresses
	testAPI("ListAllDepositAddresses", func() error {
		addresses, err := client.ListAllDepositAddresses(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 주소 수: %d개\n", len(addresses))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-4. GetIndividualDeposit
	testAPI("GetIndividualDeposit", func() error {
		_, err := client.GetIndividualDeposit(ctx, bithumb.GetIndividualDepositRequest{
			Currency: "KRW",
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 조회 성공\n")
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-5. ListDeposits
	testAPI("ListDeposits", func() error {
		deposits, err := client.ListDeposits(ctx, bithumb.ListDepositsRequest{
			Currency: "BTC",
			Limit:    5,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 내역 수: %d개\n", len(deposits))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-6. DepositKrw (위험 - 스킵)
	skipAPI("DepositKrw", "실제 원화 입금 방지")

	// 5-7. ListKrwDeposits
	testAPI("ListKrwDeposits", func() error {
		deposits, err := client.ListKrwDeposits(ctx, bithumb.ListKrwDepositsRequest{
			Limit: 5,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 원화 입금 내역 수: %d개\n", len(deposits))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 6. Withdrawal API (7개)
	// ============================================================
	fmt.Println("\n📌 [Withdrawal API] 출금 관련 API 테스트")

	// 6-1. AvailableWithdrawInformation
	testAPI("AvailableWithdrawInformation", func() error {
		_, err := client.AvailableWithdrawInformation(ctx, bithumb.AvailableWithdrawInformationRequest{
			Currency: "BTC",
			NetType:  "BTC",
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 가능 정보 조회 성공\n")
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-2. ListAllowedWithdrawAddresses
	testAPI("ListAllowedWithdrawAddresses", func() error {
		addresses, err := client.ListAllowedWithdrawAddresses(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 허용 주소 수: %d개\n", len(addresses))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-3. GetIndividualWithdraw
	testAPI("GetIndividualWithdraw", func() error {
		_, err := client.GetIndividualWithdraw(ctx, bithumb.GetIndividualWithdrawRequest{
			Currency: "KRW",
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 조회 성공\n")
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-4. ListWithdrawals
	testAPI("ListWithdrawals", func() error {
		withdrawals, err := client.ListWithdrawals(ctx, bithumb.ListWithdrawalsRequest{
			Currency: "BTC",
			Limit:    5,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 내역 수: %d개\n", len(withdrawals))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-5. WithdrawDigitalAsset (위험 - 스킵)
	skipAPI("WithdrawDigitalAsset", "실제 디지털 자산 출금 방지")

	// 6-6. WithdrawKrw (위험 - 스킵)
	skipAPI("WithdrawKrw", "실제 원화 출금 방지")

	// 6-7. ListKrwWithdrawals
	testAPI("ListKrwWithdrawals", func() error {
		withdrawals, err := client.ListKrwWithdrawals(ctx, bithumb.ListKrwWithdrawalsRequest{
			Limit: 5,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 원화 출금 내역 수: %d개\n", len(withdrawals))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 7. Order API (5개)
	// ============================================================
	fmt.Println("\n📌 [Order API] 주문 관련 API 테스트")

	var orderID string // 주문 취소 테스트용

	// 7-1. AvailableOrderInformation
	skipAPI("AvailableOrderInformation", "Bithumb v2 API 미지원")
	time.Sleep(100 * time.Millisecond)

	// 현재가 조회 (주문 테스트용)
	tickers, err := client.CurrentPriceInformation(ctx, "KRW-BTC")
	if err != nil {
		log.Printf("❌ 현재가 조회 실패: %v", err)
	}
	var currentPrice int
	if len(tickers) > 0 {
		currentPrice = tickers[0].TradePrice
		fmt.Printf("   📊 현재 BTC 가격: %d원\n", currentPrice)
	}

	// 7-2. PlaceOrder (현재가 -10% 지정가 매수 주문)
	if currentPrice > 0 {
		testAPI("PlaceOrder", func() error {
			// 현재가의 90%로 주문가 설정 (호가 단위: 1000원)
			orderPrice := int(float64(currentPrice)*0.9) / 1000 * 1000
			targetAmount := 6000.0 // 최소 주문 금액 (5,000원 이상)
			volume := targetAmount / float64(orderPrice)

			// 최소 주문 수량 보장
			if volume < 0.0001 {
				volume = 0.0001
			}

			fmt.Printf("   📝 주문 요청: %.6f BTC @ %d원 (총 약 %.0f원)\n", volume, orderPrice, volume*float64(orderPrice))

			order, err := client.PlaceOrder(ctx, bithumb.PlaceOrderRequest{
				Market:    "KRW-BTC",
				Side:      "bid",
				OrderType: "limit",
				Price:     strconv.Itoa(orderPrice),
				Volume:    fmt.Sprintf("%.6f", volume),
			})
			if err != nil {
				return err
			}
			orderID = order.OrderId
			fmt.Printf("   ✅ 주문 생성 성공! OrderID: %s\n", orderID)
			return nil
		})
		time.Sleep(500 * time.Millisecond)
	} else {
		skipAPI("PlaceOrder", "현재가 조회 실패")
	}

	// 7-3. GetIndividualOrder
	skipAPI("GetIndividualOrder", "Bithumb v2 API 미지원")

	// 7-4. ListOrders
	skipAPI("ListOrders", "Bithumb v2 API 미지원")
	time.Sleep(100 * time.Millisecond)

	// 7-5. CancelOrderRequest
	if orderID != "" {
		testAPI("CancelOrderRequest", func() error {
			order, err := client.CancelOrderRequest(ctx, orderID)
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 주문 취소 성공! OrderID: %s\n", order.OrderId)
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("CancelOrderRequest", "주문 OrderID 없음")
	}

	// ============================================================
	// 8. TWAP API (3개)
	// ============================================================
	fmt.Println("\n📌 [TWAP API] TWAP 주문 관련 API 테스트")

	// 8-1. TwapOrderRequest (위험 - 스킵)
	skipAPI("TwapOrderRequest", "실제 TWAP 주문 방지")

	// 8-2. CancelTwapOrder (위험 - 스킵)
	skipAPI("CancelTwapOrder", "실제 TWAP 주문 취소 방지")

	// 8-3. ListTwapOrders
	skipAPI("ListTwapOrders", "Bithumb API 미지원")
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 결과 출력
	// ============================================================
	fmt.Println("\n============================================")
	fmt.Println("   테스트 결과 요약")
	fmt.Println("============================================")
	fmt.Printf("   총 테스트: %d개\n", result.Total)
	fmt.Printf("   ✅ 성공: %d개\n", result.Passed)
	fmt.Printf("   ❌ 실패: %d개\n", result.Failed)
	fmt.Printf("   ⏭️  스킵: %d개\n", result.Skipped)
	fmt.Println("============================================")

	if result.Failed > 0 {
		os.Exit(1)
	}
}

func testAPI(name string, fn func() error) {
	result.Total++
	fmt.Printf("   [%d] %s... ", result.Total, name)
	start := time.Now()

	err := fn()
	elapsed := time.Since(start)

	if err != nil {
		result.Failed++
		fmt.Printf("      ❌ 실패 (%v) [%v]\n", err, elapsed)
	} else {
		result.Passed++
		fmt.Printf("      ✅ 완료 [%v]\n", elapsed)
	}
}

func skipAPI(name, reason string) {
	result.Total++
	result.Skipped++
	fmt.Printf("   [%d] %s... ⏭️  스킵 (%s)\n", result.Total, name, reason)
}
