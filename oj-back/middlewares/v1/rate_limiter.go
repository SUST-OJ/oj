package v1_middlewares

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	v1_models "sust-oj/back/models/v1"
	"sust-oj/back/services"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// Fallback in-memory client
type fallbackClient struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// FallbackIPRateLimiter manages in-memory rate limiters if Redis is down.
type FallbackIPRateLimiter struct {
	mu      sync.RWMutex
	clients map[string]*fallbackClient
	r       rate.Limit
	b       int
}

func NewFallbackIPRateLimiter(r rate.Limit, b int) *FallbackIPRateLimiter {
	lim := &FallbackIPRateLimiter{
		clients: make(map[string]*fallbackClient),
		r:       r,
		b:       b,
	}
	go lim.cleanupClients()
	return lim
}

func (i *FallbackIPRateLimiter) GetLimiter(ip string) *rate.Limiter {
	i.mu.Lock()
	defer i.mu.Unlock()

	c, exists := i.clients[ip]
	if !exists {
		lim := rate.NewLimiter(i.r, i.b)
		i.clients[ip] = &fallbackClient{limiter: lim, lastSeen: time.Now()}
		return lim
	}

	c.lastSeen = time.Now()
	return c.limiter
}

func (i *FallbackIPRateLimiter) cleanupClients() {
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

// Redis Lua script for Sliding Window Log Rate Limiter.
// KEYS[1]: rate limit key
// ARGV[1]: current timestamp (nanoseconds)
// ARGV[2]: window size (nanoseconds)
// ARGV[3]: request limit count
const slidingWindowLua = `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])

local clearBefore = now - window

-- Remove old requests
redis.call('zremrangebyscore', key, 0, clearBefore)

-- Count current requests in window
local count = redis.call('zcard', key)

if count < limit then
    -- Add current request (using timestamp as score and member)
    redis.call('zadd', key, now, now)
    
    -- Expire key after window (converted to seconds) to clean up naturally
    local expireSeconds = math.ceil(window / 1000000000)
    if expireSeconds < 1 then expireSeconds = 1 end
    redis.call('expire', key, expireSeconds)
    return 1
else
    return 0
end
`

var slidingWindowSHA string

func init() {
	// Pre-compute Lua script SHA for EVALSHA performance optimization
	hash := sha256.Sum256([]byte(slidingWindowLua))
	slidingWindowSHA = hex.EncodeToString(hash[:])
}

// RateLimit creates a Gin middleware that limits requests per IP.
// r: limit rate (tokens per second), b: burst capacity (max requests in window).
func RateLimit(r rate.Limit, b int) gin.HandlerFunc {
	// Convert tokens per second rate to a window size in seconds.
	windowSeconds := int64(1)
	if r > 0 {
		windowSeconds = int64(1 / float64(r))
	}
	if windowSeconds < 1 {
		windowSeconds = 1
	}

	fallbackLimiter := NewFallbackIPRateLimiter(r, b)

	return func(c *gin.Context) {
		ip := c.ClientIP()
		key := "ratelimit:" + c.FullPath() + ":" + ip

		rdb := services.RedisClient
		if rdb != nil {
			nowNano := time.Now().UnixNano()
			windowNano := windowSeconds * 1000000000

			// Try to execute EVALSHA first for maximum performance
			res, err := rdb.EvalSha(c.Request.Context(), slidingWindowSHA, []string{key}, nowNano, windowNano, b).Result()
			if err != nil && isNoScriptError(err) {
				// Fallback to full EVAL if script is not loaded in Redis cache yet
				res, err = rdb.Eval(c.Request.Context(), slidingWindowLua, []string{key}, nowNano, windowNano, b).Result()
			}

			if err == nil {
				allowed := res.(int64) == 1
				if !allowed {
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
				return
			}

			// If Redis has an execution error, log and fallback to in-memory limiter
			slog.WarnContext(c.Request.Context(), "Redis rate limiter error, falling back to memory limiter", "error", err, "ip", ip)
		}

		// Fallback in-memory rate limiting
		lim := fallbackLimiter.GetLimiter(ip)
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

func isNoScriptError(err error) bool {
	return err != nil && (err.Error() == "NOSCRIPT No matching script. Please use EVAL." || stringsHasPrefix(err.Error(), "NOSCRIPT"))
}

func stringsHasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}
