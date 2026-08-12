// Command auth_check 는 키를 이용해 거래소 인증/서명을 실호출로 점검한다.
//
// 동작 모드:
//   - LIVE_ORDER_TEST != "YES"  → 읽기 전용(GetAccounts/GetDepositChance)만. 한 거래소만 설정해도 동작.
//   - LIVE_ORDER_TEST == "YES"  → 추가로 "6000원 한도 지정가 매수 주문 → 즉시 취소".
//     이 모드는 업비트/빗썸 양쪽 키(access+secret) 모두 필수(liveKeyGate).
//
// 원칙: "검증을 수행하지 못했으면 성공으로 보고하지 않는다." LIVE 모드의 모든 전제 조건
// (키 완전성, 조회 성공, 잔고 파싱/존재/충분/유한, 가격/수량 산정) 위반은 에러로 종료한다.
//
// 수량/총액 계산은 정수(satoshi, 1 BTC = 1e8 sat) 연산으로 부동소수 오차를 원천 제거한다.
//
//	sats = floor(targetSats / orderPrice);  notionalScaled = sats * orderPrice;  비교는 int64.
//
// 실주문 안전장치: 업비트 post_only(즉시체결 차단), 6000원 hard cap, 잔고 ≥ 6100,
// UUID/OrderID 즉시 출력, 취소는 sync+defer(둘 다 실패해야 비정상 종료).
// 취소 성공(동기/defer 모두)은 반드시 출력으로 확인한다.
//
// ⚠️ 체결/취소 실패 시 최대 6000원어치 BTC 가 매수될 수 있다.
// 키는 .env(또는 환경변수)에서 읽는다. .env 는 .gitignore 에 있어 커밋되지 않는다.
package main

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/DevNewbie1826/krex/pkg/bithumb"
	"github.com/DevNewbie1826/krex/pkg/upbit"
)

const (
	targetNotional = 6000.0                  // 거래소당 주문 총액(원) 상한(hard cap, 표시용)
	minNotional    = 5000.0                  // 거래소 최소 주문 금액(원, 표시용)
	balanceFloor   = 6100.0                  // LIVE 주문 허용 최소 KRW 잔고(6000 주문 + 수수료 마진)
	volPrecision   = 8                       // BTC 소수점 자리
	satPerBTC      = int64(100_000_000)      // 1 BTC = 1e8 satoshi
	targetSats     = int64(6000) * satPerBTC // 600,000,000,000 (6000원 × 1e8)
	minSats        = int64(5000) * satPerBTC // 500,000,000,000 (5000원 × 1e8)
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "❌ FATAL:", err)
		os.Exit(1)
	}
}

// liveKeyGate: LIVE 가 아니면 통과. LIVE 면 네 키(access/secret 쌍 양쪽) 모두 필수.
func liveKeyGate(live, uA, uS, bA, bS bool) error {
	if !live {
		return nil
	}
	if (uA != uS) || (bA != bS) {
		return fmt.Errorf("LIVE_ORDER_TEST=YES 인데 access/secret 중 하나만 설정됨 — 양쪽 모두 access+secret 쌍을 채우세요")
	}
	if !(uA && uS && bA && bS) {
		return fmt.Errorf("LIVE 모드는 업비트/빗썸 양쪽 키(access+secret) 모두 필수. 한 거래소만 있다면 LIVE_ORDER_TEST 를 끄고 읽기전용으로 실행(업비트 GetDepositChance 로 query_hash 서명 검증 가능)")
	}
	return nil
}

// shouldOrderScaled: notionalScaled(= notionalKRW × 1e8, 정수)이 허용범위 [minSats, targetSats] 안인지 판정(정수, 오차 없음).
func shouldOrderScaled(notionalScaled int64) bool {
	return notionalScaled >= minSats && notionalScaled <= targetSats
}

// canAfford: KRW 잔고가 LIVE 주문(balanceFloor)을 감당하는지 판정.
func canAfford(krw float64) bool {
	return krw >= balanceFloor
}

// formatSats: satoshi 수량을 BTC 문자열(8자리)로.
func formatSats(sats int64) string {
	return strconv.FormatFloat(float64(sats)/float64(satPerBTC), 'f', volPrecision, 64)
}

