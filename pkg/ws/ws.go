package ws

import (
	"context"
	"errors"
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
