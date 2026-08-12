package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/DevNewbie1826/krex/pkg/upbit"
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

	accessKey := os.Getenv("UPBIT_ACCESS_KEY")
	secretKey := os.Getenv("UPBIT_SECRET_KEY")

	if accessKey == "" || secretKey == "" {
		log.Fatal("❌ UPBIT_ACCESS_KEY 또는 UPBIT_SECRET_KEY가 설정되지 않았습니다")
	}

	// 클라이언트 초기화
	client := upbit.NewClient(accessKey, secretKey)
	ctx := context.Background()

	fmt.Println("============================================")
	fmt.Println("   Upbit API 검증 테스트 시작")
	fmt.Println("============================================")
	fmt.Println()

	// ============================================================
	// 1. Account API (2개)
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

	// 2-1. ListTradingPairs
	testAPI("ListTradingPairs", func() error {
		pairs, err := client.ListTradingPairs(ctx, &upbit.ListTradingPairsRequest{IsDetails: true})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 페어 수: %d개\n", len(pairs))
		for i, p := range pairs {
			if i >= 3 {
				fmt.Printf("   ... 그 외 %d개\n", len(pairs)-3)
				break
			}
			fmt.Printf("      - %s: %s\n", p.Market, p.KoreanName)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-2. ListTickers
	testAPI("ListTickers", func() error {
		tickers, err := client.ListTickers(ctx, &upbit.ListTickersRequest{Markets: "KRW-BTC,KRW-ETH"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 티커 수: %d개\n", len(tickers))
		for _, t := range tickers {
			fmt.Printf("      - %s: %.0f원\n", t.Market, t.TradePrice)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-3. ListQuoteTickers
	testAPI("ListQuoteTickers", func() error {
		tickers, err := client.ListQuoteTickers(ctx, &upbit.ListQuoteTickersRequest{QuoteCurrencies: "KRW"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ KRW 마켓 티커 수: %d개\n", len(tickers))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-4. ListOrderbooks
	testAPI("ListOrderbooks", func() error {
		orderbooks, err := client.ListOrderbooks(ctx, &upbit.ListOrderbooksRequest{Markets: "KRW-BTC"})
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

	// 2-5. ListOrderbookInstruments
	testAPI("ListOrderbookInstruments", func() error {
		instruments, err := client.ListOrderbookInstruments(ctx, &upbit.ListOrderbookInstrumentsRequest{Markets: "KRW-BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 호가 정책 수: %d개\n", len(instruments))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 2-6. RecentTradesHistory
	testAPI("RecentTradesHistory", func() error {
		trades, err := client.RecentTradesHistory(ctx, &upbit.RecentTradesHistoryRequest{Market: "KRW-BTC", Count: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 체결 내역 수: %d개\n", len(trades))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 3. Candle API (6개)
	// ============================================================
	fmt.Println("\n📌 [Candle API] 캔들 관련 API 테스트")

	// 3-1. ListCandlesSeconds
	testAPI("ListCandlesSeconds", func() error {
		candles, err := client.ListCandlesSeconds(ctx, &upbit.ListCandlesSecondsRequest{Market: "KRW-BTC", Count: 3})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 초봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-2. ListCandlesMinutes
	testAPI("ListCandlesMinutes", func() error {
		candles, err := client.ListCandlesMinutes(ctx, &upbit.ListCandlesMinutesRequest{Unit: 15, Market: "KRW-BTC", Count: 3})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 분봉(15분) 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-3. ListCandlesDays
	testAPI("ListCandlesDays", func() error {
		candles, err := client.ListCandlesDays(ctx, &upbit.ListCandlesDaysRequest{Market: "KRW-BTC", Count: 3})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 일봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-4. ListCandlesWeeks
	testAPI("ListCandlesWeeks", func() error {
		candles, err := client.ListCandlesWeeks(ctx, &upbit.ListCandlesWeeksRequest{Market: "KRW-BTC", Count: 3})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 주봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-5. ListCandlesMonths
	testAPI("ListCandlesMonths", func() error {
		candles, err := client.ListCandlesMonths(ctx, &upbit.ListCandlesMonthsRequest{Market: "KRW-BTC", Count: 3})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 월봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 3-6. ListCandlesYears
	testAPI("ListCandlesYears", func() error {
		candles, err := client.ListCandlesYears(ctx, &upbit.ListCandlesYearsRequest{Market: "KRW-BTC", Count: 3})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 연봉 수: %d개\n", len(candles))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 4. Status API (2개)
	// ============================================================
	fmt.Println("\n📌 [Status API] 상태 관련 API 테스트")

	// 4-1. GetServiceStatus
	testAPI("GetServiceStatus", func() error {
		statuses, err := client.GetServiceStatus(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 서비스 상태 수: %d개\n", len(statuses))
		for i, s := range statuses {
			if i >= 3 {
				break
			}
			fmt.Printf("      - %s: %s\n", s.Currency, s.WalletState)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 4-2. ListApiKeys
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

	// 5-1. GetDepositChance
	testAPI("GetDepositChance", func() error {
		chance, err := client.GetDepositChance(ctx, &upbit.GetDepositChanceRequest{Currency: "BTC", NetType: "BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 가능 여부: %v\n", chance.IsDepositPossible)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-2. GetDeposit
	testAPI("GetDeposit", func() error {
		// UUID 없이 호출 (최근 입금 조회)
		_, err := client.GetDeposit(ctx, &upbit.GetDepositRequest{Currency: "BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 조회 성공\n")
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-3. ListDeposits
	testAPI("ListDeposits", func() error {
		deposits, err := client.ListDeposits(ctx, &upbit.ListDepositsRequest{Currency: "BTC", Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 내역 수: %d개\n", len(deposits))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-4. GetDepositAddress
	testAPI("GetDepositAddress", func() error {
		addr, err := client.GetDepositAddress(ctx, &upbit.GetDepositAddressRequest{Currency: "BTC", NetType: "BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 주소: %s\n", addr.DepositAddress)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-5. ListDepositAddresses
	testAPI("ListDepositAddresses", func() error {
		addresses, err := client.ListDepositAddresses(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 주소 수: %d개\n", len(addresses))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 5-6. CreateDepositAddress (위험 - 스킵)
	skipAPI("CreateDepositAddress", "실제 입금 주소 생성 방지")

	// 5-7. DepositKrw (위험 - 스킵)
	skipAPI("DepositKrw", "실제 원화 입금 방지")

	// ============================================================
	// 6. Withdrawal API (7개)
	// ============================================================
	fmt.Println("\n📌 [Withdrawal API] 출금 관련 API 테스트")

	// 6-1. GetWithdrawalChance
	testAPI("GetWithdrawalChance", func() error {
		chance, err := client.GetWithdrawalChance(ctx, &upbit.GetWithdrawalChanceRequest{Currency: "BTC", NetType: "BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 가능 정보 조회 성공\n")
		_ = chance
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-2. GetWithdrawal
	testAPI("GetWithdrawal", func() error {
		_, err := client.GetWithdrawal(ctx, &upbit.GetWithdrawalRequest{Currency: "KRW"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 조회 성공\n")
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-3. ListWithdrawals
	testAPI("ListWithdrawals", func() error {
		withdrawals, err := client.ListWithdrawals(ctx, &upbit.ListWithdrawalsRequest{Currency: "KRW", Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 내역 수: %d개\n", len(withdrawals))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-4. ListWithdrawalAddresses
	testAPI("ListWithdrawalAddresses", func() error {
		addresses, err := client.ListWithdrawalAddresses(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 허용 주소 수: %d개\n", len(addresses))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 6-5. CancelWithdrawal (위험 - 스킵)
	skipAPI("CancelWithdrawal", "실제 출금 취소 방지")

	// 6-6. Withdraw (위험 - 스킵)
	skipAPI("Withdraw", "실제 디지털 자산 출금 방지")

	// 6-7. WithdrawKrw (위험 - 스킵)
	skipAPI("WithdrawKrw", "실제 원화 출금 방지")

	// ============================================================
	// 7. Order API (11개)
	// ============================================================
	fmt.Println("\n📌 [Order API] 주문 관련 API 테스트")

	var orderUUID string // 주문 취소 테스트용

	// 7-1. GetOrderChance
	testAPI("GetOrderChance", func() error {
		chance, err := client.GetOrderChance(ctx, &upbit.GetOrderChanceRequest{Market: "KRW-BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 매수 수수료: %s, 매도 수수료: %s\n", chance.BidFee, chance.AskFee)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 현재가 조회 (주문 테스트용)
	tickers, err := client.ListTickers(ctx, &upbit.ListTickersRequest{Markets: "KRW-BTC"})
	if err != nil {
		log.Printf("❌ 현재가 조회 실패: %v", err)
	}
	var currentPrice float64
	if len(tickers) > 0 {
		currentPrice = tickers[0].TradePrice
		fmt.Printf("   📊 현재 BTC 가격: %.0f원\n", currentPrice)
	}

	// 7-2. NewOrder (현재가 -10% 지정가 매수 주문, 약 10000원)
	if currentPrice > 0 {
		testAPI("NewOrder", func() error {
			orderPrice := int(currentPrice*0.9) / 1000 * 1000
			targetAmount := 10000.0
			volume := targetAmount / float64(orderPrice)

			if volume < 0.0001 {
				volume = 0.0001
			}

			fmt.Printf("   📝 주문 요청: %.6f BTC @ %d원 (총 약 %.0f원)\n", volume, orderPrice, volume*float64(orderPrice))

			order, err := client.NewOrder(ctx, &upbit.NewOrderRequest{
				Market:  "KRW-BTC",
				Side:    "bid",
				OrdType: "limit",
				Price:   strconv.Itoa(orderPrice),
				Volume:  fmt.Sprintf("%.6f", volume),
			})
			if err != nil {
				return err
			}
			orderUUID = order.Uuid
			fmt.Printf("   ✅ 주문 생성 성공! UUID: %s\n", orderUUID)
			return nil
		})
		time.Sleep(500 * time.Millisecond)
	} else {
		skipAPI("NewOrder", "현재가 조회 실패")
	}

	// 7-3. CancelAndNewOrder
	if orderUUID != "" {
		testAPI("CancelAndNewOrder", func() error {
			orderPrice := int(currentPrice*0.9) / 1000 * 1000
			newPrice := orderPrice - 1000
			volume := 10000.0 / float64(newPrice)

			fmt.Printf("   📝 취소 후 재주문: %.6f BTC @ %d원\n", volume, newPrice)

			result, err := client.CancelAndNewOrder(ctx, &upbit.CancelAndNewOrderRequest{
				PrevOrderUuid: orderUUID,
				NewOrdType:    "limit",
				NewPrice:      strconv.Itoa(newPrice),
				NewVolume:     fmt.Sprintf("%.6f", volume),
			})
			if err != nil {
				return err
			}
			orderUUID = result.NewOrderUuid
			fmt.Printf("   ✅ 취소 후 재주문 성공! 새 UUID: %s\n", orderUUID)
			return nil
		})
		time.Sleep(500 * time.Millisecond)
	} else {
		skipAPI("CancelAndNewOrder", "주문 UUID 없음")
	}

	// 7-4. GetOrder
	if orderUUID != "" {
		testAPI("GetOrder", func() error {
			order, err := client.GetOrder(ctx, &upbit.GetOrderRequest{Uuid: orderUUID})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 주문 조회 성공! 상태: %s\n", order.State)
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("GetOrder", "주문 UUID 없음")
	}

	// 7-4. ListOrdersByIds
	if orderUUID != "" {
		testAPI("ListOrdersByIds", func() error {
			orders, err := client.ListOrdersByIds(ctx, &upbit.ListOrdersByIdsRequest{Uuids: []string{orderUUID}})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 주문 목록 조회 성공! 수: %d개\n", len(orders))
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("ListOrdersByIds", "주문 UUID 없음")
	}

	// 7-5. ListOpenOrders
	testAPI("ListOpenOrders", func() error {
		orders, err := client.ListOpenOrders(ctx, &upbit.ListOpenOrdersRequest{Market: "KRW-BTC", Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 미체결 주문 수: %d개\n", len(orders))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 7-6. ListClosedOrders
	testAPI("ListClosedOrders", func() error {
		orders, err := client.ListClosedOrders(ctx, &upbit.ListClosedOrdersRequest{Market: "KRW-BTC", Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 체결 완료 주문 수: %d개\n", len(orders))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 7-7. TestOrder
	if len(tickers) > 0 {
		testAPI("TestOrder", func() error {
			currentPrice := tickers[0].TradePrice
			testPrice := int(currentPrice*0.9) / 1000 * 1000
			testVolume := 6000.0 / float64(testPrice)
			if testVolume < 0.0001 {
				testVolume = 0.0001
			}

			order, err := client.TestOrder(ctx, &upbit.TestOrderRequest{
				Market:  "KRW-BTC",
				Side:    "bid",
				OrdType: "limit",
				Price:   strconv.Itoa(testPrice),
				Volume:  fmt.Sprintf("%.6f", testVolume),
			})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 테스트 주문 성공! UUID: %s\n", order.Uuid)
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("TestOrder", "현재가 조회 실패")
	}

	// 7-8. CancelOrder
	if orderUUID != "" {
		testAPI("CancelOrder", func() error {
			order, err := client.CancelOrder(ctx, &upbit.CancelOrderRequest{Uuid: orderUUID})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 주문 취소 성공! 상태: %s\n", order.State)
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("CancelOrder", "주문 UUID 없음")
	}

	// 7-10. CancelOrdersByIds (주문 2개 생성 후 일괄 취소)
	if currentPrice > 0 {
		var uuids []string
		orderPrice := int(currentPrice*0.9) / 1000 * 1000
		volume := 10000.0 / float64(orderPrice)

		for i := 0; i < 2; i++ {
			order, err := client.NewOrder(ctx, &upbit.NewOrderRequest{
				Market:  "KRW-BTC",
				Side:    "bid",
				OrdType: "limit",
				Price:   strconv.Itoa(orderPrice),
				Volume:  fmt.Sprintf("%.6f", volume),
			})
			if err == nil {
				uuids = append(uuids, order.Uuid)
			}
			time.Sleep(200 * time.Millisecond)
		}

		if len(uuids) > 0 {
			testAPI("CancelOrdersByIds", func() error {
				fmt.Printf("   📝 %d개 주문 일괄 취소 요청\n", len(uuids))
				result, err := client.CancelOrdersByIds(ctx, &upbit.CancelOrdersByIdsRequest{Uuids: uuids})
				if err != nil {
					return err
				}
				fmt.Printf("   ✅ 결과: success=%v, failed=%v\n", result.Success, result.Failed)
				return nil
			})
			time.Sleep(100 * time.Millisecond)
		} else {
			skipAPI("CancelOrdersByIds", "주문 생성 실패")
		}
	} else {
		skipAPI("CancelOrdersByIds", "현재가 조회 실패")
	}

	// 7-11. BatchCancelOrders (주문 1개 생성 후 조건 일괄 취소)
	if currentPrice > 0 {
		orderPrice := int(currentPrice*0.9) / 1000 * 1000
		volume := 10000.0 / float64(orderPrice)

		_, _ = client.NewOrder(ctx, &upbit.NewOrderRequest{
			Market:  "KRW-BTC",
			Side:    "bid",
			OrdType: "limit",
			Price:   strconv.Itoa(orderPrice),
			Volume:  fmt.Sprintf("%.6f", volume),
		})
		time.Sleep(200 * time.Millisecond)

		testAPI("BatchCancelOrders", func() error {
			fmt.Printf("   📝 KRW 마켓 매수 주문 일괄 취소 요청\n")
			result, err := client.BatchCancelOrders(ctx, &upbit.BatchCancelOrdersRequest{
				QuoteCurrencies: "KRW",
				CancelSide:      "bid",
				Count:           5,
			})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 결과: success=%v, failed=%v\n", result.Success, result.Failed)
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("BatchCancelOrders", "현재가 조회 실패")
	}

	// ============================================================
	// 8. TravelRule API (3개)
	// ============================================================
	fmt.Println("\n📌 [TravelRule API] 트래블룰 관련 API 테스트")

	// 8-1. ListTravelruleVasps
	testAPI("ListTravelruleVasps", func() error {
		vasps, err := client.ListTravelruleVasps(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ VASP 수: %d개\n", len(vasps))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 8-2. VerifyTravelruleByTxid (실제 데이터 필요 - 스킵)
	skipAPI("VerifyTravelruleByTxid", "실제 입금 TxID 필요")

	// 8-3. VerifyTravelruleByUuid (실제 데이터 필요 - 스킵)
	skipAPI("VerifyTravelruleByUuid", "실제 입금 UUID 필요")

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
