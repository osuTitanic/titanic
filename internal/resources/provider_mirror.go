package resources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/osuTitanic/titanic/internal/config"
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/repositories"
	"github.com/osuTitanic/titanic/internal/schemas"
	"github.com/redis/go-redis/v9"
)

// MirrorResolver receives beatmap resources from external mirrors over HTTP.
// It uses a round-robin system to rotate between mirrors & handles rate limits.
type MirrorResolver struct {
	config  *config.Config
	logger  *slog.Logger
	cache   *redis.Client
	mirrors *repositories.ResourceMirrorRepository
	server  constants.BeatmapServer
	session *httpSession
}

func NewMirrorResolver(
	server constants.BeatmapServer,
	cfg *config.Config,
	cache *redis.Client,
	mirrors *repositories.ResourceMirrorRepository,
) *MirrorResolver {
	return &MirrorResolver{
		logger:  slog.Default().With("component", "BeatmapMirror"),
		config:  cfg,
		cache:   cache,
		mirrors: mirrors,
		server:  server,
	}
}

func (resolver *MirrorResolver) Setup(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	userAgent := fmt.Sprintf("osuTitanic (%s)", resolver.config.DomainName)
	resolver.session = createHttpSession(userAgent)
	return nil
}

func (resolver *MirrorResolver) Osz(ctx context.Context, setId int, noVideo bool) (io.ReadCloser, int64, error) {
	resolver.logger.Debug(
		"Downloading osz...",
		"set_id", setId,
	)

	resourceType := constants.BeatmapResourceTypeOsz
	if noVideo {
		resourceType = constants.BeatmapResourceTypeOszNoVideo
	}

	return resolver.FetchStream(ctx, resourceType, setId)
}

func (resolver *MirrorResolver) Osu(ctx context.Context, beatmapId int) (io.ReadCloser, error) {
	resolver.logger.Debug(
		"Downloading beatmap...",
		"beatmap_id", beatmapId,
	)

	mirrors, err := resolver.mirrors.FetchByTypeAll(constants.BeatmapResourceTypeBeatmap)
	if err != nil {
		return nil, err
	}

	// Special case for beatmaps: we want to check titanic first for beatmaps
	// TODO: Remove this special case & make the download_server consistent
	stream, _, err := resolver.FetchStreamFromMirrors(ctx, beatmapId, mirrors)
	return stream, err
}

func (resolver *MirrorResolver) Preview(ctx context.Context, setId int) (io.ReadCloser, error) {
	resolver.logger.Debug("Downloading preview...", "set_id", setId)
	stream, _, err := resolver.FetchStream(ctx, constants.BeatmapResourceTypeAudio, setId)
	return stream, err
}

func (resolver *MirrorResolver) Background(ctx context.Context, setId int, large bool) (io.ReadCloser, error) {
	resolver.logger.Debug("Downloading background...", "set_id", setId)

	resourceType := constants.BeatmapResourceTypeThumbnail
	if large {
		resourceType = constants.BeatmapResourceTypeBackground
	}

	stream, _, err := resolver.FetchStream(ctx, resourceType, setId)
	return stream, err
}

// FetchStream resolves the mirrors for the given resource type and returns a
// stream to the first mirror that responds successfully.
func (resolver *MirrorResolver) FetchStream(ctx context.Context, resourceType constants.BeatmapResourceType, setId int) (io.ReadCloser, int64, error) {
	mirrors := resolver.ResolveMirrors(ctx, resourceType, resolver.server)
	return resolver.FetchStreamFromMirrors(ctx, setId, mirrors)
}

