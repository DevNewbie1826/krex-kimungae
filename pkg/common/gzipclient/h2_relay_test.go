package gzipclient

import (
	"net"
	"sync"
	"sync/atomic"
)

type blackholeRelay struct {
	ln       net.Listener
	target   string
	mu       sync.Mutex
	frozen   []*atomic.Bool
	conns    []net.Conn
	accepted atomic.Int32
	hold     chan struct{}
	once     sync.Once
	pumps    sync.WaitGroup
	loopWg   sync.WaitGroup
}

func newBlackholeRelay(target string) (*blackholeRelay, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &blackholeRelay{ln: ln, target: target, hold: make(chan struct{})}
	r.loopWg.Add(1)
	go func() {
		defer r.loopWg.Done()
		r.loop()
	}()
	return r, nil
}

func (r *blackholeRelay) loop() {
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		up, err := net.Dial("tcp", r.target)
		if err != nil {
			_ = c.Close()
			continue
		}
		r.accepted.Add(1)
		f := &atomic.Bool{}
		r.mu.Lock()
		r.frozen = append(r.frozen, f)
		r.conns = append(r.conns, c, up)
		r.mu.Unlock()
		pump := func(dst, src net.Conn) {
			buf := make([]byte, 32<<10)
			for {
				n, readErr := src.Read(buf)
				if f.Load() {
					<-r.hold
				}
				if n > 0 {
					if _, werr := dst.Write(buf[:n]); werr != nil {
						return
					}
				}
				if readErr != nil {
					_ = dst.Close()
					return
				}
			}
		}
		r.pumps.Add(2)
		go func() { defer r.pumps.Done(); pump(up, c) }()
		go func() { defer r.pumps.Done(); pump(c, up) }()
	}
}

func (r *blackholeRelay) freezeExisting() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.frozen {
		f.Store(true)
	}
}

func (r *blackholeRelay) Close() {
	r.once.Do(func() {
		_ = r.ln.Close()
		r.loopWg.Wait()
		close(r.hold)
		r.mu.Lock()
		conns := append([]net.Conn(nil), r.conns...)
		r.mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
		r.pumps.Wait()
	})
}
