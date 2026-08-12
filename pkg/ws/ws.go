package ws

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxzan/gws"
)

var (
	ErrSendQueueFull  = errors.New("ws send queue full")
	ErrEventQueueFull = errors.New("ws event queue full")
	ErrStopped        = errors.New("ws client stopped")
	ErrClosed         = errors.New("ws connection closed")
)

type queuedMessage struct {
	opcode  gws.Opcode
	payload []byte
}

type BaseWsClient struct {
	conn          *gws.Conn
	publicUrl     string
	ctx           context.Context
	cancel        context.CancelFunc
	compression   bool
	pingInterval  int
	pingTimeout   int
	workerNum     int
	headerFunc    func() http.Header
	pingFunc      func(*gws.Conn) error
	errorFunc     func(error)
	handlerFunc   func(*WrappedEvent)
	lastHeartbeat atomic.Int64
	isConnected   atomic.Bool
	sendQueue     chan queuedMessage
	eventQueue    chan *WrappedEvent

	connectMu sync.Mutex
	stateMu   sync.Mutex

	monitorOnce         sync.Once
	eventLoopOnce       sync.Once
	eventQueueCloseOnce sync.Once
	pingOnce            sync.Once
	writerOnce          sync.Once
	stopClockOnce       sync.Once

	// eventMu serializes enqueues against closeEventQueue so producers never
	// send on the closed channel.
	eventMu     sync.Mutex
	eventClosed bool

	// subscribeMu serializes the whole Subscribe register→send→rollback
	// sequence so a concurrent Subscribe for the same payload can never be
	// removed by another call's rollback.
	subscribeMu sync.Mutex

	// sendMu guards sendClosed and the terminal send-queue teardown: once
	// sendClosed is set (Disconnect), enqueueSend refuses instead of leaving
	// a payload queued with no consumer left to drain it.
	sendMu     sync.Mutex
	sendClosed bool

	// replayMu linearizes the monitor's replay-generation check/clear against
	// transitionDisconnected's generation bump + replayPending set, so a
	// disconnect landing during replay is always observed. Lock order:
	// replayMu → stateMu (transitionDisconnected via takeConn); no code path
	// takes them in the reverse order.
	replayMu sync.Mutex

	reconnectEnabled atomic.Bool
	replayPending    atomic.Bool
	connGen          atomic.Uint64
	backoffBase      time.Duration
	backoffFactor    float64
	backoffMax       time.Duration
	backoffJitter    float64
	randFloat64      func() float64
	reconnectSignal  chan struct{}

	subscriptionMu  sync.Mutex
	subscriptions   [][]byte
	subscriptionSet map[string]struct{}

	newClientFunc       func(handler gws.Event, option *gws.ClientOption) (*gws.Conn, *http.Response, error)
	writeMessageFunc    func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error
	clientOptionMutator func(*gws.ClientOption)
}

type Option func(*BaseWsClient)

func WithPingInterval(pingInterval int) Option {
	return func(c *BaseWsClient) {
		c.pingInterval = pingInterval
	}
}

func WithPingTimeout(pingTimeout int) Option {
	return func(c *BaseWsClient) {
		c.pingTimeout = pingTimeout
	}
}

func WithHeaderFunc(headerFunc func() http.Header) Option {
	return func(c *BaseWsClient) {
		c.headerFunc = headerFunc
	}
}

func WithCompression(compression bool) Option {
	return func(c *BaseWsClient) {
		c.compression = compression
	}
}

func WithPingFunc(pingFunc func(*gws.Conn) error) Option {
	return func(c *BaseWsClient) {
		c.pingFunc = pingFunc
	}
}

func WithErrorFunc(errorFunc func(error)) Option {
	return func(c *BaseWsClient) {
		c.errorFunc = errorFunc
	}
}

func WithHandlerFunc(handlerFunc func(*WrappedEvent)) Option {
	return func(c *BaseWsClient) {
		c.handlerFunc = handlerFunc
	}
}

func WithWorkerNum(workerNum int) Option {
	return func(c *BaseWsClient) {
		c.workerNum = workerNum
	}
}

func WithClientOptionMutator(mutator func(*gws.ClientOption)) Option {
	return func(c *BaseWsClient) {
		c.clientOptionMutator = mutator
	}
}

