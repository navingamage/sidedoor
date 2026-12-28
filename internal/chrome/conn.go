// Package chrome drives a local Chrome over the DevTools protocol.
//
// It talks through --remote-debugging-pipe rather than the usual websocket.
// Chrome reads commands on file descriptor 3 and writes replies on descriptor
// 4, one JSON message per NUL byte. That needs nothing outside the standard
// library, and it leaves no open port for another process to find.
package chrome

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// ErrClosed is returned for any call made after the browser has gone away.
var ErrClosed = errors.New("the browser has closed")

// Event is a message Chrome sent without being asked.
type Event struct {
	Method  string
	Session string
	Params  json.RawMessage
}

type message struct {
	ID      int64           `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Session string          `json:"sessionId,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type conn struct {
	w       io.WriteCloser
	timeout time.Duration

	writeMu sync.Mutex

	mu       sync.Mutex
	next     int64
	pending  map[int64]chan message
	handlers map[int64]func(Event)
	nextH    int64
	closed   bool

	events *queue
	done   chan struct{}
}

func newConn(r io.Reader, w io.WriteCloser, timeout time.Duration) *conn {
	c := &conn{
		w:        w,
		timeout:  timeout,
		pending:  map[int64]chan message{},
		handlers: map[int64]func(Event){},
		events:   newQueue(),
		done:     make(chan struct{}),
	}
	go c.read(r)
	go c.dispatch()
	return c
}

func (c *conn) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<16)
	for {
		raw, err := br.ReadBytes(0)
		if err != nil {
			break
		}
		var m message
		if json.Unmarshal(raw[:len(raw)-1], &m) != nil {
			continue
		}
		if m.ID != 0 {
			c.mu.Lock()
			ch := c.pending[m.ID]
			delete(c.pending, m.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
			continue
		}
		c.events.push(Event{Method: m.Method, Session: m.Session, Params: m.Params})
	}
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	close(c.done)
	c.events.close()
}

// dispatch runs handlers on their own goroutine, in order. A handler may make
// calls of its own, which would deadlock if it ran on the reading goroutine.
func (c *conn) dispatch() {
	for {
		e, ok := c.events.pop()
		if !ok {
			return
		}
		c.mu.Lock()
		hs := make([]func(Event), 0, len(c.handlers))
		for _, h := range c.handlers {
			hs = append(hs, h)
		}
		c.mu.Unlock()
		for _, h := range hs {
			h(e)
		}
	}
}

func (c *conn) on(h func(Event)) (remove func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextH++
	id := c.nextH
	c.handlers[id] = h
	return func() {
		c.mu.Lock()
		delete(c.handlers, id)
		c.mu.Unlock()
	}
}

func (c *conn) call(session, method string, params, out any) error {
	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		raw = b
	}
	ch := make(chan message, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	c.next++
	id := c.next
	c.pending[id] = ch
	c.mu.Unlock()

	b, err := json.Marshal(message{ID: id, Method: method, Session: session, Params: raw})
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	_, err = c.w.Write(append(b, 0))
	c.writeMu.Unlock()
	if err != nil {
		return ErrClosed
	}

	timer := time.NewTimer(c.timeout)
	defer timer.Stop()
	select {
	case m := <-ch:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if out != nil {
			return json.Unmarshal(m.Result, out)
		}
		return nil
	case <-c.done:
		return ErrClosed
	case <-timer.C:
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return fmt.Errorf("%s: no reply after %s", method, c.timeout)
	}
}

// queue is an unbounded FIFO, so a slow handler never stops the reader from
// picking up the reply that handler is waiting for.
type queue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  []Event
	closed bool
}

func newQueue() *queue {
	q := &queue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *queue) push(e Event) {
	q.mu.Lock()
	q.items = append(q.items, e)
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *queue) pop() (Event, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.items) == 0 {
		if q.closed {
			return Event{}, false
		}
		q.cond.Wait()
	}
	e := q.items[0]
	q.items = q.items[1:]
	return e, true
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}
