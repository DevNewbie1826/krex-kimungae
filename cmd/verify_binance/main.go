package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/joho/godotenv"
)

const testSymbol = "BTCUSDT"

func main() {
	// .env 파일 로드
	err := godotenv.Load()
	if err != nil {
		log.Printf("⚠️  .env 파일 로드 실패: %v (환경변수 사용)", err)
	}

	apiKey := os.Getenv("BINANCE_API_KEY")
	secretKey := os.Getenv("BINANCE_SECRET_KEY")

	if apiKey == "" || secretKey == "" {
		log.Fatal("❌ BINANCE_API_KEY 또는 BINANCE_SECRET_KEY가 설정되지 않았습니다")
	}

	// 클라이언트 초기화
	client := binance.NewClient(apiKey, secretKey)
	ctx := context.Background()

	fmt.Println("============================================")
	fmt.Println("   Binance API 검증 테스트 시작")
	fmt.Println("============================================")
	fmt.Println()

	// ============================================================
	// 0. 시각 동기화 (서명 요청의 전제조건)
	// ============================================================
	fmt.Println("📌 [Time] 서버 시각 동기화")
	testAPI("SyncTime", func() error {
		serverTime, err := client.SyncTime(ctx)
		if err != nil {
			return err
		}
		drift := time.Since(time.UnixMilli(serverTime))
		fmt.Printf("   ✅ 서버 시각: %s (지연 %v)\n",
			time.UnixMilli(serverTime).Format(time.RFC3339), drift.Round(time.Millisecond))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 1. Status API
	// ============================================================
	fmt.Println("\n📌 [Status API] 상태 관련 API 테스트")

	testAPI("GetServiceStatus", func() error {
		status, err := client.GetServiceStatus(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 시스템 상태: %d (0=정상)\n", status.Status)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListApiKeys", func() error {
		perms, err := client.ListApiKeys(ctx)
		if err != nil {
			return err
		}
		for _, p := range perms {
			fmt.Printf("   ✅ 읽기=%v 거래=%v 출금=%v IP제한=%v\n",
				p.EnableReading, p.EnableSpotAndMarginTrading, p.EnableWithdrawals, p.IPRestrict)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 2. Account API
	// ============================================================
	fmt.Println("\n📌 [Account API] 계좌 관련 API 테스트")

	testAPI("GetAccountInfo", func() error {
		info, err := client.GetAccountInfo(ctx, &binance.GetAccountInfoRequest{OmitZeroBalances: true})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 계정 유형: %s, 거래 가능: %v, 보유 자산: %d개\n",
			info.AccountType, info.CanTrade, len(info.Balances))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("GetAccounts", func() error {
		accounts, err := client.GetAccounts(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 잔고 수: %d개\n", len(accounts))
		for i, acc := range accounts {
			if i >= 3 {
				fmt.Printf("      ... 그 외 %d개\n", len(accounts)-3)
				break
			}
			fmt.Printf("      - %s: free=%s locked=%s\n", acc.Asset, acc.Free, acc.Locked)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("GetCommission", func() error {
		commission, err := client.GetCommission(ctx, testSymbol)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ %s 표준 수수료: maker=%s taker=%s buyer=%s seller=%s\n",
			testSymbol,
			commission.StandardCommission.Maker, commission.StandardCommission.Taker,
			commission.StandardCommission.Buyer, commission.StandardCommission.Seller)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 3. Market API (공개 - 서명 불필요)
	// ============================================================
	fmt.Println("\n📌 [Market API] 마켓 관련 API 테스트")

	testAPI("ListTradingPairs", func() error {
		pairs, err := client.ListTradingPairs(ctx, &binance.ListTradingPairsRequest{Symbol: testSymbol})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 페어 수: %d개\n", len(pairs))
		for _, p := range pairs {
			fmt.Printf("      - %s: %s/%s (%s)\n", p.Symbol, p.BaseAsset, p.QuoteAsset, p.Status)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListSymbolRules", func() error {
		rules, err := client.ListSymbolRules(ctx, []string{testSymbol})
		if err != nil {
			return err
		}
		for _, r := range rules {
			fmt.Printf("      - %s: tickSize=%s stepSize=%s minNotional=%s\n",
				r.Symbol, r.TickSize, r.StepSize, r.MinNotional)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 선물(fapi)은 별도 클라이언트를 씁니다. 공개 엔드포인트라 키가 필요 없습니다.
	futuresClient := binance.NewFuturesClient("", "")

	testAPI("Futures GetExchangeInfo", func() error {
		info, err := futuresClient.GetExchangeInfo(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 선물 심볼: %d개 (자산 %d개, %s)\n", len(info.Symbols), len(info.Assets), info.FuturesType)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("Futures ListPerpetuals", func() error {
		perpetuals, err := futuresClient.ListPerpetuals(ctx)
		if err != nil {
			return err
		}
		trading := 0
		for _, p := range perpetuals {
			if p.Status == binance.FuturesStatusTrading {
				trading++
			}
		}
		fmt.Printf("   ✅ 무기한 선물: %d개 (거래 중 %d개)\n", len(perpetuals), trading)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListTickers", func() error {
		tickers, err := client.ListTickers(ctx, &binance.ListTickersRequest{Symbols: []string{testSymbol, "ETHUSDT"}})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 티커 수: %d개\n", len(tickers))
		for _, tk := range tickers {
			fmt.Printf("      - %s: %s (변동률 %s%%)\n", tk.Symbol, tk.LastPrice, tk.PriceChangePercent)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListPrices", func() error {
		prices, err := client.ListPrices(ctx, &binance.ListTickersRequest{Symbol: testSymbol})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 가격 수: %d개\n", len(prices))
		for _, p := range prices {
			fmt.Printf("      - %s: %s\n", p.Symbol, p.Price)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("GetAvgPrice", func() error {
		avg, err := client.GetAvgPrice(ctx, testSymbol)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ %s 평균가: %s (최근 %d분)\n", testSymbol, avg.Price, avg.Mins)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListOrderbooks", func() error {
		books, err := client.ListOrderbooks(ctx, &binance.ListOrderbooksRequest{
			Symbols: []string{testSymbol}, Limit: 5,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 호가 수: %d개\n", len(books))
		if len(books) > 0 {
			book := books[0]
			fmt.Printf("      - %s: 매수 %d단 / 매도 %d단\n", book.Symbol, len(book.Bids), len(book.Asks))
			if len(book.Bids) > 0 && len(book.Asks) > 0 {
				fmt.Printf("      - 최우선: 매수 %s / 매도 %s\n", book.Bids[0].Price, book.Asks[0].Price)
			}
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("RecentTradesHistory", func() error {
		trades, err := client.RecentTradesHistory(ctx, &binance.RecentTradesHistoryRequest{Symbol: testSymbol, Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 체결 내역 수: %d개\n", len(trades))
		for _, tr := range trades {
			fmt.Printf("      - %d %s @ %s\n", tr.ID, tr.Qty, tr.Price)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 4. Candle API
	// ============================================================
	fmt.Println("\n📌 [Candle API] 캔들 관련 API 테스트")

	testAPI("ListCandles", func() error {
		candles, err := client.ListCandles(ctx, &binance.ListCandlesRequest{
			Symbol: testSymbol, Interval: binance.Interval1h, Limit: 3,
		})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 1시간봉 수: %d개\n", len(candles))
		for _, c := range candles {
			fmt.Printf("      - %s: 시가 %s / 종가 %s / 거래량 %s\n",
				time.UnixMilli(c.OpenTime).Format("01-02 15:04"), c.Open, c.Close, c.Volume)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// ============================================================
	// 5. Order API (조회는 안전, 생성/취소는 실제 주문이므로 게이트)
	// ============================================================
	fmt.Println("\n📌 [Order API] 주문 관련 API 테스트")

	testAPI("GetOrderChance", func() error {
		chance, err := client.GetOrderChance(ctx, &binance.GetOrderChanceRequest{Symbol: testSymbol})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ %s 수수료: maker=%s taker=%s / tickSize=%s stepSize=%s minNotional=%s\n",
			chance.Symbol, chance.MakerFee, chance.TakerFee,
			chance.Rules.TickSize, chance.Rules.StepSize, chance.Rules.MinNotional)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListOpenOrders", func() error {
		orders, err := client.ListOpenOrders(ctx, &binance.ListOpenOrdersRequest{Symbol: testSymbol})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 미체결 주문 수: %d개\n", len(orders))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListClosedOrders", func() error {
		orders, err := client.ListClosedOrders(ctx, &binance.ListClosedOrdersRequest{Symbol: testSymbol, Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 종료된 주문 수: %d개\n", len(orders))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListMyTrades", func() error {
		trades, err := client.ListMyTrades(ctx, &binance.ListMyTradesRequest{Symbol: testSymbol, Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 내 체결 내역 수: %d개\n", len(trades))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// TestOrder 는 실제 주문을 만들지 않습니다(검증만). 안전하므로 항상 실행합니다.
	testAPI("TestOrder (/order/test)", func() error {
		res, err := client.TestOrder(ctx, &binance.NewOrderRequest{
			Symbol:      testSymbol,
			Side:        binance.SideBuy,
			Type:        binance.OrderTypeLimit,
			TimeInForce: binance.TimeInForceGTC,
			Quantity:    "0.00000001", // 거래소 필터 미달 → 서버가 거부하면 검증은 성공한 것
			Price:       "1",
		})
		if err != nil {
			if binance.IsCode(err, -1013) || binance.IsCode(err, -2010) {
				fmt.Printf("   ✅ 주문 검증 동작 확인 (필터 거부: %v)\n", err)
				return nil
			}
			return err
		}
		fmt.Printf("   ✅ 주문 검증 통과: %+v\n", res)
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// 실제 주문 생성/취소는 자금이 움직이지 않아도 주문이 걸리므로 명시적 옵트인.
	if os.Getenv("LIVE_ORDER_TEST") == "YES" {
		var placedOrderID int64

		testAPI("NewOrder (실주문)", func() error {
			res, err := client.NewOrder(ctx, &binance.NewOrderRequest{
				Symbol:           testSymbol,
				Side:             binance.SideBuy,
				Type:             binance.OrderTypeLimitMaker,
				Quantity:         "0.00001",
				Price:            priceWellBelowMarket(ctx, client),
				NewClientOrderID: fmt.Sprintf("krex-verify-%d", time.Now().UnixMilli()),
			})
			if err != nil {
				return err
			}
			placedOrderID = res.OrderID
			fmt.Printf("   ✅ 주문 생성: orderId=%d status=%s\n", res.OrderID, res.Status)
			return nil
		})
		time.Sleep(500 * time.Millisecond)

		testAPI("GetOrder", func() error {
			if placedOrderID == 0 {
				return fmt.Errorf("생성된 주문이 없습니다")
			}
			order, err := client.GetOrder(ctx, &binance.GetOrderRequest{Symbol: testSymbol, OrderID: placedOrderID})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 주문 조회: orderId=%d status=%s executedQty=%s\n",
				order.OrderID, order.Status, order.ExecutedQty)
			return nil
		})
		time.Sleep(500 * time.Millisecond)

		testAPI("CancelOrder", func() error {
			if placedOrderID == 0 {
				return fmt.Errorf("취소할 주문이 없습니다")
			}
			order, err := client.CancelOrder(ctx, &binance.CancelOrderRequest{
				Symbol: testSymbol, OrderID: placedOrderID,
			})
			if err != nil {
				return err
			}
			fmt.Printf("   ✅ 주문 취소: orderId=%d status=%s\n", order.OrderID, order.Status)
			return nil
		})
		time.Sleep(100 * time.Millisecond)
	} else {
		skipAPI("NewOrder", "LIVE_ORDER_TEST != YES (실주문 방지)")
		skipAPI("GetOrder", "LIVE_ORDER_TEST != YES")
		skipAPI("CancelOrder", "LIVE_ORDER_TEST != YES")
		skipAPI("CancelAndNewOrder", "LIVE_ORDER_TEST != YES")
	}

	// ============================================================
	// 6. Deposit API
	// ============================================================
	fmt.Println("\n📌 [Deposit API] 입금 관련 API 테스트")

	testAPI("ListCoins", func() error {
		coins, err := client.ListCoins(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 자산 수: %d개\n", len(coins))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListWalletStatuses", func() error {
		statuses, err := client.ListWalletStatuses(ctx)
		if err != nil {
			return err
		}
		for i, st := range statuses {
			if i >= 3 {
				fmt.Printf("      ... 그 외 %d개\n", len(statuses)-3)
				break
			}
			fmt.Printf("      - %s(%s): 입금=%v 출금=%v\n", st.Coin, st.Network, st.DepositEnable, st.WithdrawEnable)
		}
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("GetDepositChance", func() error {
		info, err := client.GetDepositChance(ctx, &binance.GetDepositChanceRequest{Coin: "BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 가능: %v (네트워크 %d개)\n", info.IsDepositPossible, len(info.Networks))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListDepositAddresses", func() error {
		addresses, err := client.ListDepositAddresses(ctx, &binance.ListDepositAddressesRequest{Coin: "BTC"})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 주소 수: %d개\n", len(addresses))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListDeposits", func() error {
		deposits, err := client.ListDeposits(ctx, &binance.ListDepositsRequest{Coin: "BTC", Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 입금 내역 수: %d개\n", len(deposits))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// GetDepositAddress 는 주소가 없으면 새로 생성할 수 있으므로 조회만 합니다.
	skipAPI("GetDepositAddress", "주소 미생성 시 신규 생성 방지")

	// ============================================================
	// 7. Withdrawal API
	// ============================================================
	fmt.Println("\n📌 [Withdrawal API] 출금 관련 API 테스트")

	testAPI("ListWithdrawals", func() error {
		withdrawals, err := client.ListWithdrawals(ctx, &binance.ListWithdrawalsRequest{Coin: "BTC", Limit: 5})
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 내역 수: %d개\n", len(withdrawals))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("ListWithdrawalAddresses", func() error {
		addresses, err := client.ListWithdrawalAddresses(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("   ✅ 출금 주소 수: %d개\n", len(addresses))
		return nil
	})
	time.Sleep(100 * time.Millisecond)

	// Withdraw 는 자금이 실제로 이동하므로 이 도구로는 절대 실행하지 않습니다.
	skipAPI("Withdraw", "실제 출금 방지")
	skipAPI("CancelWithdrawal", "Binance 는 출금 취소 API 미제공")

	// ============================================================
	// 8. WebSocket (시세 스트림)
	// ============================================================
	fmt.Println("\n📌 [WebSocket] 시세 스트림 테스트")

	testAPI("MarketStream (combined)", func() error {
		return testMarketStream([]string{
			binance.TradeStream(testSymbol),
			binance.BookTickerStream(testSymbol),
		})
	})
	time.Sleep(100 * time.Millisecond)

	testAPI("UserDataStream.subscribe.signature", func() error {
		return testUserDataStream(client)
	})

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

// priceWellBelowMarket 은 체결되지 않을 만큼 낮은 매수 지정가를 만듭니다.
// (LIMIT_MAKER + 낮은 가격 → 즉시 체결 불가, 잔고 부족 영향 없음)
func priceWellBelowMarket(ctx context.Context, client *binance.Client) string {
	avg, err := client.GetAvgPrice(ctx, testSymbol)
	if err != nil {
		return "1"
	}

	price, err := strconv.ParseFloat(avg.Price, 64)
	if err != nil || price <= 0 {
		return "1"
	}

	return strconv.FormatFloat(price*0.5, 'f', 2, 64)
}