func NewBaseWsClient(publicUrl string, options ...Option) *BaseWsClient {
	StartGlobalClock()
	ctx, cancel := context.WithCancel(context.Background())
	c := &BaseWsClient{
		publicUrl:       publicUrl,
		ctx:             ctx,
		cancel:          cancel,
		compression:     false,
		pingInterval:    30,
		pingTimeout:     90,
		workerNum:       16,
		headerFunc:      nil,
		lastHeartbeat:   atomic.Int64{},
		isConnected:     atomic.Bool{},
		sendQueue:       make(chan queuedMessage, 256),
		eventQueue:      make(chan *WrappedEvent, 8192),
		backoffBase:     5 * time.Second,
		backoffFactor:   2,
		backoffMax:      15 * time.Second,
		backoffJitter:   0.2,
		randFloat64:     rand.Float64,
		reconnectSignal: make(chan struct{}, 1),
		subscriptionSet: make(map[string]struct{}),
		newClientFunc:   gws.NewClient,
		writeMessageFunc: func(conn *gws.Conn, opcode gws.Opcode, payload []byte) error {
			return conn.WriteMessage(opcode, payload)
		},
	}
	c.reconnectEnabled.Store(true)

	for _, opt := range options {
		opt(c)
	}

	return c
}

func (c *BaseWsClient) updateHeartbeat() {
	c.lastHeartbeat.Store(GetNow())
}

func (c *BaseWsClient) Send(payload []byte) error {
	return c.enqueueSend(gws.OpcodeText, payload)
}

func (c *BaseWsClient) Subscribe(payload []byte) error {
	// Serialize the whole operation: without it, call A could register and
	// pause, call B could see the existing entry, enqueue successfully and
	// return nil, and A's rollback (on a failed send) would remove B's
	// successful subscription. rememberSubscription/forgetSubscription keep
	// using subscriptionMu internally; subscribeMu is held by the caller.
	c.subscribeMu.Lock()
	defer c.subscribeMu.Unlock()

	// Register before enqueueing so a successful Subscribe is always visible
	// to a replay snapshot taken after the send; otherwise a disconnect
	// between Send and registration would lose the subscription forever.
	added := c.rememberSubscription(payload)
	if err := c.Send(payload); err != nil {
		if added {
			c.forgetSubscription(payload)
		}
		return err
	}
	return nil
}

func (c *BaseWsClient) Unsubscribe(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}

	return c.forgetSubscription(payload)
}

func (c *BaseWsClient) enqueueSend(opcode gws.Opcode, payload []byte) error {
	if c.ctx.Err() != nil {
		return ErrStopped
	}
	if !c.isConnected.Load() || c.currentConn() == nil {
		return ErrClosed
	}

	msg := queuedMessage{opcode: opcode}
	if len(payload) > 0 {
		msg.payload = append([]byte(nil), payload...)
	}

	// sendMu serializes the send against closeSendQueue: a producer that
	// passed the fast-path checks above can be paused and resume after the
	// shutdown drain. Without the closed flag it would enqueue a cloned
	// payload into a queue no consumer is left to release.
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	if c.sendClosed {
		return ErrStopped
	}

	select {
	case c.sendQueue <- msg:
		return nil
	default:
		return ErrSendQueueFull
	}
}

func (c *BaseWsClient) enqueueEvent(event *WrappedEvent) (ok bool, err error) {
	if event == nil {
		return false, nil
	}

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("ws enqueue event panic: %v", r)
			ok = false
		}
	}()

	// The mutex serializes sends against closeEventQueue: once the queue is
	// closed, producers observe eventClosed and return ErrStopped instead of
	// panicking on a send to a closed channel.
	c.eventMu.Lock()
	defer c.eventMu.Unlock()

	if c.eventClosed {
		return false, ErrStopped
	}

	select {
	case <-c.ctx.Done():
		return false, ErrStopped
	case c.eventQueue <- event:
		return true, nil
	default:
		return false, ErrEventQueueFull
	}
}

func (c *BaseWsClient) dispatchEvent(event *WrappedEvent) {
	if event == nil {
		return
	}

	ok, err := c.enqueueEvent(event)
	if !ok {
		if err != nil {
			c.reportError(err)
		}
		event.Release()
	}
}

