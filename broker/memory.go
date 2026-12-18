// Package memory provides a memory broker
package broker

import (
	"errors"
	"math/rand"
	"sync"

	"github.com/google/uuid"
	maddr "go-micro.dev/v6/internal/util/addr"
	mnet "go-micro.dev/v6/internal/util/net"
	log "go-micro.dev/v6/logger"
)

type memoryBroker struct {
	opts *Options

	Subscribers map[string][]*memorySubscriber

	addr string
	sync.RWMutex
	connected bool
}

type memoryEvent struct {
	err     error
	message interface{}
	opts    *Options
	topic   string
}

type memorySubscriber struct {
	opts    SubscribeOptions
	broker  *memoryBroker
	handler Handler
	id      string
	topic   string
}

func (m *memoryBroker) Options() Options {
	return *m.opts
}

func (m *memoryBroker) Address() string {
	return m.addr
}

func (m *memoryBroker) Connect() error {
	m.Lock()
	defer m.Unlock()

	if m.connected {
		return nil
	}

	// use 127.0.0.1 to avoid scan of all network interfaces
	addr, err := maddr.Extract("127.0.0.1")
	if err != nil {
		return err
	}
	i := rand.Intn(20000)
	// set addr with port
	addr = mnet.HostPort(addr, 10000+i)

	m.addr = addr
	m.connected = true

	return nil
}

func (m *memoryBroker) Disconnect() error {
	m.Lock()
	defer m.Unlock()

	if !m.connected {
		return nil
	}

	m.connected = false

	return nil
}

func (m *memoryBroker) Init(opts ...Option) error {
	for _, o := range opts {
		o(m.opts)
	}
	return nil
}

func (m *memoryBroker) Publish(topic string, msg *Message, opts ...PublishOption) error {
	m.RLock()
	if !m.connected {
		m.RUnlock()
		return errors.New("not connected")
	}

	rawSubs, ok := m.Subscribers[topic]
	var subs []*memorySubscriber
	if ok && len(rawSubs) > 0 {
		subs = make([]*memorySubscriber, len(rawSubs))
		copy(subs, rawSubs)
	}
	m.RUnlock()
	if len(subs) == 0 {
		return nil
	}

	var v interface{}
	if m.opts.Codec != nil {
		buf, err := m.opts.Codec.Marshal(msg)
		if err != nil {
			return err
		}
		v = buf
	} else {
		v = msg
	}

	p := &memoryEvent{
		topic:   topic,
		message: v,
		opts:    m.opts,
	}

	for _, sub := range subs {
		if err := sub.handler(p); err != nil {
			p.err = err
			if eh := m.opts.ErrorHandler; eh != nil {
				_ = eh(p)
				continue
			}
			return err
		}
	}

	return nil
}

func (m *memoryBroker) Subscribe(topic string, handler Handler, opts ...SubscribeOption) (Subscriber, error) {
	m.RLock()
	if !m.connected {
		m.RUnlock()
		return nil, errors.New("not connected")
	}
	m.RUnlock()

	var options SubscribeOptions
	for _, o := range opts {
		o(&options)
	}

	sub := &memorySubscriber{
		broker:  m,
		id:      uuid.New().String(),
		topic:   topic,
		handler: handler,
		opts:    options,
	}

	m.Lock()
	m.Subscribers[topic] = append(m.Subscribers[topic], sub)
	m.Unlock()

	return sub, nil
}

func (m *memoryBroker) String() string {
	return "memory"
}

func (m *memoryEvent) Topic() string {
	return m.topic
}

func (m *memoryEvent) Message() *Message {
	switch v := m.message.(type) {
	case *Message:
		return v
	case []byte:
		msg := &Message{}
		if err := m.opts.Codec.Unmarshal(v, msg); err != nil {
			m.opts.Logger.Logf(log.ErrorLevel, "[memory]: failed to unmarshal: %v\n", err)
			return nil
		}
		return msg
	}

	return nil
}

func (m *memoryEvent) Ack() error {
	return nil
}

func (m *memoryEvent) Error() error {
	return m.err
}

func (m *memorySubscriber) Options() SubscribeOptions {
	return m.opts
}

func (m *memorySubscriber) Topic() string {
	return m.topic
}

func (m *memorySubscriber) Unsubscribe() error {
	m.broker.Lock()
	defer m.broker.Unlock()

	var newSubscribers []*memorySubscriber
	for _, sb := range m.broker.Subscribers[m.topic] {
		if sb.id == m.id {
			continue
		}
		newSubscribers = append(newSubscribers, sb)
	}
	if len(newSubscribers) == 0 {
		delete(m.broker.Subscribers, m.topic)
	} else {
		m.broker.Subscribers[m.topic] = newSubscribers
	}
	return nil
}

func NewMemoryBroker(opts ...Option) Broker {
	options := NewOptions(opts...)

	return &memoryBroker{
		opts:        options,
		Subscribers: make(map[string][]*memorySubscriber),
	}
}