// FetchStreamFromMirrors iterates through the provided mirrors, returning a stream
// from the first mirror that responds successfully.
func (resolver *MirrorResolver) FetchStreamFromMirrors(ctx context.Context, setId int, mirrors []*schemas.BeatmapMirror) (io.ReadCloser, int64, error) {
	if len(mirrors) == 0 {
		return nil, 0, ErrNoMirrorsAvailable
	}

	for _, mirror := range mirrors {
		response := resolver.PerformMirrorRequest(
			ctx,
			resolveMirrorUrl(mirror.Url, setId),
			mirror,
		)
		if response == nil {
			continue
		}

		if response.ContentLength == 0 {
			response.Body.Close()
			continue
		}
		return response.Body, response.ContentLength, nil
	}

	return nil, 0, ErrResourceNotFound
}

// PerformMirrorRequest sends a request to a single mirror, returning its
// response or nil if the mirror is unavailable, rate limited or errored out.
func (resolver *MirrorResolver) PerformMirrorRequest(ctx context.Context, url string, mirror *schemas.BeatmapMirror) *http.Response {
	if resolver.CheckRatelimit(ctx, mirror.Url) {
		return nil
	}
	response, err := resolver.session.Get(ctx, url)

	if errors.Is(err, context.Canceled) {
		resolver.logger.Debug(
			"Mirror request canceled",
			"url", url, "error", err.Error(),
		)
		return nil
	}
	if err != nil {
		resolver.logger.Error(
			"Failed to send request",
			"url", url, "error", err.Error(),
		)
		return nil
	}

	ratelimitRemaining, hasRemaining := resolveHeaderInt(response, "X-Ratelimit-Remaining")
	ratelimitReset := resolveHeaderRatelimit(response, "X-Ratelimit-Reset")

	if hasRemaining && ratelimitRemaining <= 1 {
		resolver.logger.Warn(
			"Remaining units low, blocking mirror",
			"mirror", mirror.Url, "seconds", ratelimitReset,
		)
		resolver.SetRatelimit(ctx, mirror.Url, ratelimitReset)
	}

	dailyRemaining, hasDaily := resolveHeaderInt(response, "X-Daily-Remaining")
	dailyReset := resolveHeaderRatelimit(response, "X-Ratelimit-Daily-Reset")

	if hasDaily && dailyRemaining <= 1 {
		resolver.logger.Warn(
			"Daily limit reached on mirror",
			"mirror", mirror.Url, "seconds", dailyReset,
		)
		resolver.SetRatelimit(ctx, mirror.Url, dailyReset)
	}

	if response.StatusCode == http.StatusTooManyRequests {
		retry := resolveHeaderRatelimit(response, "Retry-After")
		resolver.logger.Warn(
			"Rate limited on mirror",
			"mirror", mirror.Url, "seconds", retry,
		)
		resolver.SetRatelimit(ctx, mirror.Url, retry)
		response.Body.Close()
		return nil
	}

	if response.StatusCode == http.StatusForbidden {
		resolver.logger.Warn(
			"Access forbidden on mirror",
			"mirror", mirror.Url,
		)
		resolver.SetRatelimit(ctx, mirror.Url, 3600*24) // try again in a day
		response.Body.Close()
		return nil
	}

	if response.StatusCode < 200 || response.StatusCode >= 400 {
		resolver.LogError(response.Request.URL.String(), response.StatusCode)
		response.Body.Close()
		return nil
	}

	return response
}

// CheckRatelimit reports whether the given mirror is currently rate limited.
func (resolver *MirrorResolver) CheckRatelimit(ctx context.Context, rawUrl string) bool {
	domain := resolveMirrorDomain(rawUrl)
	key := fmt.Sprintf("ratelimit:%s", domain)

	exists, err := resolver.cache.Exists(ctx, key).Result()
	return err == nil && exists > 0
}

// SetRatelimit blocks the given mirror for the provided number of seconds.
func (resolver *MirrorResolver) SetRatelimit(ctx context.Context, rawUrl string, seconds int) {
	if seconds <= 0 {
		seconds = 120
	}
	domain := resolveMirrorDomain(rawUrl)

	resolver.cache.Set(
		ctx,
		fmt.Sprintf("ratelimit:%s", domain), 1,
		time.Duration(seconds)*time.Second,
	)
	resolver.logger.Warn(
		"Rate limited mirror",
		"mirror", domain, "seconds", seconds,
	)
}