func (c *BaseWsClient) closeEventQueue() {
	c.eventQueueCloseOnce.Do(func() {
		c.eventMu.Lock()
		c.eventClosed = true
		close(c.eventQueue)
		c.eventMu.Unlock()
	})
}

func (c *BaseWsClient) reportError(err error) {
	if err == nil {
		return
	}

	if c.errorFunc != nil {
		c.errorFunc(err)
		return
	}

	log.Println("WS error:", err)
}

func (c *BaseWsClient) requestHeader() http.Header {
	if c.headerFunc == nil {
		return nil
	}
	return c.headerFunc()
}

func (c *BaseWsClient) Connect() error {
	return c.connectWithOptionDeadline(context.Background())
}

func (c *BaseWsClient) ConnectContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	return c.connectWithOptionDeadline(ctx)
}

func (c *BaseWsClient) connectWithOptionDeadline(ctx context.Context) error {
	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}

	c.connectMu.Lock()
	defer c.connectMu.Unlock()

	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}

	if c.isConnected.Load() {
		return nil
	}

	// Generation of the connection this attempt will install. Any disconnect
	// (which bumps the generation) or context cancellation while dialing
	// invalidates the attempt so a connection is never installed after
	// Disconnect has won.
	gen := c.connGen.Load()

	deadline, hasDeadline := contextDeadline(ctx)
	if hasDeadline {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.DeadlineExceeded
		}
	}

	c.monitorOnce.Do(func() {
		go c.monitorConnection()
	})

	newClient := c.newClientFunc
	if newClient == nil {
		newClient = gws.NewClient
	}

	clientOption := &gws.ClientOption{
		Addr:              c.publicUrl,
		ParallelEnabled:   false,
		ReadBufferSize:    32 * 1024,
		WriteBufferSize:   32 * 1024,
		CheckUtf8Enabled:  false,
		PermessageDeflate: gws.PermessageDeflate{Enabled: c.compression},
		RequestHeader:     c.requestHeader(),
	}

	if c.clientOptionMutator != nil {
		c.clientOptionMutator(clientOption)
	}

	if hasDeadline {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.DeadlineExceeded
		}
		applyDeadlineBoundOption(clientOption, remaining)
	}

	conn, _, err := newClient(&eventWrapper{c: c}, clientOption)

	if err != nil {
		c.reportError(err)
		return err
	}

	// The dial finished, but the client or call context may have been canceled
	// (or the generation bumped by a disconnect) while it was in flight.
	// Installing the connection then would resurrect a dead client and leave
	// the fresh socket with no owner to close it, so close it here instead.
	c.stateMu.Lock()
	if c.ctx.Err() != nil || (ctx != nil && ctx.Err() != nil) || c.connGen.Load() != gen {
		c.stateMu.Unlock()
		c.closeConn(conn)
		if c.ctx.Err() != nil {
			return c.ctx.Err()
		}
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrClosed
	}
	c.conn = conn
	c.connGen.Add(1)
	// Publish the connected state inside the same critical section that
	// installs the connection: a Disconnect that wins the race (cancel +
	// takeConn) runs under stateMu too, so once this section completes the
	// connection is either installed and visible, or the attempt lost and the
	// conn was closed above. Publishing outside the lock left a window where
	// a Disconnect landing between the guard and these stores was undone by
	// the stores, resurrecting isConnected/reconnectEnabled on a dead client.
	c.isConnected.Store(true)
	c.reconnectEnabled.Store(true)
	c.stateMu.Unlock()

	c.updateHeartbeat()

	c.eventLoopOnce.Do(func() {
		go c.runEventLoop()
	})
	c.pingOnce.Do(func() {
		go c.ping()
	})
	c.writerOnce.Do(func() {
		go c.runWriterLoop()
	})

	go conn.ReadLoop()

	return nil
}

func contextDeadline(ctx context.Context) (time.Time, bool) {
	if ctx == nil {
		return time.Time{}, false
	}

	return ctx.Deadline()
}

