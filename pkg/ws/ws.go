package ws

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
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

	reconnectEnabled atomic.Bool
	replayPending    atomic.Bool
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
	if err := c.Send(payload); err != nil {
		return err
	}
	c.rememberSubscription(payload)
	return nil
}

func (c *BaseWsClient) Unsubscribe(payload []byte) bool {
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
		close(c.eventQueue)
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
	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}

	c.connectMu.Lock()
	defer c.connectMu.Unlock()

	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}

	if c.isConnected.Load() {
		return nil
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

	conn, _, err := newClient(&eventWrapper{c: c}, clientOption)

	if err != nil {
		c.reportError(err)
		return err
	}

	c.stateMu.Lock()
	c.conn = conn
	c.stateMu.Unlock()

	c.updateHeartbeat()
	c.isConnected.Store(true)
	c.reconnectEnabled.Store(true)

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

func (c *BaseWsClient) Disconnect() error {
	c.reconnectEnabled.Store(false)
	c.replayPending.Store(false)
	c.closeEventQueue()
	c.cancel()
	c.transitionDisconnected(nil)

	return nil
}

func (c *BaseWsClient) currentConn() *gws.Conn {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()

	return c.conn
}

func (c *BaseWsClient) transitionDisconnected(closedConn *gws.Conn) {
	conn := c.takeConn(closedConn)
	if conn != nil && c.reconnectEnabled.Load() && c.ctx.Err() == nil {
		c.replayPending.Store(true)
		c.signalReconnect()
	}
	c.closeConn(conn)
}

func (c *BaseWsClient) rememberSubscription(payload []byte) {
	if len(payload) == 0 {
		return
	}

	key := string(payload)

	c.subscriptionMu.Lock()
	defer c.subscriptionMu.Unlock()

	if _, exists := c.subscriptionSet[key]; exists {
		return
	}

	clone := append([]byte(nil), payload...)
	c.subscriptions = append(c.subscriptions, clone)
	c.subscriptionSet[key] = struct{}{}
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
