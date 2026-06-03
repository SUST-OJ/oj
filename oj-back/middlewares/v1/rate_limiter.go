package v1_middlewares

import (
	"crypto/sha1"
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

// Redis Lua script for Token Bucket Rate Limiter.
// KEYS[1]: rate limit key
// ARGV[1]: current timestamp (milliseconds)
// ARGV[2]: rate limit (tokens per second)
// ARGV[3]: burst capacity (max tokens)
const tokenBucketLua = `
local key = KEYS[1]
local now = tonumber(ARGV[1])      -- current time in milliseconds
local rate = tonumber(ARGV[2])     -- rate in tokens per second
local capacity = tonumber(ARGV[3]) -- burst capacity

local data = redis.call('hmget', key, 'tokens', 'last_updated')
local tokens = tonumber(data[1])
local last_updated = tonumber(data[2])

if not tokens or not last_updated then
    tokens = capacity
    last_updated = now
else
    local elapsed = now - last_updated
    if elapsed > 0 then
        local generated = elapsed * (rate / 1000.0)
        tokens = math.min(capacity, tokens + generated)
    end
end

if tokens >= 1 then
    tokens = tokens - 1
    redis.call('hset', key, 'tokens', tokens, 'last_updated', now)
    
    -- Keep key alive long enough to fully regenerate all tokens
    local ttl = math.ceil(capacity / rate)
    if ttl < 60 then ttl = 60 end
    redis.call('expire', key, ttl)
    return 1
else
    return 0
end
`

var tokenBucketSHA string

func init() {
	// Pre-compute Lua script SHA for EVALSHA performance optimization
	hash := sha1.Sum([]byte(tokenBucketLua))
	tokenBucketSHA = hex.EncodeToString(hash[:])
}

// RateLimit creates a Gin middleware that limits requests per IP.
// r: limit rate (tokens per second), b: burst capacity.
func RateLimit(r rate.Limit, b int) gin.HandlerFunc {
	fallbackLimiter := NewFallbackIPRateLimiter(r, b)

	return func(c *gin.Context) {
		ip := c.ClientIP()
		key := "ratelimit:" + c.FullPath() + ":" + ip

		rdb := services.RedisClient
		if rdb != nil {
			nowMilli := time.Now().UnixMilli()
			rateLimitVal := float64(r)

			// Try to execute EVALSHA first for maximum performance
			res, err := rdb.EvalSha(c.Request.Context(), tokenBucketSHA, []string{key}, nowMilli, rateLimitVal, b).Result()
			if err != nil && isNoScriptError(err) {
				// Fallback to full EVAL if script is not loaded in Redis cache yet
				res, err = rdb.Eval(c.Request.Context(), tokenBucketLua, []string{key}, nowMilli, rateLimitVal, b).Result()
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

// UserRateLimit creates a Gin middleware that limits requests per authenticated user.
// If the user is not authenticated, it falls back to IP-based limiting.
// r: limit rate (tokens per second), b: burst capacity.
func UserRateLimit(r rate.Limit, b int) gin.HandlerFunc {
	fallbackLimiter := NewFallbackIPRateLimiter(r, b)

	return func(c *gin.Context) {
		var limitKey string
		var rawIP string = c.ClientIP()

		if val, exists := c.Get("current_user"); exists {
			if user, ok := val.(v1_models.User); ok {
				limitKey = "user_ratelimit:" + c.FullPath() + ":" + user.ID.String()
			}
		}

		if limitKey == "" {
			limitKey = "ratelimit:" + c.FullPath() + ":" + rawIP
		}

		rdb := services.RedisClient
		if rdb != nil {
			nowMilli := time.Now().UnixMilli()
			rateLimitVal := float64(r)

			// Try to execute EVALSHA first for maximum performance
			res, err := rdb.EvalSha(c.Request.Context(), tokenBucketSHA, []string{limitKey}, nowMilli, rateLimitVal, b).Result()
			if err != nil && isNoScriptError(err) {
				// Fallback to full EVAL if script is not loaded in Redis cache yet
				res, err = rdb.Eval(c.Request.Context(), tokenBucketLua, []string{limitKey}, nowMilli, rateLimitVal, b).Result()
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
			slog.WarnContext(c.Request.Context(), "Redis rate limiter error, falling back to memory limiter", "error", err, "key", limitKey)
		}

		// Fallback in-memory rate limiting using limitKey as the identifier
		lim := fallbackLimiter.GetLimiter(limitKey)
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