// ResolveMirrors returns the mirrors for the given type & server, rotated by a
// round-robin index and filtered to exclude rate limited mirrors.
func (resolver *MirrorResolver) ResolveMirrors(ctx context.Context, resourceType constants.BeatmapResourceType, server constants.BeatmapServer) []*schemas.BeatmapMirror {
	roundRobinKey := fmt.Sprintf("roundrobin:%d:%d", resourceType, server)
	index := resolver.RoundRobinIndex(ctx, roundRobinKey)

	available, err := resolver.mirrors.FetchByType(resourceType, server)
	if err != nil {
		resolver.logger.Error(
			"Failed to fetch mirrors",
			"error", err.Error(),
		)
		return nil
	}

	mirrors := make([]*schemas.BeatmapMirror, 0, len(available))
	for _, mirror := range available {
		if resolver.CheckRatelimit(ctx, mirror.Url) {
			continue
		}
		mirrors = append(mirrors, mirror)
	}
	if len(mirrors) == 0 {
		return nil
	}

	index = index % len(mirrors)
	nextIndex := (index + 1) % len(mirrors)

	resolver.cache.Set(
		ctx,
		roundRobinKey,
		nextIndex, 60*time.Second,
	)
	return append(mirrors[index:], mirrors[:index]...)
}

func (resolver *MirrorResolver) RoundRobinIndex(ctx context.Context, key string) int {
	value, err := resolver.cache.Get(ctx, key).Result()
	if err != nil {
		return 0
	}

	index, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return index
}

func (resolver *MirrorResolver) LogError(url string, statusCode int) {
	if url == "" || statusCode == 0 {
		return
	}

	if statusCode == http.StatusNotFound {
		resolver.logger.Debug(
			"Failed to find resource",
			"url", url, "status", statusCode,
		)
		return
	}

	resolver.logger.Error(
		"Error while sending request",
		"url", url, "status", statusCode,
	)
}

func resolveMirrorUrl(rawUrl string, id int) string {
	return strings.ReplaceAll(rawUrl, "{}", strconv.Itoa(id))
}

func resolveMirrorDomain(rawUrl string) string {
	parsed, err := url.Parse(resolveMirrorUrl(rawUrl, 0))
	if err != nil {
		return rawUrl
	}
	return parsed.Host
}

func resolveHeaderInt(response *http.Response, header string) (int, bool) {
	value := response.Header.Get(header)
	if value == "" {
		return 0, false
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func resolveHeaderInt64(response *http.Response, header string) (int64, bool) {
	value := response.Header.Get(header)
	if value == "" {
		return 0, false
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func resolveHeaderDate(response *http.Response, header string) (time.Time, bool) {
	value := response.Header.Get(header)
	if value == "" {
		return time.Time{}, false
	}

	parsed, err := http.ParseTime(value)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func resolveHeaderDateSeconds(response *http.Response, header string) int {
	reset, ok := resolveHeaderDate(response, header)
	if !ok {
		return 0
	}

	delay := time.Until(reset)
	seconds := int(delay / time.Second)
	if delay%time.Second > 0 {
		seconds++
	}
	return seconds
}

func resolveHeaderRatelimit(response *http.Response, header string) int {
	const defaultSeconds = 120
	const maxSeconds = 7 * 24 * 60 * 60

	// try to parse whatever the hell the server responds with
	// could be a unix timestamp, regular seconds or a date string

	seconds := resolveHeaderDateSeconds(response, header)
	if seconds > 0 {
		return int(min(int64(seconds), maxSeconds))
	}

	seconds, ok := resolveHeaderInt(response, header)
	if !ok {
		return defaultSeconds
	}
	if seconds <= 0 {
		return defaultSeconds
	}
	// TODO: unix timestamps
	return int(min(seconds, maxSeconds))
}
