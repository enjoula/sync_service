// service 包提供业务逻辑层
package service

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"video-service/internal/model"
	"video-service/internal/pkg/utils"
	"video-service/internal/repository"
	"video-service/pkg/infrastructure/config"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// DoubanItem 豆瓣列表项
type DoubanItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Rating struct {
		Value float64 `json:"value"`
	} `json:"rating"`
	Pic struct {
		Normal string `json:"normal"`
	} `json:"pic"`
}

// DoubanListResponse 豆瓣列表响应
type DoubanListResponse struct {
	Items []DoubanItem `json:"items"`
}

// SearchResponse 搜索播放地址响应
type SearchResponse struct {
	Results []SearchResult `json:"results"`
}

// SearchResult 搜索结果
type SearchResult struct {
	Title      string      `json:"title"`
	Source     string      `json:"source"`
	SourceName string      `json:"source_name"`
	DoubanID   interface{} `json:"douban_id"`
	Episodes   []string    `json:"episodes"`
}

// parseDoubanID 将 interface{} 类型的 douban_id 统一解析为 int64
func parseDoubanID(v interface{}) (int64, bool) {
	if v == nil {
		return 0, false
	}
	switch val := v.(type) {
	case float64:
		return int64(val), true
	case float32:
		return int64(val), true
	case int:
		return int64(val), true
	case int64:
		return val, true
	case string:
		val = strings.TrimSpace(val)
		if val == "" {
			return 0, false
		}
		id, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return 0, false
		}
		return id, true
	case json.Number:
		id, err := val.Int64()
		if err != nil {
			return 0, false
		}
		return id, true
	default:
		str := strings.TrimSpace(fmt.Sprintf("%v", v))
		id, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			return 0, false
		}
		return id, true
	}
}

// searchSourcePriorityUnknown 表示 source 不在允许范围内（dyttzy / ffzy / ruyi）
const searchSourcePriorityUnknown = 100

func getSearchSourcePriority(source string) int {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "dyttzy":
		return 0
	case "ffzy":
		return 1
	case "ruyi":
		return 2
	default:
		return searchSourcePriorityUnknown
	}
}

// DoubanSyncService 豆瓣同步服务
type DoubanSyncService struct {
	videoRepo   repository.VideoRepository
	episodeRepo repository.EpisodeRepository

	insertedMu       sync.Mutex
	insertedVideoIDs map[int64]struct{}
}

// NewDoubanSyncService 创建豆瓣同步服务实例
func NewDoubanSyncService() *DoubanSyncService {
	return &DoubanSyncService{
		videoRepo:        repository.NewVideoRepository(),
		episodeRepo:      repository.NewEpisodeRepository(),
		insertedVideoIDs: make(map[int64]struct{}),
	}
}

func (s *DoubanSyncService) resetInsertedVideos() {
	s.insertedMu.Lock()
	s.insertedVideoIDs = make(map[int64]struct{})
	s.insertedMu.Unlock()
}

func (s *DoubanSyncService) markInsertedVideo(videoID int64) {
	if videoID == 0 {
		return
	}
	s.insertedMu.Lock()
	s.insertedVideoIDs[videoID] = struct{}{}
	s.insertedMu.Unlock()
}

func (s *DoubanSyncService) snapshotInsertedVideoIDs() []int64 {
	s.insertedMu.Lock()
	defer s.insertedMu.Unlock()
	ids := make([]int64, 0, len(s.insertedVideoIDs))
	for id := range s.insertedVideoIDs {
		ids = append(ids, id)
	}
	return ids
}

// SyncAll 同步所有豆瓣数据
func (s *DoubanSyncService) SyncAll() error {
	zap.L().Info("开始同步豆瓣数据")

	// 第一步：获取最新列表并保存基本信息
	if err := s.fetchAndSaveAllLists(); err != nil {
		zap.L().Error("获取列表失败", zap.Error(err))
		return err
	}

	// 第二步：更新详细信息
	// a. 更新电影详细信息
	if err := s.fetchAndUpdateMovieDetails(); err != nil {
		zap.L().Error("更新电影详情失败", zap.Error(err))
	}

	// b. 更新电视详细信息
	if err := s.fetchAndUpdateTVDetails(); err != nil {
		zap.L().Error("更新电视详情失败", zap.Error(err))
	}

	// c. 更新动漫详细信息（b执行完才能执行）
	if err := s.fetchAndUpdateAnimeDetails(); err != nil {
		zap.L().Error("更新动漫详情失败", zap.Error(err))
	}

	// d. 更新综艺详细信息（b执行完才能执行）
	if err := s.fetchAndUpdateShowDetails(); err != nil {
		zap.L().Error("更新综艺详情失败", zap.Error(err))
	}

	// e. 更新纪录片详细信息（b执行完才能执行）
	if err := s.fetchAndUpdateDocDetails(); err != nil {
		zap.L().Error("更新纪录片详情失败", zap.Error(err))
	}

	// 第三步：搜索剧集并插入 episodes。跳过 status=0 和 is_completed=1。
	if err := s.searchAndSavePlayURLs(); err != nil {
		zap.L().Error("搜索播放地址失败", zap.Error(err))
	}

	// 搜索结束后统一改状态：新插入剧集的上架并标新，集数已齐的标完结，超过 2 天的改为无更新。
	if err := s.finalizeShelfAndIsUpdate(); err != nil {
		zap.L().Error("统一更新视频状态失败", zap.Error(err))
	}

	zap.L().Info("豆瓣数据同步完成")
	return nil
}

// fetchAndSaveAllLists 获取并保存所有列表
func (s *DoubanSyncService) fetchAndSaveAllLists() error {
	// 1. 最新电影列表
	if err := s.fetchAndSaveList(
		"https://m.douban.com/rexxar/api/v2/subject/recent_hot/movie?start=0&limit=100&category=%E6%9C%80%E6%96%B0&type=%E5%85%A8%E9%83%A8",
		"https://movie.douban.com/explore",
		"movie",
		"", // 使用items.type
	); err != nil {
		zap.L().Error("获取电影列表失败", zap.Error(err))
	}

	// 2. 最新电视列表
	if err := s.fetchAndSaveList(
		"https://m.douban.com/rexxar/api/v2/subject/recent_hot/tv?start=0&limit=100&category=tv&type=tv",
		"https://movie.douban.com/tv/",
		"tv",
		"", // 使用items.type
	); err != nil {
		zap.L().Error("获取电视列表失败", zap.Error(err))
	}

	// 3. 动画列表
	if err := s.fetchAndSaveList(
		"https://m.douban.com/rexxar/api/v2/subject/recent_hot/tv?start=0&limit=200&category=tv&type=tv_animation",
		"https://movie.douban.com/tv/",
		"anime",
		"anime", // 固定为anime
	); err != nil {
		zap.L().Error("获取动画列表失败", zap.Error(err))
	}

	// 4. 纪录片列表
	if err := s.fetchAndSaveList(
		"https://m.douban.com/rexxar/api/v2/subject/recent_hot/tv?start=0&limit=200&category=tv&type=tv_documentary",
		"https://movie.douban.com/tv/",
		"doc",
		"doc", // 固定为doc，便于第二步区分
	); err != nil {
		zap.L().Error("获取纪录片列表失败", zap.Error(err))
	}

	// 5. 综艺列表
	if err := s.fetchAndSaveList(
		"https://m.douban.com/rexxar/api/v2/subject/recent_hot/tv?start=0&limit=200&category=show&type=show",
		"https://movie.douban.com/tv/",
		"tvshow",
		"tvshow", // 固定为tvshow
	); err != nil {
		zap.L().Error("获取综艺列表失败", zap.Error(err))
	}

	return nil
}