func applyDeadlineBoundOption(option *gws.ClientOption, remaining time.Duration) {
	if option == nil {
		return
	}

	if option.HandshakeTimeout <= 0 || option.HandshakeTimeout > remaining {
		option.HandshakeTimeout = remaining
	}

	baseNewDialer := option.NewDialer
	if baseNewDialer == nil {
		option.NewDialer = func() (gws.Dialer, error) {
			return &net.Dialer{Timeout: remaining}, nil
		}
		return
	}

	option.NewDialer = func() (gws.Dialer, error) {
		dialer, err := baseNewDialer()
		if err != nil {
			return nil, err
		}
		if dialer == nil {
			return &net.Dialer{Timeout: remaining}, nil
		}

		if nd, ok := dialer.(*net.Dialer); ok {
			clone := *nd
			if clone.Timeout <= 0 || clone.Timeout > remaining {
				clone.Timeout = remaining
			}
			return &clone, nil
		}

		return &deadlineBoundDialer{base: dialer, timeout: remaining}, nil
	}
}

type deadlineBoundDialer struct {
	base    gws.Dialer
	timeout time.Duration
}

func (d *deadlineBoundDialer) Dial(network, addr string) (net.Conn, error) {
	if d.timeout <= 0 {
		return nil, context.DeadlineExceeded
	}

	if d.base == nil {
		nd := net.Dialer{Timeout: d.timeout}
		return nd.DialContext(context.Background(), network, addr)
	}

	// Prefer the context-aware path: DialContext is cancellable, so a dial
	// that blocks past the deadline cannot strand a goroutine that never
	// returns. *net.Dialer satisfies this interface; the context deadline
	// (the earlier of d.timeout and the dialer's own Timeout) governs, and
	// its KeepAlive setting is preserved.
	if dc, ok := d.base.(interface {
		DialContext(ctx context.Context, network, addr string) (net.Conn, error)
	}); ok {
		ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
		defer cancel()
		return dc.DialContext(ctx, network, addr)
	}

	// A legacy Dial-only dialer cannot be canceled: spawning a goroutine and
	// abandoning it on timeout would leak it forever if the dial never
	// returns, so fail loudly instead of leaking.
	return nil, fmt.Errorf("deadline-bound WebSocket connect requires a context-aware dialer implementing DialContext")
}

func (c *BaseWsClient) Disconnect() error {
	c.reconnectEnabled.Store(false)
	c.replayMu.Lock()
	c.replayPending.Store(false)
	c.replayMu.Unlock()

	// Cancel first so OnMessage producers stop enqueueing, then release the
	// client's clock reference exactly once and tear down the connection.
	// Closing the event queue here is safe without joining the read loop:
	// every production producer routes through enqueueEvent, which guards the
	// send on eventClosed under eventMu, and the queue is closed exactly once
	// via eventQueueCloseOnce. It must not wait on the read loop anyway — gws
	// invokes OnClose/OnMessage/OnPing on the read-loop goroutine, so a
	// callback calling Disconnect would deadlock joining that same goroutine.
	c.cancel()
	c.stopClockOnce.Do(StopGlobalClock)
	c.transitionDisconnected(nil)
	c.closeSendQueue()
	c.closeEventQueue()

	return nil
}

// closeSendQueue drains and closes the send queue exactly once, under sendMu,
// so no producer can enqueue after the shutdown drain has run. The writer
// loop observes the closed channel and exits; it never closes the queue
// itself.
func (c *BaseWsClient) closeSendQueue() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()

	if c.sendClosed {
		return
	}

	for {
		select {
		case msg, ok := <-c.sendQueue:
			if !ok {
				return
			}
			msg.payload = nil
		default:
			c.sendClosed = true
			close(c.sendQueue)
			return
		}
	}
}

// drainSendQueue releases every queued send payload. It is the writer's
// best-effort cleanup on cancellation; the authoritative terminal teardown is
// closeSendQueue, which drains and closes the queue under sendMu. The drain
// observes the channel's closed state via the comma-ok form: closeSendQueue
// may already have closed sendQueue by the time the writer drains on
// cancellation, and a receive on a closed channel is always ready, so without
// the ok guard the default branch would never fire and the loop would spin on
// the zero value forever.
func (c *BaseWsClient) drainSendQueue() {
	for {
		select {
		case msg, ok := <-c.sendQueue:
			if !ok {
				return
			}
			msg.payload = nil
		default:
			return
		}
	}
}

