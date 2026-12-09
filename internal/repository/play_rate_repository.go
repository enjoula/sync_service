package repository

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"video-service/pkg/infrastructure/cache"

	"github.com/redis/go-redis/v9"
)

const (
	playRateBanPrefix        = "play_rate:ban:"
	playRateUserPrefix       = "play_rate:user:"
	playRateIPPrefix         = "play_rate:ip:"
	playRateViolationsPrefix = "play_rate:violations:"
)

// PlayRateKind 封控记录类型
const (
	PlayRateKindBan        = "ban"
	PlayRateKindUser       = "user"
	PlayRateKindIP         = "ip"
	PlayRateKindViolations = "violations"
)

// PlayRateRecord 一条封控 Redis 记录
type PlayRateRecord struct {
	Key         string     `json:"key"`
	Kind        string     `json:"kind"`
	KindLabel   string     `json:"kind_label"`
	IP          string     `json:"ip,omitempty"`
	UserID      int64      `json:"user_id,omitempty"`
	Username    string     `json:"username,omitempty"`
	Nickname    string     `json:"nickname,omitempty"`
	RedisType   string     `json:"redis_type"`
	Value       string     `json:"value,omitempty"`
	Count       int64      `json:"count"`
	TTLSeconds  int64      `json:"ttl_seconds"` // -1 表示无过期；-2 表示不存在
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	FirstSeenAt *time.Time `json:"first_seen_at,omitempty"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
}

// PlayRateListFilter 列表筛选
type PlayRateListFilter struct {
	Kind   string
	IP     string
	UserID int64
	Page   int
	Size   int
}

// PlayRateRepository 播放封控 Redis 访问
type PlayRateRepository interface {
	List(ctx context.Context, filter PlayRateListFilter) ([]PlayRateRecord, int64, error)
	Get(ctx context.Context, key string) (*PlayRateRecord, error)
	Update(ctx context.Context, key string, ttlSeconds *int64, count *int64) (*PlayRateRecord, error)
	Delete(ctx context.Context, key string, resetRelated bool) (int64, error)
}

type playRateRepository struct{}

// NewPlayRateRepository 创建封控仓库
func NewPlayRateRepository() PlayRateRepository {
	return &playRateRepository{}
}

func (r *playRateRepository) List(ctx context.Context, filter PlayRateListFilter) ([]PlayRateRecord, int64, error) {
	if cache.Rdb == nil {
		return nil, 0, fmt.Errorf("Redis 未初始化")
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Size <= 0 {
		filter.Size = 20
	}
	if filter.Size > 100 {
		filter.Size = 100
	}

	patterns := patternsForKind(filter.Kind)
	keys := make([]string, 0, 256)
	seen := map[string]struct{}{}
	for _, pattern := range patterns {
		found, err := scanKeys(ctx, pattern)
		if err != nil {
			return nil, 0, err
		}
		for _, key := range found {
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}

	records := make([]PlayRateRecord, 0, len(keys))
	for _, key := range keys {
		rec, err := r.loadRecord(ctx, key)
		if err != nil {
			if err == redis.Nil {
				continue
			}
			return nil, 0, err
		}
		if rec == nil {
			continue
		}
		if !matchFilter(*rec, filter) {
			continue
		}
		records = append(records, *rec)
	}

	sort.Slice(records, func(i, j int) bool {
		ki := kindOrder(records[i].Kind)
		kj := kindOrder(records[j].Kind)
		if ki != kj {
			return ki < kj
		}
		if records[i].TTLSeconds != records[j].TTLSeconds {
			return records[i].TTLSeconds > records[j].TTLSeconds
		}
		return records[i].Key < records[j].Key
	})

	total := int64(len(records))
	start := (filter.Page - 1) * filter.Size
	if start >= len(records) {
		return []PlayRateRecord{}, total, nil
	}
	end := start + filter.Size
	if end > len(records) {
		end = len(records)
	}
	return records[start:end], total, nil
}

func (r *playRateRepository) Get(ctx context.Context, key string) (*PlayRateRecord, error) {
	if cache.Rdb == nil {
		return nil, fmt.Errorf("Redis 未初始化")
	}
	key = strings.TrimSpace(key)
	if !isAllowedPlayRateKey(key) {
		return nil, fmt.Errorf("非法封控 key")
	}
	return r.loadRecord(ctx, key)
}

func (r *playRateRepository) Update(ctx context.Context, key string, ttlSeconds *int64, count *int64) (*PlayRateRecord, error) {
	if cache.Rdb == nil {
		return nil, fmt.Errorf("Redis 未初始化")
	}
	key = strings.TrimSpace(key)
	if !isAllowedPlayRateKey(key) {
		return nil, fmt.Errorf("非法封控 key")
	}

	rec, err := r.loadRecord(ctx, key)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, redis.Nil
	}

	switch rec.Kind {
	case PlayRateKindBan:
		ttl := int64(10800)
		if ttlSeconds != nil {
			ttl = *ttlSeconds
		}
		if ttl <= 0 {
			return nil, fmt.Errorf("封禁时长必须大于 0 秒")
		}
		// 保留触发用户 ID（旧数据可能仍是 "1"）
		banVal := strings.TrimSpace(rec.Value)
		if banVal == "" {
			banVal = "1"
		}
		if err := cache.Rdb.Set(ctx, key, banVal, time.Duration(ttl)*time.Second).Err(); err != nil {
			return nil, err
		}
	case PlayRateKindViolations:
		if count != nil {
			if *count < 0 {
				return nil, fmt.Errorf("违规次数不能为负数")
			}
			if err := cache.Rdb.Set(ctx, key, strconv.FormatInt(*count, 10), 0).Err(); err != nil {
				return nil, err
			}
		}
		if ttlSeconds != nil {
			if *ttlSeconds <= 0 {
				return nil, fmt.Errorf("TTL 必须大于 0 秒")
			}
			if err := cache.Rdb.Expire(ctx, key, time.Duration(*ttlSeconds)*time.Second).Err(); err != nil {
				return nil, err
			}
		}
	case PlayRateKindUser, PlayRateKindIP:
		if count != nil {
			return nil, fmt.Errorf("窗口记录不支持直接改次数，请删除后由业务重建，或仅修改 TTL")
		}
		if ttlSeconds == nil {
			return nil, fmt.Errorf("请提供 TTL 秒数")
		}
		if *ttlSeconds <= 0 {
			return nil, fmt.Errorf("TTL 必须大于 0 秒")
		}
		if err := cache.Rdb.Expire(ctx, key, time.Duration(*ttlSeconds)*time.Second).Err(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("不支持的记录类型")
	}

	return r.loadRecord(ctx, key)
}

func (r *playRateRepository) Delete(ctx context.Context, key string, resetRelated bool) (int64, error) {
	if cache.Rdb == nil {
		return 0, fmt.Errorf("Redis 未初始化")
	}
	key = strings.TrimSpace(key)
	if !isAllowedPlayRateKey(key) {
		return 0, fmt.Errorf("非法封控 key")
	}

	rec, err := r.loadRecord(ctx, key)
	if err != nil && err != redis.Nil {
		return 0, err
	}

	toDelete := []string{key}
	if resetRelated && rec != nil && rec.Kind == PlayRateKindBan && rec.IP != "" {
		toDelete = append(toDelete, playRateIPPrefix+rec.IP)
		violKeys, scanErr := scanKeys(ctx, playRateViolationsPrefix+"*:"+rec.IP)
		if scanErr != nil {
			return 0, scanErr
		}
		// 精确匹配后缀，避免 IP 前缀误删
		for _, vk := range violKeys {
			if strings.HasSuffix(vk, ":"+rec.IP) {
				toDelete = append(toDelete, vk)
			}
		}
	}

	n, err := cache.Rdb.Del(ctx, uniqueStrings(toDelete)...).Result()
	return n, err
}

func (r *playRateRepository) loadRecord(ctx context.Context, key string) (*PlayRateRecord, error) {
	kind, ip, userID, ok := parsePlayRateKey(key)
	if !ok {
		return nil, nil
	}

	typ, err := cache.Rdb.Type(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	if typ == "none" {
		return nil, redis.Nil
	}

	ttl, err := cache.Rdb.TTL(ctx, key).Result()
	if err != nil {
		return nil, err
	}

	rec := &PlayRateRecord{
		Key:       key,
		Kind:      kind,
		KindLabel: kindLabel(kind),
		IP:        ip,
		UserID:    userID,
		RedisType: typ,
	}
	// go-redis: 有过期=正秒数；无过期=-1s；不存在=-2s
	sec := int64(ttl / time.Second)
	rec.TTLSeconds = sec
	if sec > 0 {
		exp := time.Now().Add(time.Duration(sec) * time.Second)
		rec.ExpiresAt = &exp
	}

	switch typ {
	case "string":
		val, err := cache.Rdb.Get(ctx, key).Result()
		if err != nil && err != redis.Nil {
			return nil, err
		}
		rec.Value = val
		if kind == PlayRateKindViolations {
			if n, err := strconv.ParseInt(val, 10, 64); err == nil {
				rec.Count = n
			}
		} else if kind == PlayRateKindBan {
			rec.Count = 1
			// 新封禁值格式 uid:{userID}；旧数据可能是 "1"
			rec.UserID = parseBanTriggerUserID(val)
		}
	case "zset":
		count, err := cache.Rdb.ZCard(ctx, key).Result()
		if err != nil {
			return nil, err
		}
		rec.Count = count
		if count > 0 {
			oldest, err := cache.Rdb.ZRangeWithScores(ctx, key, 0, 0).Result()
			if err != nil {
				return nil, err
			}
			newest, err := cache.Rdb.ZRevRangeWithScores(ctx, key, 0, 0).Result()
			if err != nil {
				return nil, err
			}
			if len(oldest) > 0 {
				t := time.UnixMilli(int64(oldest[0].Score))
				rec.FirstSeenAt = &t
			}
			if len(newest) > 0 {
				t := time.UnixMilli(int64(newest[0].Score))
				rec.LastSeenAt = &t
			}
		}
	}

	return rec, nil
}

func patternsForKind(kind string) []string {
	// 管理后台列表仅展示 IP 封禁；其它窗口/违规 key 不进入列表
	_ = kind
	return []string{playRateBanPrefix + "*"}
}

func matchFilter(rec PlayRateRecord, filter PlayRateListFilter) bool {
	if kind := strings.TrimSpace(filter.Kind); kind != "" && rec.Kind != kind {
		return false
	}
	if ip := strings.TrimSpace(filter.IP); ip != "" && !strings.Contains(rec.IP, ip) {
		return false
	}
	if filter.UserID > 0 && rec.UserID != filter.UserID {
		return false
	}
	return true
}

func kindOrder(kind string) int {
	switch kind {
	case PlayRateKindBan:
		return 0
	case PlayRateKindViolations:
		return 1
	case PlayRateKindIP:
		return 2
	case PlayRateKindUser:
		return 3
	default:
		return 9
	}
}

func parseBanTriggerUserID(val string) int64 {
	val = strings.TrimSpace(val)
	if strings.HasPrefix(val, "uid:") {
		id, err := strconv.ParseInt(val[4:], 10, 64)
		if err != nil || id <= 0 {
			return 0
		}
		return id
	}
	return 0
}

func kindLabel(kind string) string {
	switch kind {
	case PlayRateKindBan:
		return "IP封禁"
	case PlayRateKindViolations:
		return "连续违规"
	case PlayRateKindIP:
		return "IP窗口"
	case PlayRateKindUser:
		return "账号窗口"
	default:
		return kind
	}
}

func isAllowedPlayRateKey(key string) bool {
	return strings.HasPrefix(key, playRateBanPrefix) ||
		strings.HasPrefix(key, playRateUserPrefix) ||
		strings.HasPrefix(key, playRateIPPrefix) ||
		strings.HasPrefix(key, playRateViolationsPrefix)
}

func parsePlayRateKey(key string) (kind, ip string, userID int64, ok bool) {
	switch {
	case strings.HasPrefix(key, playRateBanPrefix):
		ip = strings.TrimPrefix(key, playRateBanPrefix)
		if ip == "" {
			return "", "", 0, false
		}
		return PlayRateKindBan, ip, 0, true
	case strings.HasPrefix(key, playRateIPPrefix):
		ip = strings.TrimPrefix(key, playRateIPPrefix)
		if ip == "" {
			return "", "", 0, false
		}
		return PlayRateKindIP, ip, 0, true
	case strings.HasPrefix(key, playRateUserPrefix):
		idStr := strings.TrimPrefix(key, playRateUserPrefix)
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			return "", "", 0, false
		}
		return PlayRateKindUser, "", id, true
	case strings.HasPrefix(key, playRateViolationsPrefix):
		rest := strings.TrimPrefix(key, playRateViolationsPrefix)
		idx := strings.IndexByte(rest, ':')
		if idx <= 0 || idx == len(rest)-1 {
			return "", "", 0, false
		}
		id, err := strconv.ParseInt(rest[:idx], 10, 64)
		if err != nil || id <= 0 {
			return "", "", 0, false
		}
		return PlayRateKindViolations, rest[idx+1:], id, true
	default:
		return "", "", 0, false
	}
}

func scanKeys(ctx context.Context, pattern string) ([]string, error) {
	var (
		cursor uint64
		out    []string
	)
	for {
		keys, next, err := cache.Rdb.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, err
		}
		out = append(out, keys...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return out, nil
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