// fetchAndSaveList 获取并保存单个列表
func (s *DoubanSyncService) fetchAndSaveList(url, referer, defaultType, fixedType string) error {
	// 创建HTTP请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置请求头
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("dnt", "1")
	req.Header.Set("origin", "https://movie.douban.com")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=1, i")
	req.Header.Set("referer", referer)
	req.Header.Set("sec-ch-ua", `"Chromium";v="142", "Google Chrome";v="142", "Not_A Brand";v="99"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"macOS"`)
	req.Header.Set("sec-fetch-dest", "empty")
	req.Header.Set("sec-fetch-mode", "cors")
	req.Header.Set("sec-fetch-site", "same-site")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	// 解析JSON
	var listResponse DoubanListResponse
	if err := json.Unmarshal(body, &listResponse); err != nil {
		return fmt.Errorf("解析JSON失败: %w", err)
	}

	zap.L().Info("获取到列表", zap.String("type", defaultType), zap.Int("count", len(listResponse.Items)))

	// 遍历列表，保存不存在的项
	savedCount := 0
	for _, item := range listResponse.Items {
		// 将字符串ID转换为整数
		sourceIDInt, err := strconv.Atoi(item.ID)
		if err != nil {
			zap.L().Warn("无效的ID", zap.String("id", item.ID))
			continue
		}
		sourceID := int64(sourceIDInt)

		// 检查是否已存在
		_, err = s.videoRepo.FindBySourceID(sourceID)
		if err == nil {
			// 已存在，跳过
			continue
		}
		if err != gorm.ErrRecordNotFound {
			zap.L().Error("查询数据库失败", zap.Error(err))
			continue
		}

		// 确定type值
		videoType := fixedType
		if videoType == "" {
			videoType = item.Type
		}

		// 创建新视频记录，去除标题中的所有空格。
		// 只用 CreateBasic 写入有值字段，其余未填项落库为 NULL（避免空字符串/0）。
		now := time.Now()
		score := item.Rating.Value
		video := &model.Video{
			ID:        utils.GenerateUserID(), // 使用雪花算法生成ID
			SourceID:  &sourceID,
			Source:    "douban",
			Title:     strings.ReplaceAll(item.Title, " ", ""),
			Type:      videoType,
			CoverURL:  item.Pic.Normal,
			Score:     &score,
			CreatedAt: now,
			UpdatedAt: now,
		}

		if err := s.videoRepo.CreateBasic(video); err != nil {
			zap.L().Error("保存视频失败", zap.Error(err), zap.String("title", item.Title))
			continue
		}

		savedCount++
		zap.L().Info("保存新视频", zap.String("title", item.Title), zap.Int64("source_id", sourceID), zap.String("type", videoType))
	}

	zap.L().Info("列表同步完成", zap.String("type", defaultType), zap.Int("saved_count", savedCount))
	return nil
}

// fetchAndUpdateMovieDetails 获取并更新电影详情
func (s *DoubanSyncService) fetchAndUpdateMovieDetails() error {
	// 查找需要补充详情的电影（每次处理100条）
	videos, err := s.videoRepo.FindNeedDetailVideosByType("movie", 100)
	if err != nil {
		return fmt.Errorf("查询需要更新的电影失败: %w", err)
	}

	if len(videos) == 0 {
		zap.L().Info("没有需要更新详情的电影")
		return nil
	}

	zap.L().Info("找到需要更新详情的电影", zap.Int("count", len(videos)))

	// 遍历每个视频，获取详情
	for _, video := range videos {
		if err := s.fetchAndUpdateSingleMovieDetail(video); err != nil {
			zap.L().Error("更新电影详情失败", zap.Error(err), zap.String("title", video.Title))
			continue
		}

		// 避免请求过快，休眠4秒
		time.Sleep(4 * time.Second)
	}

	return nil
}

// fetchAndUpdateTVDetails 获取并更新电视详情
func (s *DoubanSyncService) fetchAndUpdateTVDetails() error {
	// 查找需要补充详情的电视（每次处理100条）
	videos, err := s.videoRepo.FindNeedDetailVideosByType("tv", 100)
	if err != nil {
		return fmt.Errorf("查询需要更新的电视失败: %w", err)
	}

	if len(videos) == 0 {
		zap.L().Info("没有需要更新详情的电视")
		return nil
	}

	zap.L().Info("找到需要更新详情的电视", zap.Int("count", len(videos)))

	// 遍历每个视频，获取详情
	for _, video := range videos {
		if err := s.fetchAndUpdateSingleTVDetail(video); err != nil {
			zap.L().Error("更新电视详情失败", zap.Error(err), zap.String("title", video.Title))
			continue
		}

		// 避免请求过快，休眠4秒
		time.Sleep(4 * time.Second)
	}

	return nil
}

// fetchAndUpdateAnimeDetails 获取并更新动漫详情
func (s *DoubanSyncService) fetchAndUpdateAnimeDetails() error {
	// 查找需要补充详情的动漫（type=anime且release_date为空或country_json为空，每次处理100条）
	// 注意：第一步调用3时已经保存为type=anime，所以这里从anime查找
	videos, err := s.videoRepo.FindNeedDetailVideosByType("anime", 100)
	if err != nil {
		return fmt.Errorf("查询需要更新的动漫失败: %w", err)
	}

	if len(videos) == 0 {
		zap.L().Info("没有需要更新详情的动漫")
		return nil
	}

	zap.L().Info("找到需要更新详情的动漫", zap.Int("count", len(videos)))

	// 遍历每个视频，获取详情
	for _, video := range videos {
		if err := s.fetchAndUpdateSingleTVDetail(video); err != nil {
			zap.L().Error("更新动漫详情失败", zap.Error(err), zap.String("title", video.Title))
			continue
		}

		// fetchAndUpdateSingleTVDetail 内部已经更新了数据库，这里不需要再次更新
		// 避免请求过快，休眠4秒
		time.Sleep(4 * time.Second)
	}

	return nil
}

// fetchAndUpdateShowDetails 获取并更新综艺详情
func (s *DoubanSyncService) fetchAndUpdateShowDetails() error {
	// 查找需要补充详情的综艺（type=tvshow且release_date为空或country_json为空，每次处理100条）
	// 注意：第一步调用5时已经保存为type=tvshow，所以这里从tvshow查找
	videos, err := s.videoRepo.FindNeedDetailVideosByType("tvshow", 100)
	if err != nil {
		return fmt.Errorf("查询需要更新的综艺失败: %w", err)
	}

	if len(videos) == 0 {
		zap.L().Info("没有需要更新详情的综艺")
		return nil
	}

	zap.L().Info("找到需要更新详情的综艺", zap.Int("count", len(videos)))

	// 遍历每个视频，获取详情
	for _, video := range videos {
		if err := s.fetchAndUpdateSingleShowDetail(video); err != nil {
			zap.L().Error("更新综艺详情失败", zap.Error(err), zap.String("title", video.Title))
			continue
		}

		// fetchAndUpdateSingleShowDetail 内部已经更新了数据库，这里不需要再次更新
		// 避免请求过快，休眠4秒
		time.Sleep(4 * time.Second)
	}

	return nil
}

