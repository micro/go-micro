// Package cache provides a registry cache
package cache

import (
	"math"
	"math/rand"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	util "go-micro.dev/v6/internal/util/registry"
	log "go-micro.dev/v6/logger"
	"go-micro.dev/v6/registry"
)

// Cache is the registry cache interface.
type Cache interface {
	// embed the registry interface
	registry.Registry
	// stop the cache watcher
	Stop()
}

type Options struct {
	Logger log.Logger
	// TTL is the cache TTL
	TTL time.Duration
	// MinimumRetryInterval is the minimum time to wait before retrying a failed service lookup
	// This prevents cache penetration when registry is failing and there's no stale cache
	MinimumRetryInterval time.Duration
}

type Option func(o *Options)

// refreshAttempt keeps the last lookup's cause alongside its throttle timestamp.
type refreshAttempt struct {
	at  time.Time
	err error
}

type cache struct {
	opts Options

	registry.Registry
	// status of the registry
	// used to hold onto the cache
	// in failure state
	status error
	// used to prevent cache breakdwon
	sg      singleflight.Group
	cache   map[string][]*registry.Service
	ttls    map[string]time.Time
	nttls   map[string]map[string]time.Time // node ttls
	watched map[string]bool

	// used to stop the cache
	exit chan bool

	// indicate whether its running
	watchedRunning map[string]bool

	// lastRefreshAttempt tracks the last time we attempted to refresh cache for a service
	// This is used to rate limit ALL refresh attempts, not just failed ones
	lastRefreshAttempt map[string]refreshAttempt
	lastRefreshSweep   time.Time

	// registry cache
	sync.RWMutex
}

var (
	DefaultTTL = time.Minute
	// DefaultMinimumRetryInterval is the default minimum time between cache refresh attempts
	// This applies to ALL refresh attempts (not just errors) to prevent cache penetration
	// during scenarios like rolling deployments where all caches expire simultaneously
	DefaultMinimumRetryInterval = 5 * time.Second
)

func backoff(attempts int) time.Duration {
	if attempts == 0 {
		return time.Duration(0)
	}
	return time.Duration(math.Pow(10, float64(attempts))) * time.Millisecond
}

func (c *cache) getStatus() error {
	c.RLock()
	defer c.RUnlock()
	return c.status
}

func (c *cache) setStatus(err error) {
	c.Lock()
	c.status = err
	c.Unlock()
}

// isValid checks if the service is valid.
func (c *cache) isValid(services []*registry.Service, ttl time.Time) bool {
	// no services exist
	if len(services) == 0 {
		return false
	}

	// ttl is invalid
	if ttl.IsZero() {
		return false
	}

	// time since ttl is longer than timeout
	if time.Since(ttl) > 0 {
		return false
	}

	// a node did not get updated
	for _, s := range services {
		for _, n := range s.Nodes {
			nttl := c.nttls[s.Name][n.Id]
			if time.Since(nttl) > 0 {
				return false
			}
		}
	}

	// ok
	return true
}

func (c *cache) quit() bool {
	select {
	case <-c.exit:
		return true
	default:
		return false
	}
}

func (c *cache) del(service string) {
	// don't blow away cache in error state
	if err := c.status; err != nil {
		return
	}
	// otherwise delete entries
	delete(c.cache, service)
	delete(c.ttls, service)
	delete(c.nttls, service)
	delete(c.lastRefreshAttempt, service)
}