// planOrder: 현재가(원)로 안전한 지정가 매수 계획 산출. 정수(satoshi) 연산, HTTP 무의존.
// 시장가 90%(1000원 호가단위) 가격, 수량은 floor(targetSats/orderPrice) satoshi,
// notional 은 sats*orderPrice(정수)로 [5000,6000] 검증. 위반 시 에러(성공 스킵 아님).
func planOrder(currentPrice float64) (orderPrice int64, sats int64, notionalKRW float64, err error) {
	if currentPrice <= 0 {
		return 0, 0, 0, fmt.Errorf("현재가 %.0f ≤ 0 → LIVE 주문 불가", currentPrice)
	}
	orderPrice = int64(math.Round(currentPrice*0.9)) / 1000 * 1000 // 시장가 90%, 1000원 호가단위
	if orderPrice <= 0 {
		return 0, 0, 0, fmt.Errorf("산출된 주문가 %d 이하(현재가=%.0f) → LIVE 주문 불가", orderPrice, currentPrice)
	}
	sats = targetSats / orderPrice      // floor 정수 나눗셈(satoshi)
	notionalScaled := sats * orderPrice // = notionalKRW × 1e8 (정수; 오차 없음)
	if !shouldOrderScaled(notionalScaled) {
		return 0, 0, 0, fmt.Errorf("산출 주문총액 %.0f원이 허용범위(%.0f~%.0f원) 밖 → LIVE 주문 불가", float64(notionalScaled)/float64(satPerBTC), minNotional, targetNotional)
	}
	notionalKRW = float64(notionalScaled) / float64(satPerBTC)
	return orderPrice, sats, notionalKRW, nil
}

func run() error {
	loadDotEnv(".env")
	ctx := context.Background()
	live := os.Getenv("LIVE_ORDER_TEST") == "YES"

	if !live {
		fmt.Println("LIVE_ORDER_TEST != YES → 읽기 전용 검증만 실행 (실주문 안 함)")
	} else {
		fmt.Println("⚠️  LIVE_ORDER_TEST=YES → 양쪽 거래소 6000원 한도 지정가 매수 후 즉시 취소")
		fmt.Println("    (체결/취소 실패 시 최대 6000원어치 BTC 매수 가능; UUID/OrderID 즉시 출력)")
	}
	if err := liveKeyGate(live,
		os.Getenv("UPBIT_ACCESS_KEY") != "", os.Getenv("UPBIT_SECRET_KEY") != "",
		os.Getenv("BITHUMB_ACCESS_KEY") != "", os.Getenv("BITHUMB_SECRET_KEY") != "",
	); err != nil {
		return err
	}

	// ---------------- Upbit ----------------
	if ak, sk := os.Getenv("UPBIT_ACCESS_KEY"), os.Getenv("UPBIT_SECRET_KEY"); ak != "" && sk != "" {
		c := upbit.NewClient(ak, sk)
		fmt.Println("\n=== 업비트 ===")
		accs, err := c.GetAccounts(ctx) // 파라미터 없음 → query_hash 아님, 기본 인증만
		fmt.Printf("[GetAccounts] err=%v 잔고수=%d\n", err, len(accs))
		if err != nil {
			if live {
				return fmt.Errorf("업비트 GetAccounts 실패 → LIVE 주문 중단: %w", err)
			}
		} else {
			chance, cerr := c.GetDepositChance(ctx, &upbit.GetDepositChanceRequest{Currency: "BTC", NetType: "BTC"})
			fmt.Printf("[GetDepositChance] err=%v  (query_hash 서명)\n", cerr)
			if chance != nil {
				fmt.Printf("  minimum_deposit_amount=%q  (A-1 string/number 유연 디코딩)\n", chance.MinimumDepositAmount)
			}
			if live {
				if cerr != nil {
					return fmt.Errorf("업비트 GetDepositChance(query_hash) 실패 → LIVE 주문 중단: %w", cerr)
				}
				krw, perr := findKrwUpbit(accs)
				if perr != nil {
					return fmt.Errorf("업비트 잔고 확인 실패 → LIVE 주문 중단: %w", perr)
				}
				fmt.Printf("  KRW 주문가능잔고=%.0f원\n", krw)
				if !canAfford(krw) {
					return fmt.Errorf("업비트 KRW 잔고 %.0f원 < %.0f원(주문+수수료 마진) → LIVE 주문 불가. 입금 후 재실행", krw, balanceFloor)
				}
				if err := testUpbitOrder(ctx, c); err != nil {
					return err
				}
			}
		}
	}

	// ---------------- Bithumb ----------------
	if ak, sk := os.Getenv("BITHUMB_ACCESS_KEY"), os.Getenv("BITHUMB_SECRET_KEY"); ak != "" && sk != "" {
		c := bithumb.NewClient(ak, sk)
		fmt.Println("\n=== 빗썸 ===")
		accs, err := c.GetAccounts(ctx)
		fmt.Printf("[GetAccounts] err=%v 잔고수=%d\n", err, len(accs))
		if err != nil {
			if live {
				return fmt.Errorf("빗썸 GetAccounts 실패 → LIVE 주문 중단: %w", err)
			}
		} else if live {
			krw, perr := findKrwBithumb(accs)
			if perr != nil {
				return fmt.Errorf("빗썸 잔고 확인 실패 → LIVE 주문 중단: %w", perr)
			}
			fmt.Printf("  KRW 주문가능잔고=%.0f원\n", krw)
			if !canAfford(krw) {
				return fmt.Errorf("빗썸 KRW 잔고 %.0f원 < %.0f원(주문+수수료 마진) → LIVE 주문 불가. 입금 후 재실행", krw, balanceFloor)
			}
			if err := testBithumbOrder(ctx, c); err != nil {
				return err
			}
		}
	}

	if !live {
		fmt.Println("\n실주문(양쪽 6000원 매수→취소)까지 하려면: LIVE_ORDER_TEST=YES 로 실행(네 키 모두 필수)")
	}
	return nil
}