// fetchAndUpdateDocDetails 获取并更新纪录片详情
func (s *DoubanSyncService) fetchAndUpdateDocDetails() error {
	// 查找需要补充详情的纪录片（type=doc且release_date为空或country_json为空，每次处理100条）
	// 注意：第一步调用4时已经保存为type=doc，所以这里从doc查找
	videos, err := s.videoRepo.FindNeedDetailVideosByType("doc", 100)
	if err != nil {
		return fmt.Errorf("查询需要更新的纪录片失败: %w", err)
	}

	if len(videos) == 0 {
		zap.L().Info("没有需要更新详情的纪录片")
		return nil
	}

	zap.L().Info("找到需要更新详情的纪录片", zap.Int("count", len(videos)))

	// 遍历每个视频，获取详情
	for _, video := range videos {
		if err := s.fetchAndUpdateSingleDocDetail(video); err != nil {
			zap.L().Error("更新纪录片详情失败", zap.Error(err), zap.String("title", video.Title))
			continue
		}

		// fetchAndUpdateSingleDocDetail 内部已经更新了数据库，这里不需要再次更新
		// 避免请求过快，休眠4秒
		time.Sleep(4 * time.Second)
	}

	return nil
}

// fetchAndUpdateSingleMovieDetail 获取并更新单个电影详情
func (s *DoubanSyncService) fetchAndUpdateSingleMovieDetail(video *model.Video) error {
	// 检查 SourceID 是否存在
	if video.SourceID == nil || *video.SourceID == 0 {
		return fmt.Errorf("视频的 SourceID 为空或无效: title=%s, id=%d", video.Title, video.ID)
	}

	url := fmt.Sprintf("https://movie.douban.com/subject/%d/", *video.SourceID)
	zap.L().Info("准备请求豆瓣详情页", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID), zap.String("url", url))

	// 创建HTTP请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置请求头
	req.Header.Set("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("dnt", "1")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=0, i")
	req.Header.Set("referer", "https://sec.douban.com/")
	req.Header.Set("sec-ch-ua", `"Chromium";v="144", "Google Chrome";v="144", "Not_A Brand";v="99"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"macOS"`)
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("sec-fetch-user", "?1")
	req.Header.Set("upgrade-insecure-requests", "1")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36")
	req.Header.Set("cookie", "bid=um7cc82NDp0; dbsawcv1=...")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 检查响应状态码
	if resp.StatusCode != http.StatusOK {
		zap.L().Warn("HTTP请求返回非200状态码", zap.String("title", video.Title), zap.Int("status_code", resp.StatusCode), zap.String("url", url))
	}

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	html := string(body)

	// 检查HTML是否包含关键内容
	if len(html) < 1000 {
		zap.L().Warn("HTML内容过短，可能请求失败", zap.String("title", video.Title), zap.Int("html_length", len(html)), zap.String("url", url))
	}

	// 检查HTML是否包含关键标识
	if !strings.Contains(html, "导演") && !strings.Contains(html, "主演") {
		zap.L().Warn("HTML中未找到关键字段，可能页面结构变化", zap.String("title", video.Title), zap.String("url", url))
	}

	// 解析HTML，提取信息
	directorStr := extractFieldWithAttrs(html, "导演")
	actorsStr := extractFieldWithAttrs(html, "主演")
	tagsStr := extractGenres(html)
	countryStr := extractField(html, `<span class="pl">制片国家/地区:</span>`, `<br`)

	// 添加调试日志，查看提取到的原始字符串
	zap.L().Info("提取到的原始字段",
		zap.String("title", video.Title),
		zap.String("director_str", directorStr),
		zap.String("actors_str", actorsStr),
		zap.String("tags_str", tagsStr),
		zap.String("country_str", countryStr),
		zap.Int("html_length", len(html)),
	)

	// 转换为JSON数组并截断到512字节以内；提取为空时保留库内原值，避免补抓时被清空
	if directorStr != "" {
		if directorJSON, err := stringToJSONArray(directorStr); err == nil {
			video.DirectorJSON = truncateJSONArray(directorJSON)
		}
	}
	if actorsStr != "" {
		if actorsJSON, err := stringToJSONArray(actorsStr); err == nil {
			video.ActorsJSON = truncateJSONArray(actorsJSON)
		}
	}
	if tagsStr != "" {
		if tagsJSON, err := stringToJSONArray(tagsStr); err == nil {
			video.TagsJSON = truncateJSONArray(tagsJSON)
		}
	}
	if countryStr != "" {
		if countryJSON, err := stringToCountryJSONArray(countryStr); err == nil {
			video.CountryJSON = truncateJSONArray(countryJSON)
		}
	}

	// 提取评分
	if score := extractScore(html); score != nil {
		video.Score = score
	}

	// 提取上映/首播日期（完整日期）；解析失败时保留库内原值
	if releaseDate := extractReleaseDate(html); releaseDate != nil {
		video.ReleaseDate = releaseDate
	}

	// 提取片长（只保留数字）
	runtimeStr := extractField(html, `<span class="pl">片长:</span>`, `<br`)
	if runtimeStr != "" {
		runtime := int64(extractNumber(runtimeStr))
		video.Runtime = &runtime
	}

	// 提取IMDb ID
	if imdbID := extractIMDbID(html); imdbID != "" {
		video.IMDbID = imdbID
	}

	// 提取简介
	if description := extractDescription(html); description != "" {
		video.Description = description
	}

	// 添加更多调试日志
	// zap.L().Debug("提取到的其他字段",
	// 	zap.String("title", video.Title),
	// 	zap.String("date_str", dateStr),
	// 	zap.String("runtime_str", runtimeStr),
	// 	zap.String("imdb_id", video.IMDbID),
	// 	zap.String("description", video.Description),
	// 	zap.Int("description_length", len(video.Description)),
	// )

	// 设置集数为0（电影）
	video.EpisodeCount = 0

	// 更新时间（不修改CreatedAt，保持原始创建时间）
	video.UpdatedAt = time.Now()

	// 添加调试日志
	// zap.L().Info("准备更新电影详情",
	// 	zap.String("title", video.Title),
	// 	zap.Int64("id", video.ID),
	// 	zap.String("description", video.Description),
	// 	zap.Any("release_date", video.ReleaseDate),
	// 	zap.String("country_json", string(video.CountryJSON)),
	// 	zap.String("director_json", string(video.DirectorJSON)),
	// 	zap.String("actors_json", string(video.ActorsJSON)),
	// 	zap.String("tags_json", string(video.TagsJSON)),
	// 	zap.String("imdb_id", video.IMDbID),
	// 	zap.Any("runtime", video.Runtime),
	// )

	// 保存到数据库（只更新详情字段，不会覆盖其他字段）
	if err := s.videoRepo.UpdateDetails(video); err != nil {
		return fmt.Errorf("更新数据库失败: %w", err)
	}

	zap.L().Info("更新电影详情成功", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID))
	return nil
}

