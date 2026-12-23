package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"strings"
	"time"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/upbit"
)

var (
	upbitBaseURL   = upbit.BaseUrl
	binanceBaseURL = binance.DefaultFuturesBaseURL
)

func main() {
	interval := flag.Duration("interval", 0, "반복 갱신 주기 (예: 1h). 0 이면 한 번만 조회합니다")

	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, *interval); err != nil {
		log.Fatal(err)
	}
}

// run 은 interval 이 0 이하이면 한 번만 갱신하고 오류를 반환합니다.
// interval 이 0 보다 크면 갱신에 실패해도 오류를 로그로 남기고 다음 주기를 기다립니다.
func run(ctx context.Context, interval time.Duration) error {
	for {
		err := refresh(ctx, interval)
		if interval <= 0 {
			return err
		}
		if err != nil {
			log.Print(err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
}

// refresh 는 두 거래소의 마켓 정보를 조회해 공동상장 목록을 출력합니다.
// 어느 한 거래소라도 조회에 실패하면 실패한 거래소를 알려주는 오류를 반환합니다.
func refresh(parent context.Context, interval time.Duration) error {
	// 갱신 주기가 30초보다 짧으면 조회 데드라인도 그만큼 줄입니다.
	timeout := 30 * time.Second
	if interval > 0 && interval < timeout {
		timeout = interval
	}

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	upbitBases, pairCount, err := fetchUpbitBases(ctx)
	if err != nil {
		return fmt.Errorf("업비트 마켓 조회 실패: %w", err)
	}

	perpetuals, err := fetchFuturesPerpetuals(ctx)
	if err != nil {
		return fmt.Errorf("바이낸스 선물 마켓 조회 실패: %w", err)
	}

	// 기초자산당 한 줄만 남깁니다. USDT 계약을 우선하고, 업비트 마켓은 KRW > USDT > BTC 순입니다.
	best := make(map[string]binance.FuturesSymbolInfo, len(perpetuals))
	bestQuote := make(map[string]int, len(perpetuals))
	for _, p := range perpetuals {
		if _, ok := upbitBases[p.BaseAsset]; !ok {
			continue
		}
		rank, ok := preferQuote(p.QuoteAsset)
		if !ok {
			continue
		}
		if prev, seen := bestQuote[p.BaseAsset]; seen && prev <= rank {
			continue
		}
		best[p.BaseAsset] = p
		bestQuote[p.BaseAsset] = rank
	}

	listings := make([]string, 0, len(best))
	for base, p := range best {
		if market, ok := upbitBases[base]; ok {
			listings = append(listings, fmt.Sprintf("%-10s %-14s %s", base, p.Symbol, market))
		}
	}
	sort.Strings(listings)

	fmt.Printf("[%s] 업비트 페어: %d개 (기초자산 %d개)\n", time.Now().Format(time.RFC3339), pairCount, len(upbitBases))
	fmt.Printf("바이낸스 USDⓈ-M 무기한(거래 중): %d개\n", len(perpetuals))
	fmt.Printf("공동상장 기초자산: %d개\n", len(listings))
	for _, line := range listings {
		fmt.Println("  " + line)
	}

	return nil
}

// fetchUpbitBases 는 업비트 현물 페어를 조회해 기초자산 → 마켓 코드 맵과 페어 수를 반환합니다.
// 같은 기초자산이 KRW/BTC/USDT 마켓에 중복 상장되므로 첫 마켓만 남깁니다.
func fetchUpbitBases(ctx context.Context) (map[string]string, int, error) {
	client := upbit.NewClient(
		os.Getenv("UPBIT_ACCESS_KEY"),
		os.Getenv("UPBIT_SECRET_KEY"),
	)
	client.BaseUrl = upbitBaseURL

	pairs, err := client.ListTradingPairs(ctx, nil)
	if err != nil {
		return nil, 0, err
	}

	bases := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		idx := strings.IndexByte(pair.Market, '-')
		if idx < 0 || idx == len(pair.Market)-1 {
			continue
		}
		base := pair.Market[idx+1:]
		if prev, exists := bases[base]; exists && preferMarketQuote(prev) <= preferMarketQuote(pair.Market) {
			continue
		}
		bases[base] = pair.Market
	}

	return bases, len(pairs), nil
}

// preferMarketQuote 는 업비트 마켓 코드의 선호 순위입니다. (KRW > USDT > BTC > 그 외)
func preferMarketQuote(market string) int {
	switch market[:strings.IndexByte(market, '-')] {
	case "KRW":
		return 0
	case "USDT":
		return 1
	case "BTC":
		return 2
	default:
		return 3
	}
}

// preferQuote 는 바이낸스 선물 호가 자산의 선호 순위입니다. (USDT > USDC, 그 외 USDⓈ 자산 제외)
func preferQuote(quote string) (int, bool) {
	switch quote {
	case "USDT":
		return 0, true
	case "USDC":
		return 1, true
	default:
		return 0, false
	}
}

// fetchFuturesPerpetuals 는 바이낸스 USDⓈ-M 무기한 선물 중 거래 중인 심볼만 반환합니다.
func fetchFuturesPerpetuals(ctx context.Context) ([]binance.FuturesSymbolInfo, error) {
	client := binance.NewFuturesClient(
		os.Getenv("BINANCE_API_KEY"),
		os.Getenv("BINANCE_SECRET_KEY"),
		binance.WithFuturesBaseURL(binanceBaseURL),
	)

	perpetuals, err := client.ListPerpetuals(ctx)
	if err != nil {
		return nil, err
	}

	trading := make([]binance.FuturesSymbolInfo, 0, len(perpetuals))
	for _, p := range perpetuals {
		if p.Status == binance.FuturesStatusTrading {
			trading = append(trading, p)
		}
	}

	return trading, nil
}