// findKrwUpbit: KRW 주문가능잔고 반환. 파싱 실패/미존재/NaN/Inf 시 에러(0으로 뭉개지 않음).
func findKrwUpbit(accs []upbit.UnitCurrency) (float64, error) {
	for _, a := range accs {
		if a.Currency == "KRW" {
			v, err := strconv.ParseFloat(a.Balance, 64)
			if err != nil {
				return 0, fmt.Errorf("KRW 잔고 파싱 실패 %q: %w", a.Balance, err)
			}
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, fmt.Errorf("KRW 잔고가 유효 숫자 아님 %q", a.Balance)
			}
			return v, nil
		}
	}
	return 0, fmt.Errorf("KRW 계좌를 찾을 수 없음")
}

func findKrwBithumb(accs bithumb.AccountsResponse) (float64, error) {
	for _, a := range accs {
		if a.Currency == "KRW" {
			v, err := strconv.ParseFloat(a.Balance, 64)
			if err != nil {
				return 0, fmt.Errorf("KRW 잔고 파싱 실패 %q: %w", a.Balance, err)
			}
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, fmt.Errorf("KRW 잔고가 유효 숫자 아님 %q", a.Balance)
			}
			return v, nil
		}
	}
	return 0, fmt.Errorf("KRW 계좌를 찾을 수 없음")
}