// fetchAndUpdateSingleTVDetail 获取并更新单个电视详情
func (s *DoubanSyncService) fetchAndUpdateSingleTVDetail(video *model.Video) error {
	// 检查 SourceID 是否存在
	if video.SourceID == nil || *video.SourceID == 0 {
		return fmt.Errorf("视频的 SourceID 为空或无效: title=%s, id=%d", video.Title, video.ID)
	}

	url := fmt.Sprintf("https://movie.douban.com/subject/%d/", *video.SourceID)
	zap.L().Info("准备请求豆瓣详情页", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID), zap.String("url", url))

	// 创建HTTP请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置请求头（与电影详情相同）
	req.Header.Set("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("dnt", "1")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=0, i")
	req.Header.Set("referer", "https://sec.douban.com/")
	req.Header.Set("sec-ch-ua", `"Chromium";v="144", "Google Chrome";v="144", "Not_A Brand";v="99"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"macOS"`)
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("sec-fetch-user", "?1")
	req.Header.Set("upgrade-insecure-requests", "1")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36")
	req.Header.Set("cookie", "bid=um7cc82NDp0; dbsawcv1=...")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	html := string(body)

	// 解析HTML，提取信息
	directorStr := extractFieldWithAttrs(html, "导演")
	actorsStr := extractFieldWithAttrs(html, "主演")
	tagsStr := extractGenres(html)
	countryStr := extractField(html, `<span class="pl">制片国家/地区:</span>`, `<br`)

	// 转换为JSON数组并截断到512字节以内；提取为空时保留库内原值，避免补抓时被清空
	if directorStr != "" {
		if directorJSON, err := stringToJSONArray(directorStr); err == nil {
			video.DirectorJSON = truncateJSONArray(directorJSON)
		}
	}
	if actorsStr != "" {
		if actorsJSON, err := stringToJSONArray(actorsStr); err == nil {
			video.ActorsJSON = truncateJSONArray(actorsJSON)
		}
	}
	if tagsStr != "" {
		if tagsJSON, err := stringToJSONArray(tagsStr); err == nil {
			video.TagsJSON = truncateJSONArray(tagsJSON)
		}
	}
	if countryStr != "" {
		if countryJSON, err := stringToCountryJSONArray(countryStr); err == nil {
			video.CountryJSON = truncateJSONArray(countryJSON)
		}
	}

	// 提取评分
	if score := extractScore(html); score != nil {
		video.Score = score
	}

	// 提取上映/首播日期（完整日期）；解析失败时保留库内原值
	if releaseDate := extractReleaseDate(html); releaseDate != nil {
		video.ReleaseDate = releaseDate
	}

	// 提取集数（只保留数字）
	episodeStr := extractField(html, `<span class="pl">集数:</span>`, `<br`)
	if episodeStr != "" {
		video.EpisodeCount = int64(extractNumber(episodeStr))
	}

	// 提取IMDb ID
	if imdbID := extractIMDbID(html); imdbID != "" {
		video.IMDbID = imdbID
	}

	// 提取简介
	if description := extractDescription(html); description != "" {
		video.Description = description
	}

	// 更新时间（不修改CreatedAt，保持原始创建时间）
	video.UpdatedAt = time.Now()

	// 保存到数据库（只更新详情字段，不会覆盖其他字段）
	if err := s.videoRepo.UpdateDetails(video); err != nil {
		return fmt.Errorf("更新数据库失败: %w", err)
	}

	zap.L().Info("更新电视详情成功", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID))
	return nil
}

// fetchAndUpdateSingleShowDetail 获取并更新单个综艺详情
func (s *DoubanSyncService) fetchAndUpdateSingleShowDetail(video *model.Video) error {
	// 检查 SourceID 是否存在
	if video.SourceID == nil || *video.SourceID == 0 {
		return fmt.Errorf("视频的 SourceID 为空或无效: title=%s, id=%d", video.Title, video.ID)
	}

	url := fmt.Sprintf("https://movie.douban.com/subject/%d/", *video.SourceID)
	zap.L().Info("准备请求豆瓣详情页", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID), zap.String("url", url))

	// 创建HTTP请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置请求头（与电视详情相同）
	req.Header.Set("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("dnt", "1")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=0, i")
	req.Header.Set("referer", "https://sec.douban.com/")
	req.Header.Set("sec-ch-ua", `"Chromium";v="144", "Google Chrome";v="144", "Not_A Brand";v="99"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"macOS"`)
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("sec-fetch-user", "?1")
	req.Header.Set("upgrade-insecure-requests", "1")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36")
	req.Header.Set("cookie", "bid=um7cc82NDp0; dbsawcv1=...")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	html := string(body)

	// 解析HTML，提取信息（综艺没有导演）
	actorsStr := extractFieldWithAttrs(html, "主演")
	tagsStr := extractGenres(html)
	countryStr := extractField(html, `<span class="pl">制片国家/地区:</span>`, `<br`)

	// 转换为JSON数组并截断到512字节以内；提取为空时保留库内原值，避免补抓时被清空
	if actorsStr != "" {
		if actorsJSON, err := stringToJSONArray(actorsStr); err == nil {
			video.ActorsJSON = truncateJSONArray(actorsJSON)
		}
	}
	if tagsStr != "" {
		if tagsJSON, err := stringToJSONArray(tagsStr); err == nil {
			video.TagsJSON = truncateJSONArray(tagsJSON)
		}
	}
	if countryStr != "" {
		if countryJSON, err := stringToCountryJSONArray(countryStr); err == nil {
			video.CountryJSON = truncateJSONArray(countryJSON)
		}
	}

	// 提取评分
	if score := extractScore(html); score != nil {
		video.Score = score
	}

	// 提取上映/首播日期（完整日期）；解析失败时保留库内原值
	if releaseDate := extractReleaseDate(html); releaseDate != nil {
		video.ReleaseDate = releaseDate
	}

	// 提取集数（只保留数字）
	episodeStr := extractField(html, `<span class="pl">集数:</span>`, `<br`)
	if episodeStr != "" {
		video.EpisodeCount = int64(extractNumber(episodeStr))
	}

	// 提取简介
	if description := extractDescription(html); description != "" {
		video.Description = description
	}

	// 更新时间（不修改CreatedAt，保持原始创建时间）
	video.UpdatedAt = time.Now()

	// 保存到数据库（只更新详情字段，不会覆盖其他字段）
	if err := s.videoRepo.UpdateDetails(video); err != nil {
		return fmt.Errorf("更新数据库失败: %w", err)
	}

	zap.L().Info("更新综艺详情成功", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID))
	return nil
}

