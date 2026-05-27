package v1_middlewares

import (
	"net/http"
	v1_models "sust-oj/back/models/v1"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type client struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// IPRateLimiter manages IP-based token bucket rate limiters.
type IPRateLimiter struct {
	mu      sync.RWMutex
	clients map[string]*client
	r       rate.Limit
	b       int
}

// NewIPRateLimiter creates a new rate limiter manager and starts a background cleanup worker.
func NewIPRateLimiter(r rate.Limit, b int) *IPRateLimiter {
	limiter := &IPRateLimiter{
		clients: make(map[string]*client),
		r:       r,
		b:       b,
	}

	// Periodically clean up idle clients to prevent memory leaks
	go limiter.cleanupClients()

	return limiter
}

// GetLimiter retrieves or creates the rate limiter for a specific client IP.
func (i *IPRateLimiter) GetLimiter(ip string) *rate.Limiter {
	i.mu.Lock()
	defer i.mu.Unlock()

	c, exists := i.clients[ip]
	if !exists {
		lim := rate.NewLimiter(i.r, i.b)
		i.clients[ip] = &client{limiter: lim, lastSeen: time.Now()}
		return lim
	}

	c.lastSeen = time.Now()
	return c.limiter
}

func (i *IPRateLimiter) cleanupClients() {
	for {
		time.Sleep(10 * time.Minute)
		i.mu.Lock()
		for ip, c := range i.clients {
			if time.Since(c.lastSeen) > 30*time.Minute {
				delete(i.clients, ip)
			}
		}
		i.mu.Unlock()
	}
}

// RateLimit creates a Gin middleware that limits requests per IP.
// r: limit rate (tokens per second), b: burst capacity.
func RateLimit(r rate.Limit, b int) gin.HandlerFunc {
	limiter := NewIPRateLimiter(r, b)
	return func(c *gin.Context) {
		ip := c.ClientIP()
		lim := limiter.GetLimiter(ip)
		if !lim.Allow() {
			c.JSON(http.StatusTooManyRequests, v1_models.StatusResponse{
				Success: false,
				Error: &v1_models.ApiError{
					Message: "Too many requests. Please try again later.",
				},
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