func (c *BaseWsClient) currentConn() *gws.Conn {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	return c.conn
}

func (c *BaseWsClient) transitionDisconnected(closedConn *gws.Conn) {
	// replayMu makes the generation bump (inside takeConn), the replayPending
	// set, and the reconnect signal atomic with the monitor's replay
	// check/clear, so a disconnect landing during replay is never overwritten
	// by the monitor's Store(false).
	c.replayMu.Lock()
	conn := c.takeConn(closedConn)
	if conn != nil && c.reconnectEnabled.Load() && c.ctx.Err() == nil {
		c.replayPending.Store(true)
		c.signalReconnect()
	}
	c.replayMu.Unlock()

	c.closeConn(conn)
}

func (c *BaseWsClient) rememberSubscription(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}

	key := string(payload)

	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	if _, exists := c.subscriptionSet[key]; exists {
		return false
	}

	clone := append([]byte(nil), payload...)
	c.subscriptions = append(c.subscriptions, clone)
	c.subscriptionSet[key] = struct{}{}
	return true
}

// forgetSubscription removes a previously registered subscription and reports
// whether the payload was present. It is shared by Unsubscribe and by
// Subscribe's rollback when the send fails.
func (c *BaseWsClient) forgetSubscription(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}

	key := string(payload)

	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	if _, exists := c.subscriptionSet[key]; !exists {
		return false
	}

	delete(c.subscriptionSet, key)
	for i, current := range c.subscriptions {
		if string(current) == key {
			c.subscriptions = append(c.subscriptions[:i], c.subscriptions[i+1:]...)
			break
		}
	}

	return true
}

func (c *BaseWsClient) replaySubscriptions() error {
	subs := c.snapshotSubscriptions()
	for _, payload := range subs {
		if err := c.enqueueSend(gws.OpcodeText, payload); err != nil {
			return err
		}
	}

	return nil
}

func (c *BaseWsClient) snapshotSubscriptions() [][]byte {
	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	out := make([][]byte, 0, len(c.subscriptions))
	for _, payload := range c.subscriptions {
		out = append(out, append([]byte(nil), payload...))
	}

	return out
}

func (c *BaseWsClient) signalReconnect() {
	select {
	case c.reconnectSignal <- struct{}{}:
	default:
	}
}

func (c *BaseWsClient) reconnectDelay(attempt int) time.Duration {
	base := c.backoffBase
	if base <= 0 {
		base = time.Second
	}

	factor := c.backoffFactor
	if factor < 1 {
		factor = 2
	}

	maxDelay := c.backoffMax
	if maxDelay <= 0 {
		maxDelay = 15 * time.Second
	}

	if base > maxDelay {
		base = maxDelay
	}

	jitter := c.backoffJitter
	if jitter < 0 {
		jitter = 0
	}

	if attempt < 0 {
		attempt = 0
	}

	delayFloat := float64(base)
	if attempt > 0 {
		delayFloat *= math.Pow(factor, float64(attempt))
	}

	delay := time.Duration(delayFloat)
	if delay > maxDelay {
		delay = maxDelay
	}

	random := rand.Float64
	if c.randFloat64 != nil {
		random = c.randFloat64
	}

	if jitter > 0 {
		multiplier := 1 + ((random()*2)-1)*jitter
		if multiplier < 0 {
			multiplier = 0
		}
		delay = time.Duration(float64(delay) * multiplier)
	}

	if delay > maxDelay {
		delay = maxDelay
	}
	if delay < base {
		delay = base
	}

	return delay
}

func (c *BaseWsClient) takeConn(closedConn *gws.Conn) *gws.Conn {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	if closedConn != nil && c.conn != closedConn {
		return nil
	}

	conn := c.conn
	c.conn = nil
	c.isConnected.Store(false)
	c.connGen.Add(1)

	return conn
}

func (c *BaseWsClient) closeConn(conn *gws.Conn) {
	if conn == nil {
		return
	}

	netConn := conn.NetConn()
	if netConn == nil {
		return
	}

	if err := conn.WriteClose(1000, nil); err != nil && !errors.Is(err, gws.ErrConnClosed) {
		c.reportError(err)
	}
	_ = netConn.Close()
}