// fetchAndUpdateSingleDocDetail 获取并更新单个纪录片详情
func (s *DoubanSyncService) fetchAndUpdateSingleDocDetail(video *model.Video) error {
	// 检查 SourceID 是否存在
	if video.SourceID == nil || *video.SourceID == 0 {
		return fmt.Errorf("视频的 SourceID 为空或无效: title=%s, id=%d", video.Title, video.ID)
	}

	url := fmt.Sprintf("https://movie.douban.com/subject/%d/", *video.SourceID)
	zap.L().Info("准备请求豆瓣详情页", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID), zap.String("url", url))

	// 创建HTTP请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置请求头（与电视详情相同）
	req.Header.Set("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("dnt", "1")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=0, i")
	req.Header.Set("referer", "https://sec.douban.com/")
	req.Header.Set("sec-ch-ua", `"Chromium";v="144", "Google Chrome";v="144", "Not_A Brand";v="99"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"macOS"`)
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("sec-fetch-user", "?1")
	req.Header.Set("upgrade-insecure-requests", "1")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36")
	req.Header.Set("cookie", "bid=um7cc82NDp0; dbsawcv1=...")

	// 发送请求
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	html := string(body)

	// 解析HTML，提取信息（纪录片没有导演和主演）
	tagsStr := extractGenres(html)
	countryStr := extractField(html, `<span class="pl">制片国家/地区:</span>`, `<br`)

	// 转换为JSON数组并截断到512字节以内；提取为空时保留库内原值，避免补抓时被清空
	if tagsStr != "" {
		if tagsJSON, err := stringToJSONArray(tagsStr); err == nil {
			video.TagsJSON = truncateJSONArray(tagsJSON)
		}
	}
	if countryStr != "" {
		if countryJSON, err := stringToCountryJSONArray(countryStr); err == nil {
			video.CountryJSON = truncateJSONArray(countryJSON)
		}
	}

	// 提取评分
	if score := extractScore(html); score != nil {
		video.Score = score
	}

	// 提取上映/首播日期（完整日期）；解析失败时保留库内原值
	if releaseDate := extractReleaseDate(html); releaseDate != nil {
		video.ReleaseDate = releaseDate
	}

	// 提取集数（只保留数字）
	episodeStr := extractField(html, `<span class="pl">集数:</span>`, `<br`)
	if episodeStr != "" {
		video.EpisodeCount = int64(extractNumber(episodeStr))
	}

	// 提取简介
	if description := extractDescription(html); description != "" {
		video.Description = description
	}

	// 更新时间（不修改CreatedAt，保持原始创建时间）
	video.UpdatedAt = time.Now()

	// 保存到数据库（只更新详情字段，不会覆盖其他字段）
	if err := s.videoRepo.UpdateDetails(video); err != nil {
		return fmt.Errorf("更新数据库失败: %w", err)
	}

	zap.L().Info("更新纪录片详情成功", zap.String("title", video.Title), zap.Int64("source_id", *video.SourceID))
	return nil
}

// extractField 从HTML中提取字段值
func extractField(html, startTag, endTag string) string {
	startIdx := strings.Index(html, startTag)
	if startIdx == -1 {
		return ""
	}

	startIdx += len(startTag)
	endIdx := strings.Index(html[startIdx:], endTag)
	if endIdx == -1 {
		return ""
	}

	content := html[startIdx : startIdx+endIdx]

	// 移除HTML标签
	content = removeHTMLTags(content)

	// 清理空白字符
	content = strings.TrimSpace(content)

	return content
}

// extractFieldWithAttrs 从HTML中提取包含attrs的字段值
func extractFieldWithAttrs(html, label string) string {
	// 兼容单双引号：<span class="pl">导演</span>: <span class="attrs">...</span>
	pattern := fmt.Sprintf(`<span class=['"]pl['"]>%s</span>:\s*<span class=['"]attrs['"]>(.*?)</span>`, regexp.QuoteMeta(label))
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(html)
	if len(matches) > 1 {
		content := matches[1]
		content = removeHTMLTags(content)
		content = strings.TrimSpace(content)
		// 替换多个空格为一个
		content = regexp.MustCompile(`\s+`).ReplaceAllString(content, " ")
		// 替换 " / " 为 ", "
		content = strings.ReplaceAll(content, " / ", ", ")
		return content
	}
	return ""
}

// extractReleaseDate 从豆瓣详情页提取上映/首播日期
// 优先取 v:initialReleaseDate 的 content，再回退「上映日期」「首播」
func extractReleaseDate(html string) *time.Time {
	re := regexp.MustCompile(`property="v:initialReleaseDate"[^>]*content="([^"]+)"|content="([^"]+)"[^>]*property="v:initialReleaseDate"`)
	if matches := re.FindStringSubmatch(html); len(matches) > 0 {
		for _, m := range matches[1:] {
			if m == "" {
				continue
			}
			if t := parseDateString(m); t != nil {
				return t
			}
		}
	}

	if dateStr := extractField(html, `<span class="pl">上映日期:</span>`, `<br`); dateStr != "" {
		if t := parseDateString(dateStr); t != nil {
			return t
		}
	}

	if dateStr := extractField(html, `<span class="pl">首播:</span>`, `<br`); dateStr != "" {
		if t := parseDateString(dateStr); t != nil {
			return t
		}
	}

	return nil
}

// extractGenres 提取类型标签
func extractGenres(html string) string {
	// 查找所有 <span property="v:genre">...</span>
	re := regexp.MustCompile(`<span property="v:genre">([^<]+)</span>`)
	matches := re.FindAllStringSubmatch(html, -1)
	var genres []string
	for _, match := range matches {
		if len(match) > 1 {
			genres = append(genres, strings.TrimSpace(match[1]))
		}
	}
	return strings.Join(genres, ", ")
}

// extractIMDbID 提取IMDb ID
func extractIMDbID(html string) string {
	// 查找 <span class="pl">IMDb:</span> tt12368458
	re := regexp.MustCompile(`<span class="pl">IMDb:</span>\s*([a-zA-Z0-9]+)`)
	matches := re.FindStringSubmatch(html)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

// extractScore 提取评分
func extractScore(html string) *float64 {
	// 查找 <strong class="ll rating_num" property="v:average">9.7</strong>
	// 或者 <span class="rating_num">9.7</span>
	patterns := []string{
		`<strong[^>]*class="[^"]*rating_num[^"]*"[^>]*property="v:average"[^>]*>([0-9.]+)</strong>`,
		`<span[^>]*class="[^"]*rating_num[^"]*"[^>]*>([0-9.]+)</span>`,
		`property="v:average"[^>]*>([0-9.]+)</strong>`,
	}

	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindStringSubmatch(html)
		if len(matches) > 1 {
			scoreStr := strings.TrimSpace(matches[1])
			if score, err := strconv.ParseFloat(scoreStr, 64); err == nil && score >= 0 && score <= 10 {
				return &score
			}
		}
	}
	return nil
}

// parseDateString 解析日期字符串，支持多种格式
// 支持的格式：
// - "2025-01-07"
// - "2025-01-07(中国大陆)"
// - "2025年1月7日"
// - "2025-1-7"
// - "2025年01月07日"
// - "2025" (仅年份，转换为该年1月1日)
func parseDateString(dateStr string) *time.Time {
	if dateStr == "" {
		return nil
	}

	// 清理字符串，移除HTML标签和多余空白
	dateStr = removeHTMLTags(dateStr)
	dateStr = strings.TrimSpace(dateStr)

	// 如果包含括号，提取括号前的内容（例如："2025-01-07(中国大陆)" -> "2025-01-07"）
	if idx := strings.Index(dateStr, "("); idx != -1 {
		dateStr = strings.TrimSpace(dateStr[:idx])
	}

	// 尝试解析各种日期格式
	dateFormats := []string{
		"2006-01-02",  // 标准格式：2025-01-07
		"2006-1-2",    // 无前导零：2025-1-7
		"2006年01月02日", // 中文格式：2025年01月07日
		"2006年1月2日",   // 中文格式无前导零：2025年1月7日
		"2006年01月2日",  // 混合格式
		"2006年1月02日",  // 混合格式
		"2006",        // 仅年份
	}

	for _, format := range dateFormats {
		if t, err := time.Parse(format, dateStr); err == nil {
			// 如果只解析到年份，设置为该年1月1日
			if format == "2006" {
				t = time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
			}
			// 验证日期范围合理
			if t.Year() >= 1900 && t.Year() <= 2100 {
				return &t
			}
		}
	}

	// 如果所有格式都失败，尝试提取年份
	re := regexp.MustCompile(`(\d{4})`)
	matches := re.FindStringSubmatch(dateStr)
	if len(matches) > 1 {
		if year, err := strconv.Atoi(matches[1]); err == nil {
			if year >= 1900 && year <= 2100 {
				date := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
				return &date
			}
		}
	}

	return nil
}

