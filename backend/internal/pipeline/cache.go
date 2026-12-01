package pipeline

import (
	"container/list"
	"sync"
)

// Entry is one cached stage output plus the layers rendered from it.
type Entry struct {
	Key    string
	Stage  string
	Params Params // the recipe that produced it (used by export)
	Out    Output

	layers map[string][]byte
	bytes  int64
}

// Cache is an in-memory LRU with a byte budget. Nothing is written to disk.
type Cache struct {
	mu     sync.Mutex
	budget int64
	used   int64
	ll     *list.List // front = most recently used
	m      map[string]*list.Element
}

func NewCache(budgetBytes int64) *Cache {
	return &Cache{budget: budgetBytes, ll: list.New(), m: map[string]*list.Element{}}
}

// Get returns an entry and marks it recently used.
func (c *Cache) Get(key string) (*Entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.m[key]
	if !ok {
		return nil, false
	}
	c.ll.MoveToFront(el)
	return el.Value.(*Entry), true
}

// Has reports presence without touching the LRU order.
func (c *Cache) Has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.m[key]
	return ok
}

// Put stores a stage output, evicting least recently used entries if needed.
func (c *Cache) Put(key, stage string, p Params, out Output) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.m[key]; ok {
		c.ll.MoveToFront(el)
		return
	}
	e := &Entry{Key: key, Stage: stage, Params: p, Out: out, layers: map[string][]byte{}, bytes: out.SizeBytes()}
	c.m[key] = c.ll.PushFront(e)
	c.used += e.bytes
	c.evict()
}

// Layer returns a rendered layer stored with an entry.
func (c *Cache) Layer(key, layer string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.m[key]
	if !ok {
		return nil, false
	}
	c.ll.MoveToFront(el)
	b, ok := el.Value.(*Entry).layers[layer]
	return b, ok
}

// PutLayer attaches a rendered layer to an entry; it counts against the budget.
func (c *Cache) PutLayer(key, layer string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.m[key]
	if !ok {
		return
	}
	e := el.Value.(*Entry)
	if old, ok := e.layers[layer]; ok {
		e.bytes -= int64(len(old))
		c.used -= int64(len(old))
	}
	e.layers[layer] = data
	e.bytes += int64(len(data))
	c.used += int64(len(data))
	c.ll.MoveToFront(el)
	c.evict()
}

// Used is the number of bytes currently held.
func (c *Cache) Used() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used
}

// evict drops least recently used entries until the budget holds. The most
// recent entry always stays, even if it alone is over budget.
func (c *Cache) evict() {
	for c.used > c.budget && c.ll.Len() > 1 {
		el := c.ll.Back()
		e := el.Value.(*Entry)
		c.ll.Remove(el)
		delete(c.m, e.Key)
		c.used -= e.bytes
	}
}
