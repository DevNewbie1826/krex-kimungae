package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/DevNewbie1826/krex/pkg/binance"
	"github.com/DevNewbie1826/krex/pkg/bithumb"
	"github.com/DevNewbie1826/krex/pkg/upbit"
	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Printf(".env 파일 로드 실패: %v", err)
	}

	// Upbit 클라이언트 생성
	uClient := upbit.NewClient(os.Getenv("UPBIT_ACCESS_KEY"), os.Getenv("UPBIT_SECRET_KEY"))
	// Bithumb 클라이언트 생성
	bClient := bithumb.NewClient(os.Getenv("BITHUMB_ACCESS_KEY"), os.Getenv("BITHUMB_SECRET_KEY"))
	// Binance 클라이언트 생성
	nClient := binance.NewClient(os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_SECRET_KEY"))

	stopWatchRepeat(5, 250*time.Millisecond, "s업비트", func() {
		_, err := uClient.GetAccounts(context.Background())
		if err != nil {
			fmt.Println(err)
			return
		}
		// fmt.Println(accounts)
	})

	stopWatchRepeat(5, 250*time.Millisecond, "s빗썸", func() {
		_, err := bClient.GetAccounts(context.Background())
		if err != nil {
			fmt.Println(err)
			return
		}
		// fmt.Println(b)
	})

	stopWatchRepeat(5, 250*time.Millisecond, "s바이낸스", func() {
		_, err := nClient.GetAccounts(context.Background())
		if err != nil {
			fmt.Println(err)
			return
		}
		// fmt.Println(n)
	})
}

// 기존에 만든 stopWatch 함수
func stopWatch(title string, f func()) {
	start := time.Now()
	f()
	elapsed := time.Since(start)
	fmt.Printf(" [%s] 실행 시간: %s\n", title, elapsed)
}

// n회 실행하며 각 실행 사이에 interval만큼 대기
func stopWatchRepeat(n int, interval time.Duration, title string, f func()) {
	for i := 1; i <= n; i++ {
		currentTitle := fmt.Sprintf("%s (%d/%d)", title, i, n)
		stopWatch(currentTitle, f)

		// 마지막 실행 후에는 대기하지 않음
		if i < n {
			// fmt.Printf("... %v 대기 중 ...\n", interval)
			time.Sleep(interval)
		}
	}
}