// extractDescription 提取简介
func extractDescription(html string) string {
	// 查找 <span property="v:summary" class="">...</span>
	re := regexp.MustCompile(`<span property="v:summary"[^>]*>([\s\S]*?)</span>`)
	matches := re.FindStringSubmatch(html)
	if len(matches) > 1 {
		content := matches[1]
		content = removeHTMLTags(content)
		content = strings.TrimSpace(content)
		return content
	}
	return ""
}

// extractNumber 从字符串中提取第一个数字
func extractNumber(str string) int {
	// 使用正则提取数字
	re := regexp.MustCompile(`(\d+)`)
	matches := re.FindStringSubmatch(str)
	if len(matches) > 1 {
		num, _ := strconv.Atoi(matches[1])
		return num
	}
	return 0
}

// removeHTMLTags 移除HTML标签
func removeHTMLTags(html string) string {
	// 移除所有HTML标签
	re := regexp.MustCompile(`<[^>]*>`)
	content := re.ReplaceAllString(html, "")

	// 替换HTML实体
	content = strings.ReplaceAll(content, "&nbsp;", " ")
	content = strings.ReplaceAll(content, "&lt;", "<")
	content = strings.ReplaceAll(content, "&gt;", ">")
	content = strings.ReplaceAll(content, "&amp;", "&")
	content = strings.ReplaceAll(content, "&quot;", "\"")

	return content
}

// stringToJSONArray 将逗号分隔的字符串转换为JSON数组
func stringToJSONArray(str string) ([]byte, error) {
	if str == "" {
		return []byte("[]"), nil
	}
	// 分割字符串并清理空白
	parts := strings.Split(str, ",")
	var items []string
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			items = append(items, trimmed)
		}
	}
	return json.Marshal(items)
}

// stringToCountryJSONArray 将国家/地区字符串转换为JSON数组
// 支持多种分隔符：", "、","、" / "、"/"
// 每个国家作为一个独立的JSON值存储，如：["中国大陆","美国"]
func stringToCountryJSONArray(str string) ([]byte, error) {
	if str == "" {
		return []byte("[]"), nil
	}

	// 先替换 " / " 为 ", "，统一分隔符
	str = strings.ReplaceAll(str, " / ", ", ")
	str = strings.ReplaceAll(str, "/", ",")

	// 分割字符串并清理空白
	parts := strings.Split(str, ",")
	var items []string
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			items = append(items, trimmed)
		}
	}
	return json.Marshal(items)
}

// truncateJSONArray 截断JSON数组，确保不超过512字节
// 如果超过512字节，循环删除最后一个元素，直到长度低于512字节
func truncateJSONArray(jsonData []byte) []byte {
	const maxSize = 512

	// 如果已经小于等于512字节，直接返回
	if len(jsonData) <= maxSize {
		return jsonData
	}

	// 解析JSON数组
	var items []string
	if err := json.Unmarshal(jsonData, &items); err != nil {
		// 如果解析失败，返回空数组
		return []byte("[]")
	}

	// 循环删除最后一个元素，直到长度低于512字节
	for len(items) > 0 {
		// 重新序列化
		truncated, err := json.Marshal(items)
		if err != nil {
			// 如果序列化失败，返回空数组
			return []byte("[]")
		}

		// 如果长度符合要求，返回
		if len(truncated) <= maxSize {
			return truncated
		}

		// 删除最后一个元素
		items = items[:len(items)-1]
	}

	// 如果所有元素都被删除，返回空数组
	return []byte("[]")
}

// searchAPIBaseURL 返回搜索服务地址
func searchAPIBaseURL() string {
	baseURL := strings.TrimSpace(config.Cfg.GetString("search_api.base_url"))
	if baseURL == "" {
		baseURL = "http://124.222.196.128:3000"
	}
	return strings.TrimRight(baseURL, "/")
}

// isSearchAPIAvailable 探测搜索服务是否可用；连不上视为未启动，最多重试 3 次。
func isSearchAPIAvailable() bool {
	baseURL := searchAPIBaseURL()
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequest(http.MethodGet, baseURL+"/api/search?q=__health__", nil)
		if err != nil {
			lastErr = err
			zap.L().Warn("搜索服务探测创建请求失败",
				zap.Int("attempt", attempt),
				zap.Int("max_attempts", maxAttempts),
				zap.Error(err))
		} else {
			req.Header.Set("accept", "application/json, text/plain, */*")
			resp, err := client.Do(req)
			if err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				// 能拿到任意 HTTP 响应即认为服务已启动
				if attempt > 1 {
					zap.L().Info("搜索服务探测成功",
						zap.Int("attempt", attempt),
						zap.Int("max_attempts", maxAttempts))
				}
				return true
			}
			lastErr = err
			zap.L().Warn("搜索服务探测失败，准备重试",
				zap.Int("attempt", attempt),
				zap.Int("max_attempts", maxAttempts),
				zap.String("base_url", baseURL),
				zap.Error(err))
		}
		if attempt < maxAttempts {
			time.Sleep(5 * time.Second)
		}
	}
	zap.L().Warn("搜索服务探测连续失败",
		zap.Int("max_attempts", maxAttempts),
		zap.String("base_url", baseURL),
		zap.Error(lastErr))
	return false
}

// searchAndSavePlayURLs 搜索播放地址并保存到episodes表（多线程并发执行）
func (s *DoubanSyncService) searchAndSavePlayURLs() error {
	zap.L().Info("开始搜索播放地址")
	if !isSearchAPIAvailable() {
		zap.L().Warn("搜索服务未启动或不可达，跳过本次播放地址搜索",
			zap.String("base_url", searchAPIBaseURL()))
		return nil
	}
	s.resetInsertedVideos()

	// 跳过 status=0 和 is_completed=1，只搜标题有内容的视频
	videos, err := s.videoRepo.FindVideosNeedUpdateEpisodes()
	if err != nil {
		return fmt.Errorf("查询视频列表失败: %w", err)
	}

	if len(videos) == 0 {
		zap.L().Info("没有需要搜索播放地址的视频")
		return nil
	}

	zap.L().Info("找到需要搜索播放地址的视频", zap.Int("count", len(videos)))

	// 过滤掉title为空的视频
	validVideos := make([]*model.Video, 0, len(videos))
	for _, video := range videos {
		if video.Title != "" {
			validVideos = append(validVideos, video)
		}
	}

	if len(validVideos) == 0 {
		zap.L().Info("没有有效的视频需要搜索播放地址")
		return nil
	}

	// 设置并发数量（可以根据实际情况调整）
	workerCount := 2
	if len(validVideos) < workerCount {
		workerCount = len(validVideos)
	}

	// 创建任务channel
	videoChan := make(chan *model.Video, len(validVideos))

	// 将视频放入channel
	for _, video := range validVideos {
		videoChan <- video
	}
	close(videoChan)

	// 使用WaitGroup等待所有goroutine完成
	var wg sync.WaitGroup
	var mu sync.Mutex
	successCount := 0
	failCount := 0

	// 启动worker goroutines
	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			for video := range videoChan {
				if err := s.searchAndSavePlayURLsForVideo(video); err != nil {
					zap.L().Error("搜索播放地址失败",
						zap.Error(err),
						zap.String("title", video.Title),
						zap.Int64("id", video.ID),
						zap.Int("worker_id", workerID))

					mu.Lock()
					failCount++
					mu.Unlock()
				} else {
					mu.Lock()
					successCount++
					mu.Unlock()

					zap.L().Info("搜索播放地址成功",
						zap.String("title", video.Title),
						zap.Int64("id", video.ID),
						zap.Int("worker_id", workerID))
				}

				// 避免请求过快，每个worker处理完一个任务后休眠
				time.Sleep(500 * time.Millisecond)
			}
		}(i)
	}

	// 等待所有goroutine完成
	wg.Wait()

	zap.L().Info("播放地址搜索完成",
		zap.Int("total", len(validVideos)),
		zap.Int("success", successCount),
		zap.Int("failed", failCount))
	return nil
}