// testUpbitOrder: 시세 조회 실패/빈 결과/계획 산정 실패/주문·취소 실패 모두 에러로 반환.
func testUpbitOrder(ctx context.Context, c *upbit.Client) (err error) {
	tickers, e := c.ListTickers(ctx, &upbit.ListTickersRequest{Markets: "KRW-BTC"})
	if e != nil {
		return fmt.Errorf("[NewOrder] 시세 조회 실패 → LIVE 주문 불가: %w", e)
	}
	if len(tickers) == 0 {
		return fmt.Errorf("[NewOrder] 시세가 비어 있음 → LIVE 주문 불가")
	}
	orderPrice, sats, notional, perr := planOrder(tickers[0].TradePrice)
	if perr != nil {
		return fmt.Errorf("[NewOrder] %w", perr)
	}
	volStr := formatSats(sats)
	fmt.Printf("[NewOrder] 요청 %s BTC @ %d원 (≈%.0f원, post_only)\n", volStr, orderPrice, notional)

	order, e := c.NewOrder(ctx, &upbit.NewOrderRequest{
		Market:      "KRW-BTC",
		Side:        "bid",
		OrdType:     "limit",
		Price:       strconv.FormatInt(orderPrice, 10),
		Volume:      volStr,
		TimeInForce: "post_only", // 즉시체결 차단
	})
	if e != nil {
		return fmt.Errorf("[NewOrder] 실패(POST 서명 검증): %w", e)
	}
	uuid := order.Uuid
	fmt.Printf("[NewOrder] ✅ 생성 UUID=%s  (즉시 출력 — 문제 시 이 UUID로 수동 취소)\n", uuid)

	cancelled := false
	defer func() {
		if cancelled {
			return
		}
		if _, ce := c.CancelOrder(ctx, &upbit.CancelOrderRequest{Uuid: uuid}); ce != nil {
			fmt.Fprintf(os.Stderr, "[CancelOrder] ❌ 취소 실패 → 수동 취소 필수 UUID=%s err=%v\n", uuid, ce)
			err = fmt.Errorf("[CancelOrder] 취소 실패 UUID=%s: %w", uuid, ce)
		} else {
			fmt.Printf("[CancelOrder] ✅ 취소 완료(defer 재시도) UUID=%s\n", uuid)
			err = nil
		}
	}()
	time.Sleep(500 * time.Millisecond)
	if _, ce := c.CancelOrder(ctx, &upbit.CancelOrderRequest{Uuid: uuid}); ce != nil {
		return fmt.Errorf("[CancelOrder] 1차 취소 실패 UUID=%s: %w (defer 재시도 예정)", uuid, ce)
	}
	fmt.Printf("[CancelOrder] ✅ 취소 완료 UUID=%s\n", uuid)
	cancelled = true
	return nil
}

func testBithumbOrder(ctx context.Context, c *bithumb.Client) (err error) {
	tickers, e := c.CurrentPriceInformation(ctx, "KRW-BTC")
	if e != nil {
		return fmt.Errorf("[PlaceOrder] 시세 조회 실패 → LIVE 주문 불가: %w", e)
	}
	if len(tickers) == 0 {
		return fmt.Errorf("[PlaceOrder] 시세가 비어 있음 → LIVE 주문 불가")
	}
	orderPrice, sats, notional, perr := planOrder(float64(tickers[0].TradePrice))
	if perr != nil {
		return fmt.Errorf("[PlaceOrder] %w", perr)
	}
	volStr := formatSats(sats)
	fmt.Printf("[PlaceOrder] 요청 %s BTC @ %d원 (≈%.0f원)\n", volStr, orderPrice, notional)

	order, e := c.PlaceOrder(ctx, bithumb.PlaceOrderRequest{
		Market:    "KRW-BTC",
		Side:      "bid",
		OrderType: "limit",
		Price:     strconv.FormatInt(orderPrice, 10),
		Volume:    volStr,
	})
	if e != nil {
		return fmt.Errorf("[PlaceOrder] 실패(POST 서명 검증): %w", e)
	}
	oid := order.OrderId
	fmt.Printf("[PlaceOrder] ✅ 생성 OrderID=%s  (즉시 출력 — 문제 시 이 ID로 수동 취소)\n", oid)

	cancelled := false
	defer func() {
		if cancelled {
			return
		}
		if resp, ce := c.CancelOrderRequest(ctx, oid); ce != nil || resp.OrderId == "" {
			fmt.Fprintf(os.Stderr, "[CancelOrder] ❌ 취소 미확정 → 수동 취소 필수 OrderID=%s err=%v\n", oid, ce)
			err = fmt.Errorf("[CancelOrder] 취소 미확정 OrderID=%s: err=%v", oid, ce)
		} else {
			fmt.Printf("[CancelOrder] ✅ 취소 완료(defer 재시도, 응답 OrderID=%s) 입력=%s\n", resp.OrderId, oid)
			err = nil
		}
	}()
	time.Sleep(500 * time.Millisecond)
	if resp, ce := c.CancelOrderRequest(ctx, oid); ce != nil || resp.OrderId == "" {
		return fmt.Errorf("[CancelOrder] 1차 취소 미확정 OrderID=%s: err=%v (defer 재시도 예정)", oid, ce)
	}
	fmt.Printf("[CancelOrder] ✅ 취소 완료 OrderID=%s\n", oid)
	cancelled = true
	return nil
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"'`))
		if k != "" && os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}