func (c *cache) get(service string) ([]*registry.Service, error) {
	// read lock
	c.RLock()

	// check the cache first
	services := c.cache[service]
	// get cache ttl
	ttl := c.ttls[service]
	// make a copy
	cp := util.Copy(services)

	// got services, nodes && within ttl so return cache
	if c.isValid(cp, ttl) {
		c.RUnlock()
		// return services
		return cp, nil
	}

	// Check rate limiting BEFORE entering singleflight
	// This prevents blocking when we have stale cache and etcd is down
	lastRefresh := c.lastRefreshAttempt[service].at
	minimumRetryInterval := c.opts.MinimumRetryInterval
	if minimumRetryInterval == 0 {
		minimumRetryInterval = DefaultMinimumRetryInterval
	}

	// If we're being rate limited AND have stale cache, return it immediately
	// This avoids blocking all goroutines when etcd has long timeout
	if !lastRefresh.IsZero() && time.Since(lastRefresh) < minimumRetryInterval && len(cp) > 0 {
		c.RUnlock()
		// Return stale cache even if expired
		return cp, nil
	}

	// unlock the read lock before potentially blocking operations
	c.RUnlock()

	// get does the actual request for a service and cache it
	get := func(service string, cached []*registry.Service) ([]*registry.Service, error) {
		// Use singleflight to deduplicate concurrent requests
		val, err, _ := c.sg.Do(service, func() (interface{}, error) {
			// Inside singleflight - only one goroutine executes this

			// Re-check rate limiting inside singleflight
			// (in case another goroutine just completed a refresh)
			c.RLock()
			currentAttempt := c.lastRefreshAttempt[service]
			currentMinimumRetryInterval := c.opts.MinimumRetryInterval
			if currentMinimumRetryInterval == 0 {
				currentMinimumRetryInterval = DefaultMinimumRetryInterval
			}
			c.RUnlock()

			if !currentAttempt.at.IsZero() && time.Since(currentAttempt.at) < currentMinimumRetryInterval {
				// We're being rate limited
				// Check if we have stale cache to return
				c.RLock()
				cachedServices := util.Copy(c.cache[service])
				c.RUnlock()

				if len(cachedServices) > 0 {
					// Return stale cache even if expired
					return cachedServices, nil
				}
				// Preserve the previous backend failure, if any. An empty
				// successful lookup still means the service was not found.
				if currentAttempt.err != nil {
					return nil, currentAttempt.err
				}
				return nil, registry.ErrNotFound
			}

			// Track this refresh attempt and reclaim expired records at most
			// once per retry interval. Do this only on the refresh path so
			// cache hits need no write lock or background cleanup goroutine.
			c.Lock()
			now := time.Now()
			if c.lastRefreshSweep.IsZero() || now.Sub(c.lastRefreshSweep) >= currentMinimumRetryInterval {
				for name, attempt := range c.lastRefreshAttempt {
					if now.Sub(attempt.at) >= currentMinimumRetryInterval {
						delete(c.lastRefreshAttempt, name)
					}
				}
				c.lastRefreshSweep = now
			}
			c.lastRefreshAttempt[service] = refreshAttempt{at: now}
			c.Unlock()

			// Publish a successful refresh before releasing singleflight. A
			// concurrent caller may arrive after Do returns but before the
			// original caller resumes; it must not see an empty, throttled
			// cache for a service that was just found.
			services, err := c.Registry.GetService(service)
			if err != nil {
				// Record the result before releasing singleflight. Do not
				// resurrect an attempt removed by a watcher during the lookup.
				c.Lock()
				if attempt, ok := c.lastRefreshAttempt[service]; ok {
					attempt.err = err
					c.lastRefreshAttempt[service] = attempt
				}
				c.Unlock()
				return nil, err
			}
			snapshot := util.Copy(services)
			c.Lock()
			c.status = nil
			for _, s := range snapshot {
				c.updateNodeTTLs(service, s.Nodes)
			}
			// Keep the cache independent of both backend objects and the
			// singleflight result, which callers may still be copying.
			c.set(service, util.Copy(snapshot))
			c.Unlock()
			return snapshot, nil
		})

		services, _ := val.([]*registry.Service)
		if err != nil {
			// check the cache
			if len(cached) > 0 {
				// set the error status
				c.setStatus(err)

				// return the stale cache
				return cached, nil
			}
			// otherwise return error
			return nil, err
		}

		// Each caller owns its result, including callers sharing a flight.
		return util.Copy(services), nil
	}

	// watch service if not watched
	c.RLock()
	_, ok := c.watched[service]
	c.RUnlock()

	// check if its being watched
	if c.opts.TTL > 0 && !ok {
		c.Lock()

		// set to watched
		c.watched[service] = true

		// only kick it off if not running
		if !c.watchedRunning[service] {
			go c.run(service)
		}

		c.Unlock()
	}

	// get and return services
	return get(service, cp)
}

func (c *cache) set(service string, services []*registry.Service) {
	c.cache[service] = services
	c.ttls[service] = time.Now().Add(c.opts.TTL)
}

func (c *cache) updateNodeTTLs(name string, nodes []*registry.Node) {
	if c.nttls[name] == nil {
		c.nttls[name] = make(map[string]time.Time)
	}
	for _, node := range nodes {
		c.nttls[name][node.Id] = time.Now().Add(c.opts.TTL)
	}
	// clean up expired nodes
	for nodeId, nttl := range c.nttls[name] {
		if time.Since(nttl) > 0 {
			delete(c.nttls[name], nodeId)
		}
	}
}