// searchAndSavePlayURLsForVideo 为单个视频搜索播放地址并保存
func (s *DoubanSyncService) searchAndSavePlayURLsForVideo(video *model.Video) error {
	// 构建搜索URL，使用title替换q参数
	searchURL := fmt.Sprintf("%s/api/search?q=%s", searchAPIBaseURL(), url.QueryEscape(video.Title))

	// 创建HTTP请求
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}

	// 设置请求头
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36")

	// 设置Cookie
	req.Header.Set("Cookie", "auth=%257B%2522role%2522%253A%2522user%2522%252C%2522password%2522%253A%252212345%2522%257D")

	// 创建HTTP客户端（跳过SSL验证）
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	// 发送请求
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}

	// 解析JSON响应
	var searchResponse SearchResponse
	if err := json.Unmarshal(body, &searchResponse); err != nil {
		return fmt.Errorf("解析JSON失败: %w", err)
	}

	// 结果过滤与择优规则：
	// 1. 过滤：result.douban_id 等于 video.source_id
	// 2. 过滤：标题中包含解说、粤语、加更 关键字的 -> 丢弃
	// 3. 过滤：数据源是否在白名单内 (dyttzy / ffzy / ruyi)？否 -> 丢弃
	// 4. 择优：多源共存时，仅选最高优先级的一家 (dyttzy > ffzy > ruyi)
	// 5. 兜底：当没有任何结果匹配时，若存在 title 完全匹配且 douban_id 为 0 的数据，
	//    仍仅从 dyttzy / ffzy / ruyi 中按 dyttzy > ffzy > ruyi 择优选用
	var selectedResult *SearchResult
	bestPriority := searchSourcePriorityUnknown
	for i := range searchResponse.Results {
		result := &searchResponse.Results[i]

		// 1. 过滤：result.douban_id 等于 video.source_id
		if video.SourceID == nil || *video.SourceID == 0 {
			continue
		}
		resDoubanID, ok := parseDoubanID(result.DoubanID)
		if !ok || resDoubanID != *video.SourceID {
			continue
		}

		// 2. 过滤：标题中包含解说、粤语、加更 关键字的 -> 丢弃
		if strings.Contains(result.Title, "解说") || strings.Contains(result.Title, "粤语") || strings.Contains(result.Title, "加更") {
			continue
		}

		// 3. 过滤：数据源是否在白名单内 (dyttzy / ffzy / ruyi)？否 -> 丢弃
		priority := getSearchSourcePriority(result.Source)
		if priority == searchSourcePriorityUnknown {
			continue
		}

		// 4. 择优：多源共存时，仅选最高优先级的一家 (dyttzy > ffzy > ruyi)
		if selectedResult == nil || priority < bestPriority {
			selectedResult = result
			bestPriority = priority
		}
	}

	// 5. 兜底：主规则无命中时，选用 title 完全匹配且 douban_id 为 0 的结果
	//    仍仅限 dyttzy / ffzy / ruyi，并按 dyttzy > ffzy > ruyi 择优
	matchedByFallback := false
	if selectedResult == nil {
		bestPriority = searchSourcePriorityUnknown
		for i := range searchResponse.Results {
			result := &searchResponse.Results[i]

			resDoubanID, ok := parseDoubanID(result.DoubanID)
			if !ok || resDoubanID != 0 {
				continue
			}
			if result.Title != video.Title {
				continue
			}
			if strings.Contains(result.Title, "解说") || strings.Contains(result.Title, "粤语") || strings.Contains(result.Title, "加更") {
				continue
			}
			priority := getSearchSourcePriority(result.Source)
			if priority == searchSourcePriorityUnknown {
				continue
			}
			if selectedResult == nil || priority < bestPriority {
				selectedResult = result
				bestPriority = priority
				matchedByFallback = true
			}
		}
	}
	if selectedResult == nil {
		return nil
	}
	if matchedByFallback {
		zap.L().Info("搜索播放地址命中兜底规则",
			zap.Int64("video_id", video.ID),
			zap.String("video_title", video.Title),
			zap.String("result_title", selectedResult.Title),
			zap.String("source", selectedResult.Source),
			zap.String("source_name", selectedResult.SourceName),
			zap.Int("episode_count", len(selectedResult.Episodes)))
	}
	result := *selectedResult

	// 根据 type 区分处理逻辑
	if video.Type == "movie" {
		exists, err := s.episodeRepo.ExistsByVideoID(video.ID)
		if err != nil {
			return fmt.Errorf("检查电影剧集失败: %w", err)
		}
		if exists {
			return nil
		}

		var selectedEpisode string
		for _, episode := range result.Episodes {
			episode = strings.TrimSpace(episode)
			if episode != "" {
				selectedEpisode = episode
				break
			}
		}
		if selectedEpisode == "" {
			return nil
		}

		// 将episode值按行分割（支持\n和\r\n）
		lines := strings.Split(strings.ReplaceAll(selectedEpisode, "\r\n", "\n"), "\n")
		// movie 类型：只取第一行
		var firstLine string
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line != "" {
				firstLine = line
				break
			}
		}

		if firstLine == "" {
			return nil
		}

		// 限制播放地址长度不超过255字符
		playURL := firstLine
		if len(playURL) > 255 {
			playURL = playURL[:255]
			zap.L().Warn("播放地址长度超过255字符，已截断", zap.String("original", firstLine), zap.String("truncated", playURL))
		}

		// 创建episode记录
		episodeNumber := int64(1)
		now := time.Now()
		episode := &model.Episode{
			Channel:       result.SourceName,
			VideoID:       video.ID,
			EpisodeNumber: episodeNumber,
			Name:          result.Title,
			PlayURLs:      playURL,
			CreatedAt:     now,
			UpdatedAt:     now,
		}

		// 插入到数据库
		if err := s.episodeRepo.InsertOnly(episode); err != nil {
			zap.L().Error("插入episode失败", zap.Error(err), zap.String("title", result.Title), zap.Int64("video_id", video.ID))
			return fmt.Errorf("插入episode失败: %w", err)
		}
		s.markInsertedVideo(video.ID)
		zap.L().Info("插入episode成功", zap.String("title", result.Title), zap.Int64("video_id", video.ID), zap.Int64("episode_number", episodeNumber), zap.String("play_url", firstLine))
	} else {
		// 非 movie 类型：结果命中同样按 source 优先级选择，直接使用该 source 的 episodes
		selectedEpisodes := result.Episodes
		if len(selectedEpisodes) > 0 {

			// 获取当前已存在的episode数量
			existingCount, err := s.episodeRepo.CountByVideoID(video.ID)
			if err != nil {
				zap.L().Error("统计episode数量失败", zap.Error(err), zap.Int64("video_id", video.ID))
				existingCount = 0
			}

			// 源数据总条数
			sourceCount := int64(len(selectedEpisodes))

			// 如果源数据条数大于已存在的episodes数量，则增量更新
			if sourceCount > existingCount {
				// 从existingCount+1开始，增量插入新的episodes
				startIndex := int(existingCount)

				for i := startIndex; i < len(selectedEpisodes); i++ {
					episodeValue := strings.TrimSpace(selectedEpisodes[i])
					if episodeValue == "" {
						continue
					}

					// 限制播放地址长度不超过255字符
					playURL := episodeValue
					if len(playURL) > 255 {
						playURL = playURL[:255]
						zap.L().Warn("播放地址长度超过255字符，已截断", zap.String("original", episodeValue), zap.String("truncated", playURL))
					}

					// 创建episode记录，episode_number从existingCount+1开始
					episodeNumber := int64(i + 1)
					now := time.Now()
					episode := &model.Episode{
						Channel:       result.SourceName,
						VideoID:       video.ID,
						EpisodeNumber: episodeNumber,
						Name:          result.Title,
						PlayURLs:      playURL,
						CreatedAt:     now,
						UpdatedAt:     now,
					}

					// 插入到数据库
					if err := s.episodeRepo.InsertOnly(episode); err != nil {
						zap.L().Error("插入episode失败", zap.Error(err), zap.String("title", result.Title), zap.Int64("video_id", video.ID), zap.Int64("episode_number", episodeNumber))
						continue
					}
					s.markInsertedVideo(video.ID)
					zap.L().Info("插入episode成功", zap.String("title", result.Title), zap.Int64("video_id", video.ID), zap.Int64("episode_number", episodeNumber), zap.String("play_url", episodeValue))
				}
			}
		}
	}

	return nil
}