func (c *cache) update(res *registry.Result) {
	if res == nil || res.Service == nil {
		return
	}

	c.Lock()
	defer c.Unlock()

	// only save watched services
	if _, ok := c.watched[res.Service.Name]; !ok {
		return
	}

	services, ok := c.cache[res.Service.Name]
	if !ok {
		// we're not going to cache anything
		// unless there was already a lookup
		return
	}

	if len(res.Service.Nodes) == 0 {
		switch res.Action {
		case "delete":
			c.del(res.Service.Name)
		}
		return
	}

	// existing service found
	var service *registry.Service
	var index int
	for i, s := range services {
		if s.Version == res.Service.Version {
			service = s
			index = i
		}
	}

	switch res.Action {
	case "create", "update":
		// Watcher results belong to the registry. Merge into a cache-owned
		// copy rather than modifying or retaining the event's objects.
		incoming := util.CopyService(res.Service)
		c.updateNodeTTLs(incoming.Name, incoming.Nodes)
		if service == nil {
			c.set(incoming.Name, append(services, incoming))
			return
		}

		// append old nodes to new service
		for _, cur := range service.Nodes {
			var seen bool
			for _, node := range incoming.Nodes {
				if cur.Id == node.Id {
					seen = true
					break
				}
			}
			if !seen {
				incoming.Nodes = append(incoming.Nodes, cur)
			}
		}

		services[index] = incoming
		c.set(incoming.Name, services)
	case "delete":
		if service == nil {
			return
		}

		var nodes []*registry.Node

		// filter cur nodes to remove the dead one
		for _, cur := range service.Nodes {
			var seen bool
			for _, del := range res.Service.Nodes {
				if del.Id == cur.Id {
					seen = true
					break
				}
			}
			if !seen {
				nodes = append(nodes, cur)
			}
		}

		// still got nodes, save and return
		if len(nodes) > 0 {
			service.Nodes = nodes
			services[index] = service
			c.set(service.Name, services)
			return
		}

		// zero nodes left

		// only have one thing to delete
		// nuke the thing
		if len(services) == 1 {
			c.del(service.Name)
			return
		}

		// still have more than 1 service
		// check the version and keep what we know
		var srvs []*registry.Service
		for _, s := range services {
			if s.Version != service.Version {
				srvs = append(srvs, s)
			}
		}

		// save
		c.set(service.Name, srvs)
	case "override":
		if service == nil {
			return
		}

		c.del(service.Name)
	}
}

// run starts the cache watcher loop
// it creates a new watcher if there's a problem.
func (c *cache) run(service string) {
	c.Lock()
	c.watchedRunning[service] = true
	c.Unlock()
	logger := c.opts.Logger
	// reset watcher on exit
	defer func() {
		c.Lock()
		c.watched = make(map[string]bool)
		c.watchedRunning[service] = false
		c.Unlock()
	}()

	var a, b int

	for {
		// exit early if already dead
		if c.quit() {
			return
		}

		// jitter before starting
		j := rand.Int63n(100)
		time.Sleep(time.Duration(j) * time.Millisecond)

		// create new watcher
		w, err := c.Watch(registry.WatchService(service))
		if err != nil {
			if c.quit() {
				return
			}

			d := backoff(a)
			c.setStatus(err)

			if a > 3 {
				logger.Logf(log.DebugLevel, "rcache: %v backing off %v", err, d)
				a = 0
			}

			time.Sleep(d)
			a++

			continue
		}

		// reset a
		a = 0

		// watch blocks until the watcher errors; it never returns nil.
		// ponytail: no err-nil check, quit check first
		watchErr := c.watch(w)
		if c.quit() {
			return
		}

		d := backoff(b)
		c.setStatus(watchErr)

		if b > 3 {
			logger.Logf(log.DebugLevel, "rcache: %v backing off %v", watchErr, d)
			b = 0
		}

		time.Sleep(d)
		b++

		continue
	}
}

// watch loops the next event and calls update
// it returns if there's an error.
func (c *cache) watch(w registry.Watcher) error {
	// used to stop the watch
	stop := make(chan bool)

	// manage this loop
	go func() {
		defer w.Stop()

		select {
		// wait for exit
		case <-c.exit:
			return
		// we've been stopped
		case <-stop:
			return
		}
	}()

	for {
		res, err := w.Next()
		if err != nil {
			close(stop)
			return err
		}

		// reset the error status since we succeeded
		if err := c.getStatus(); err != nil {
			// reset status
			c.setStatus(nil)
		}

		c.update(res)
	}
}

func (c *cache) GetService(service string, opts ...registry.GetOption) ([]*registry.Service, error) {
	// get the service
	services, err := c.get(service)
	if err != nil {
		return nil, err
	}

	// if there's nothing return err
	if len(services) == 0 {
		return nil, registry.ErrNotFound
	}

	// return services
	return services, nil
}

func (c *cache) Stop() {
	c.Lock()
	defer c.Unlock()

	select {
	case <-c.exit:
		return
	default:
		close(c.exit)
	}
}

func (c *cache) String() string {
	return "cache"
}

// New returns a new cache.
func New(r registry.Registry, opts ...Option) Cache {

	options := Options{
		TTL:                  DefaultTTL,
		MinimumRetryInterval: DefaultMinimumRetryInterval,
		Logger:               log.DefaultLogger,
	}

	for _, o := range opts {
		o(&options)
	}

	return &cache{
		Registry:           r,
		opts:               options,
		watched:            make(map[string]bool),
		watchedRunning:     make(map[string]bool),
		cache:              make(map[string][]*registry.Service),
		ttls:               make(map[string]time.Time),
		nttls:              make(map[string]map[string]time.Time),
		lastRefreshAttempt: make(map[string]refreshAttempt),
		exit:               make(chan bool),
	}
}