// RefreshEpisodeCountsFromDouban 从豆瓣刷新 status!=0 且 is_completed!=1 的视频集数，不修改 updated_at
func (s *DoubanSyncService) RefreshEpisodeCountsFromDouban() error {
	zap.L().Info("开始从豆瓣刷新视频集数")

	videos, err := s.videoRepo.FindVideosNeedRefreshEpisodeCount()
	if err != nil {
		return fmt.Errorf("查询需要刷新集数的视频失败: %w", err)
	}
	if len(videos) == 0 {
		zap.L().Info("没有需要刷新集数的视频")
		return nil
	}

	zap.L().Info("找到需要刷新集数的视频", zap.Int("count", len(videos)))

	updatedCount := 0
	skippedCount := 0
	failedCount := 0

	for i, video := range videos {
		if i > 0 {
			time.Sleep(4 * time.Second)
		}

		episodeCount, err := s.fetchEpisodeCountFromDouban(video)
		if err != nil {
			failedCount++
			zap.L().Error("从豆瓣获取集数失败",
				zap.Error(err),
				zap.Int64("video_id", video.ID),
				zap.String("title", video.Title))
			continue
		}
		if episodeCount < 0 {
			skippedCount++
			zap.L().Info("豆瓣页面未解析到集数，跳过",
				zap.Int64("video_id", video.ID),
				zap.String("title", video.Title),
				zap.String("type", video.Type))
			continue
		}
		if video.EpisodeCount == episodeCount {
			skippedCount++
			continue
		}

		if err := s.videoRepo.UpdateEpisodeCountWithoutUpdatedAt(video.ID, episodeCount); err != nil {
			failedCount++
			zap.L().Error("更新视频集数失败",
				zap.Error(err),
				zap.Int64("video_id", video.ID),
				zap.String("title", video.Title))
			continue
		}

		updatedCount++
		zap.L().Info("更新视频集数成功",
			zap.Int64("video_id", video.ID),
			zap.String("title", video.Title),
			zap.Int64("old_episode_count", video.EpisodeCount),
			zap.Int64("new_episode_count", episodeCount))
	}

	zap.L().Info("从豆瓣刷新视频集数完成",
		zap.Int("total", len(videos)),
		zap.Int("updated", updatedCount),
		zap.Int("skipped", skippedCount),
		zap.Int("failed", failedCount))
	return nil
}

// fetchEpisodeCountFromDouban 请求豆瓣详情页并提取集数。未解析到集数时返回 -1。
func (s *DoubanSyncService) fetchEpisodeCountFromDouban(video *model.Video) (int64, error) {
	if video.SourceID == nil || *video.SourceID == 0 {
		return -1, fmt.Errorf("视频的 SourceID 为空或无效: title=%s, id=%d", video.Title, video.ID)
	}

	url := fmt.Sprintf("https://movie.douban.com/subject/%d/", *video.SourceID)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return -1, fmt.Errorf("创建请求失败: %w", err)
	}

	req.Header.Set("accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("accept-language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("cache-control", "no-cache")
	req.Header.Set("dnt", "1")
	req.Header.Set("pragma", "no-cache")
	req.Header.Set("priority", "u=0, i")
	req.Header.Set("referer", "https://sec.douban.com/")
	req.Header.Set("sec-ch-ua", `"Chromium";v="144", "Google Chrome";v="144", "Not_A Brand";v="99"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"macOS"`)
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("sec-fetch-user", "?1")
	req.Header.Set("upgrade-insecure-requests", "1")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Safari/537.36")
	req.Header.Set("cookie", "bid=um7cc82NDp0; dbsawcv1=...")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return -1, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return -1, fmt.Errorf("豆瓣详情页返回状态码: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return -1, fmt.Errorf("读取响应失败: %w", err)
	}

	episodeStr := extractField(string(body), `<span class="pl">集数:</span>`, `<br`)
	if episodeStr == "" {
		return -1, nil
	}
	return int64(extractNumber(episodeStr)), nil
}

// finalizeShelfAndIsUpdate 搜索结束后统一写视频状态，最后把超过 2 天的标为无更新。
func (s *DoubanSyncService) finalizeShelfAndIsUpdate() error {
	zap.L().Info("开始统一更新视频状态")
	inserted, err := s.videoRepo.ApplyInsertedEpisodeVideoState(s.snapshotInsertedVideoIDs())
	if err != nil {
		return fmt.Errorf("更新新插入剧集的视频状态失败: %w", err)
	}
	completed, err := s.videoRepo.MarkSeriesCompletedWhenCountMatches()
	if err != nil {
		return fmt.Errorf("按集数标完结失败: %w", err)
	}
	movies, err := s.videoRepo.ShelfPendingMoviesWithEpisodes()
	if err != nil {
		return fmt.Errorf("更新电影上架状态失败: %w", err)
	}
	twoDaysAgo := time.Now().AddDate(0, 0, -2)
	stale, err := s.videoRepo.ClearIsUpdateOlderThan(twoDaysAgo)
	if err != nil {
		return fmt.Errorf("更新过期is_update失败: %w", err)
	}
	zap.L().Info("视频状态统一更新完成",
		zap.Int("inserted_updated", len(inserted)),
		zap.Any("inserted_videos", inserted),
		zap.Int("series_completed", len(completed)),
		zap.Any("series_completed_videos", completed),
		zap.Int("movies_shelved", len(movies)),
		zap.Any("movies_shelved_videos", movies),
		zap.Int("is_update_to_0", len(stale)),
		zap.Any("is_update_to_0_videos", stale),
		zap.Time("before", twoDaysAgo))
	return nil
}
