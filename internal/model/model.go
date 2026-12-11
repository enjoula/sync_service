// model 包定义数据库模型结构
// 使用GORM标签定义数据库字段约束和JSON序列化规则
package model

import (
	"strings"
	"time"

	"gorm.io/datatypes"
)

// User 用户模型
// 存储用户基本信息、认证信息和多设备token
type User struct {
	ID                int64      `gorm:"primaryKey;comment:用户ID，使用算法生成（非自增）" json:"id"`                                  // 用户ID，主键，使用算法生成（非自增）
	Username          string     `gorm:"size:100;uniqueIndex;not null;comment:用户名" json:"username"`                      // 用户名，唯一索引，不能为空
	Password          string     `gorm:"column:password;size:255;not null;comment:密码(加密存储)" json:"-"`                    // 密码哈希值，不返回给客户端
	Nickname          string     `gorm:"size:100;comment:昵称" json:"nickname"`                                            // 昵称
	Email             string     `gorm:"size:255;comment:邮箱地址" json:"email"`                                             // 邮箱地址
	Avatar            string     `gorm:"type:text;comment:头像URL" json:"avatar"`                                          // 头像URL
	MonthlyWatchCount int64      `gorm:"column:monthly_watch_count;default:0;comment:月度观看次数" json:"monthly_watch_count"` // 月度观看次数
	WatchCount        int64      `gorm:"column:watch_count;default:0;comment:观看总量" json:"watch_count"`                   // 观看总量
	LastWatchAt       *time.Time `gorm:"column:last_watch_at;comment:最后观看时间" json:"last_watch_at"`                       // 最后观看时间
	AccWeb            string     `gorm:"column:acc_web;size:255;comment:Web端访问码" json:"-"`                               // Web端访问码，管理端不返回
	AccWebCreateAt    *time.Time `gorm:"column:acc_web_create_at;comment:Web端访问码创建时间" json:"-"`                          // Web端访问码创建时间，管理端不返回
	AccTV             string     `gorm:"column:acc_tv;size:255;comment:TV端访问码" json:"-"`                                 // TV端访问码，管理端不返回
	AccTVCreateAt     *time.Time `gorm:"column:acc_tv_create_at;comment:TV端访问码创建时间" json:"-"`                            // TV端访问码创建时间，管理端不返回
	LastOpenAt        *time.Time `gorm:"column:last_open_at;comment:最近一次打开时间" json:"last_open_at"`                       // 最近一次打开时间
	CreatedAt         time.Time  `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                                  // 创建时间，自动设置
	UpdatedAt         time.Time  `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                                  // 更新时间，自动更新
}

// UserToken 用户Token记录模型
// 记录用户每次登录生成的token信息，支持多设备登录
type UserToken struct {
	ID        int64      `gorm:"primaryKey;autoIncrement;comment:令牌ID" json:"id"`                        // Token记录ID，主键，自增
	UserID    int64      `gorm:"column:user_id;index;not null;comment:用户ID" json:"user_id"`              // 用户ID，索引，不能为空
	Token     string     `gorm:"size:512;not null;uniqueIndex;comment:登录令牌" json:"token"`                // JWT token字符串，唯一索引（必须512，JWT token超过255字符）
	Device    string     `gorm:"size:100;comment:设备信息" json:"device"`                                    // 设备类型（如web、tv、mobile等）
	IPAddress string     `gorm:"column:ip_address;size:45;comment:IP地址" json:"ip_address"`               // 登录IP地址（IPv6最长45字符）
	ExpiresAt *time.Time `gorm:"column:expires_at;comment:过期时间" json:"expires_at"`                       // Token过期时间
	IsActive  bool       `gorm:"column:is_active;default:true;comment:是否有效(0:无效,1:有效)" json:"is_active"` // 是否激活，默认true
	CreatedAt time.Time  `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                          // 创建时间，自动设置
}

// UserWatchRecord 用户观看记录。同一用户同一集只保留一条最新记录。
type UserWatchRecord struct {
	ID             int64     `gorm:"primaryKey;autoIncrement;comment:观看记录ID" json:"id"`
	UserID         int64     `gorm:"column:user_id;not null;comment:用户ID" json:"user_id"`
	VideoID        int64     `gorm:"column:video_id;not null;comment:视频ID" json:"video_id"`
	EpisodeID      int64     `gorm:"column:episode_id;not null;comment:剧集ID" json:"episode_id"`
	EpisodeName    string    `gorm:"column:episode_name;size:255;comment:剧集名称" json:"episode_name"`
	PlayCount      int64     `gorm:"column:play_count;default:0;comment:观看次数" json:"play_count"`
	EpisodeNumber  int64     `gorm:"column:episode_number;default:1;comment:集数编号" json:"episode_number"`
	LastPositionMs int64     `gorm:"column:last_position_ms;default:0;comment:观看进度位置(毫秒)" json:"last_position_ms"`
	Device         string    `gorm:"column:device;size:100;comment:最后观看设备" json:"device"`
	LastPlayedAt   time.Time `gorm:"column:last_played_at;comment:最后观看时间" json:"last_played_at"`
	CreatedAt      time.Time `gorm:"autoCreateTime;comment:首次观看时间" json:"created_at"`
	UpdatedAt      time.Time `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`
}

// TableName 指定表名
func (UserWatchRecord) TableName() string {
	return "user_watch_records"
}

// Video 视频模型
// 存储视频/电影/电视剧的基本信息
type Video struct {
	ID           int64          `gorm:"primaryKey;autoIncrement:false;comment:视频ID，使用雪花算法生成（非自增主键）" json:"id"`                                                   // 视频ID，主键，使用雪花算法生成（非自增）
	SourceID     *int64         `gorm:"column:source_id;comment:来源站点的视频ID" json:"source_id"`                                                                     // 视频来源三方ID
	Source       string         `gorm:"size:255;comment:视频来源(如:douban、xiaoya)" json:"source"`                                                                    // 视频来源三方
	Title        string         `gorm:"size:255;comment:视频标题" json:"title"`                                                                                      // 视频标题
	Type         string         `gorm:"size:32;comment:视频类型(movie/tv/tvshow等)" json:"type"`                                                                      // 视频类型（movie/tv/tvshow/anime/variety/doc）
	CoverURL     string         `gorm:"column:cover_url;type:text;comment:封面图片地址" json:"cover_url"`                                                              // 封面图片URL
	Description  string         `gorm:"type:text;comment:视频简介" json:"description"`                                                                               // 视频描述，文本类型
	ReleaseDate  *time.Time     `gorm:"column:release_date;type:date;comment:上映日期（用于排序和范围查询）" json:"release_date"`                                               // 上映日期（用于排序和范围查询）
	Score        *float64       `gorm:"column:score;type:decimal(3,1);comment:评分（数值类型，用于排序和范围查询）" json:"score"`                                                  // 评分（数值类型，用于排序和范围查询）
	CountryJSON  datatypes.JSON `gorm:"column:country_json;type:json;comment:国家/地区（JSON数组，支持多值筛选）" json:"country_json"`                                          // 国家/地区（JSON数组，支持多值筛选）
	DirectorJSON datatypes.JSON `gorm:"column:director_json;type:json;comment:导演（JSON数组，支持多值筛选）" json:"director_json"`                                           // 导演（JSON数组，支持多值筛选）
	ActorsJSON   datatypes.JSON `gorm:"column:actors_json;type:json;comment:演员列表（JSON数组，支持多值筛选）" json:"actors_json"`                                             // 演员列表（JSON数组，支持多值筛选）
	TagsJSON     datatypes.JSON `gorm:"column:tags_json;type:json;comment:标签（JSON数组，支持多值筛选）" json:"tags_json"`                                                   // 标签（JSON数组，支持多值筛选）
	Status       string         `gorm:"size:255;comment:状态(用于列表是否返回，0:不 1:返回)" json:"status"`                                                                    // 状态（用于列表是否返回，0:不 1:返回）
	IMDbID       string         `gorm:"column:imdb_id;size:20;comment:IMDB 主键" json:"imdb_id"`                                                                   // IMDb ID
	Runtime      *int64         `gorm:"comment:时长" json:"runtime"`                                                                                               // 时长（分钟）
	Resolution   string         `gorm:"size:20;comment:清晰度" json:"resolution"`                                                                                   // 清晰度（如：1080p、720p、4K）
	EpisodeCount int64          `gorm:"column:episode_count;comment:集数" json:"episode_count"`                                                                    // 集数
	IsCompleted  bool           `gorm:"column:is_completed;default:0;comment:是否完结(0:未完结,1:已完结)" json:"is_completed"`                                             // 是否完结（1:是 0:否）
	IsUpdate     bool           `gorm:"column:is_update;default:0;comment:是否有更新(0:无更新,1:有更新)" json:"is_update"`                                                  // 是否有更新（1:有更新 0:无更新）
	ChargeMode   string         `gorm:"column:charge_mode;size:32;not null;default:'free';index;comment:访问档位(free/member_only/pay_required)" json:"charge_mode"` // 整部视频默认访问档位
	CreatedAt    time.Time      `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                                                                           // 创建时间，自动设置
	UpdatedAt    time.Time      `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                                                                           // 更新时间，自动更新
}

// Episode 剧集/集数模型
// 存储视频的每一集信息，一个Video可以有多个Episode
type Episode struct {
	ID              int64          `gorm:"primaryKey;autoIncrement;comment:剧集ID" json:"id"`                            // 剧集ID，主键，自增
	Channel         string         `gorm:"size:255;comment:频道名称" json:"channel"`                                       // 同步渠道
	ChannelID       int64          `gorm:"column:channel_id;comment:频道ID" json:"channel_id"`                           // 渠道视频ID
	VideoID         int64          `gorm:"column:video_id;index;not null;comment:所属视频ID" json:"video_id"`              // 所属视频ID，索引，不能为空
	EpisodeNumber   int64          `gorm:"column:episode_number;default:1;comment:集数编号" json:"episode_number"`         // 集数，默认第1集
	Name            string         `gorm:"size:255;comment:剧集名称" json:"name"`                                          // 集名称
	PlayURLs        string         `gorm:"column:play_urls;size:255;not null;comment:播放地址" json:"play_urls"`           // 播放地址
	DurationSeconds int64          `gorm:"column:duration_seconds;comment:时长(秒)" json:"duration_seconds"`              // 时长（秒）
	SubtitleURLs    datatypes.JSON `gorm:"column:subtitle_urls;type:json;comment:字幕地址列表(JSON格式)" json:"subtitle_urls"` // 字幕文件URL列表（JSON数组），支持多语言
	ChargeMode      *string        `gorm:"column:charge_mode;size:32;comment:单集访问档位覆盖(空则继承视频)" json:"charge_mode"`     // 单集覆盖档位
	CreatedAt       time.Time      `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                              // 创建时间，自动设置
	UpdatedAt       time.Time      `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                              // 更新时间，自动更新
}

// Danmaku 弹幕模型
// 存储视频播放时的弹幕信息
type Danmaku struct {
	ID        int64     `gorm:"primaryKey;autoIncrement;comment:弹幕ID" json:"id"`                   // 弹幕ID，主键，自增
	EpisodeID int64     `gorm:"column:episode_id;index;not null;comment:所属剧集ID" json:"episode_id"` // 所属剧集ID，索引，不能为空
	UserID    *int64    `gorm:"column:user_id;index;comment:发送用户ID" json:"user_id"`                // 发送用户ID（可为空，支持匿名弹幕），索引
	Content   string    `gorm:"size:255;not null;comment:弹幕内容" json:"content"`                     // 弹幕内容，不能为空
	TimeMs    int64     `gorm:"column:time_ms;not null;comment:弹幕出现时间(毫秒)" json:"time_ms"`         // 弹幕出现时间点（毫秒），不能为空
	Color     string    `gorm:"size:20;default:'#FFFFFF';comment:弹幕颜色" json:"color"`               // 弹幕颜色，默认白色
	FontSize  int64     `gorm:"column:font_size;default:16;comment:字体大小" json:"font_size"`         // 字体大小，默认16
	CreatedAt time.Time `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                     // 创建时间，自动设置
}

// UserFavorite 用户收藏模型
// 记录用户收藏的视频
type UserFavorite struct {
	ID        int       `gorm:"primaryKey;autoIncrement" json:"id"`                    // 收藏ID，主键，自增
	UserID    int64     `gorm:"column:user_id;not null;comment:用户ID" json:"user_id"`   // 用户ID
	VideoID   int64     `gorm:"column:video_id;not null;comment:视频ID" json:"video_id"` // 视频ID
	CreatedAt time.Time `gorm:"autoCreateTime;comment:收藏时间" json:"created_at"`         // 收藏时间，自动设置
}

// AppVersion 应用版本模型
// 存储应用的版本信息和公告信息，通过Type字段区分（version:版本更新, announcement:公告）
type AppVersion struct {
	ID            int64     `gorm:"primaryKey;autoIncrement;comment:版本ID" json:"id"`                                                // 版本ID，主键，自增
	Type          string    `gorm:"size:20;not null;default:'version';index;comment:类型(version:版本更新,announcement:公告)" json:"type"`  // 类型（version:版本更新, announcement:公告），索引
	VersionCode   int64     `gorm:"column:version_code;comment:版本号(数字)" json:"version_code"`                                        // 版本号（数字），公告类型可为空
	VersionName   string    `gorm:"column:version_name;size:50;comment:版本名称" json:"version_name"`                                   // 版本名称（如1.0.0），公告类型可为空
	Platform      string    `gorm:"size:20;not null;index:idx_app_versions_platform;comment:平台类型(android/ios/web)" json:"platform"` // 平台（android/ios/windows/macos/linux）
	Title         string    `gorm:"size:255;comment:公告标题" json:"title"`                                                             // 公告标题，版本更新类型可为空
	Content       string    `gorm:"type:text;comment:公告内容" json:"content"`                                                          // 公告内容，版本更新类型可为空
	DownloadURL   string    `gorm:"column:download_url;type:text;comment:下载链接" json:"download_url"`                                 // 下载地址
	UpdateContent string    `gorm:"column:update_content;type:text;comment:更新内容描述" json:"update_content"`                           // 更新内容
	IsForce       bool      `gorm:"column:is_force;default:0;comment:是否强制更新(0:否,1:是)" json:"is_force"`                              // 是否强制更新（1:是 0:否）
	FileSize      int64     `gorm:"column:file_size;comment:安装包大小(字节)" json:"file_size"`                                            // 文件大小（字节）
	SortOrder     int       `gorm:"column:sort_order;default:0;comment:排序顺序" json:"sort_order"`                                     // 排序顺序，数字越大越靠前
	IsActive      bool      `gorm:"column:is_active;default:1;index;comment:是否有效(0:无效,1:有效)" json:"is_active"`                      // 是否启用（1:是 0:否），索引
	CreatedAt     time.Time `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                                                  // 创建时间，自动设置
	UpdatedAt     time.Time `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                                                  // 更新时间，自动更新
}

// FilterInfo 筛选信息模型
// 存储视频筛选条件（国家、年份、标签等）
type FilterInfo struct {
	ID      int64  `gorm:"primaryKey;autoIncrement" json:"id"` // 筛选信息ID，主键，自增
	Name    string `gorm:"size:255" json:"name"`               // 名称
	Type    string `gorm:"size:255" json:"type"`               // 视频类型（movie/tv/anime/variety/doc）
	Country string `gorm:"size:255" json:"country"`            // 国家/地区
	Year    string `gorm:"size:255" json:"year"`               // 年份
	Tags    string `gorm:"size:255" json:"tags"`               // 标签
}

// TableName 指定表名
func (FilterInfo) TableName() string {
	return "filter_info"
}

// MembershipPlan 会员套餐模型
// 存储会员套餐配置信息（如VIP、SVIP等）
type MembershipPlan struct {
	ID            int64     `gorm:"primaryKey;autoIncrement;comment:套餐ID" json:"id"`                                  // 套餐ID，主键，自增
	Name          string    `gorm:"size:100;not null;comment:套餐名称" json:"name"`                                       // 套餐名称（如：VIP、SVIP）
	Code          string    `gorm:"size:50;uniqueIndex;not null;comment:套餐代码" json:"code"`                            // 套餐代码（如：vip、svip），唯一索引
	Description   string    `gorm:"type:text;comment:套餐描述" json:"description"`                                        // 套餐描述
	Price         float64   `gorm:"type:decimal(10,2);not null;comment:价格（元）" json:"price"`                           // 价格（元）
	DurationDays  int       `gorm:"column:duration_days;not null;comment:有效期（天数）" json:"duration_days"`               // 有效期（天数）
	MaxResolution string    `gorm:"column:max_resolution;size:20;default:'720p';comment:最大清晰度" json:"max_resolution"` // 最大清晰度（720p/1080p/4K）
	CanSkipAd     bool      `gorm:"column:can_skip_ad;default:0;comment:是否可跳过广告" json:"can_skip_ad"`                  // 是否可跳过广告
	CanDownload   bool      `gorm:"column:can_download;default:0;comment:是否可下载" json:"can_download"`                  // 是否可下载
	MaxDevices    int       `gorm:"column:max_devices;default:1;comment:最大同时登录设备数" json:"max_devices"`                // 最大同时登录设备数
	IsActive      bool      `gorm:"column:is_active;default:1;comment:是否启用" json:"is_active"`                         // 是否启用
	SortOrder     int       `gorm:"column:sort_order;default:0;comment:排序顺序" json:"sort_order"`                       // 排序顺序
	CreatedAt     time.Time `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                                    // 创建时间
	UpdatedAt     time.Time `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                                    // 更新时间
}

// UserMembership 用户会员记录模型
// 记录用户的会员状态和有效期
type UserMembership struct {
	ID        int64     `gorm:"primaryKey;autoIncrement;comment:记录ID" json:"id"`                 // 记录ID，主键，自增
	UserID    int64     `gorm:"column:user_id;index;not null;comment:用户ID" json:"user_id"`       // 用户ID，索引
	PlanID    int64     `gorm:"column:plan_id;index;not null;comment:套餐ID" json:"plan_id"`       // 套餐ID，索引
	PlanCode  string    `gorm:"column:plan_code;size:50;not null;comment:套餐代码" json:"plan_code"` // 套餐代码（冗余字段，便于查询）
	StartTime time.Time `gorm:"column:start_time;not null;comment:开始时间" json:"start_time"`       // 开始时间
	EndTime   time.Time `gorm:"column:end_time;not null;index;comment:结束时间" json:"end_time"`     // 结束时间，索引
	IsActive  bool      `gorm:"column:is_active;default:1;index;comment:是否有效" json:"is_active"`  // 是否有效，索引
	AutoRenew bool      `gorm:"column:auto_renew;default:0;comment:是否自动续费" json:"auto_renew"`    // 是否自动续费
	CreatedAt time.Time `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                   // 创建时间
	UpdatedAt time.Time `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                   // 更新时间
}

// MembershipOrder 会员订单模型
// 记录用户购买会员的订单信息
type MembershipOrder struct {
	ID            int64      `gorm:"primaryKey;autoIncrement;comment:订单ID" json:"id"`                                    // 订单ID，主键，自增
	OrderNo       string     `gorm:"column:order_no;size:64;uniqueIndex;not null;comment:订单号" json:"order_no"`           // 订单号，唯一索引
	UserID        int64      `gorm:"column:user_id;index;not null;comment:用户ID" json:"user_id"`                          // 用户ID，索引
	PlanID        int64      `gorm:"column:plan_id;not null;comment:套餐ID" json:"plan_id"`                                // 套餐ID
	PlanCode      string     `gorm:"column:plan_code;size:50;not null;comment:套餐代码" json:"plan_code"`                    // 套餐代码
	Amount        float64    `gorm:"type:decimal(10,2);not null;comment:订单金额（元）" json:"amount"`                          // 订单金额（元）
	PaymentMethod string     `gorm:"column:payment_method;size:50;comment:支付方式" json:"payment_method"`                   // 支付方式（alipay/wechat/other）
	PaymentStatus string     `gorm:"column:payment_status;size:20;default:'pending';comment:支付状态" json:"payment_status"` // 支付状态（pending/paid/failed/refunded）
	PaidAt        *time.Time `gorm:"column:paid_at;comment:支付时间" json:"paid_at"`                                         // 支付时间
	ExpiresAt     time.Time  `gorm:"column:expires_at;not null;comment:会员到期时间" json:"expires_at"`                        // 会员到期时间
	Remark        string     `gorm:"type:text;comment:备注" json:"remark"`                                                 // 备注
	CreatedAt     time.Time  `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                                      // 创建时间
	UpdatedAt     time.Time  `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                                      // 更新时间
}

// 内容访问档位
const (
	ChargeModeFree        = "free"
	ChargeModeMemberOnly  = "member_only"
	ChargeModePayRequired = "pay_required"
)

// 会员兑换码状态
const (
	RedeemCodeStatusActive  = "active"
	RedeemCodeStatusRevoked = "revoked"
)

// MembershipRedeemCode 会员兑换码（每码一行）
type MembershipRedeemCode struct {
	ID                  int64      `gorm:"primaryKey;autoIncrement;comment:主键" json:"id"`
	Code                string     `gorm:"column:code;size:64;uniqueIndex;not null;comment:兑换码明文" json:"code"`
	PlanID              int64      `gorm:"column:plan_id;index;not null;comment:套餐ID" json:"plan_id"`
	PlanCode            string     `gorm:"column:plan_code;size:50;not null;comment:套餐代码快照" json:"plan_code"`
	DurationDays        int        `gorm:"column:duration_days;not null;comment:发放天数快照" json:"duration_days"`
	RedeemDeadline      time.Time  `gorm:"column:redeem_deadline;index;not null;comment:兑换截止时间" json:"redeem_deadline"`
	IssuedByAdminID     int64      `gorm:"column:issued_by_admin_id;index;not null;comment:签发管理员ID" json:"issued_by_admin_id"`
	IssuedByAdminName   string     `gorm:"column:issued_by_admin_name;size:100;not null;comment:签发管理员名称快照" json:"issued_by_admin_name"`
	BoundUserID         *int64     `gorm:"column:bound_user_id;index;comment:兑换用户ID" json:"bound_user_id"`
	BoundAt             *time.Time `gorm:"column:bound_at;comment:兑换时间" json:"bound_at"`
	IsBound             bool       `gorm:"column:is_bound;default:0;index;comment:是否已兑换" json:"is_bound"`
	Status              string     `gorm:"column:status;size:20;default:'active';index;comment:状态(active/revoked)" json:"status"`
	Channel             string     `gorm:"column:channel;size:100;comment:渠道备注" json:"channel"`
	Remark              string     `gorm:"column:remark;type:text;comment:备注" json:"remark"`
	MembershipStartTime *time.Time `gorm:"column:membership_start_time;comment:发放会员开始时间快照" json:"membership_start_time"`
	MembershipEndTime   *time.Time `gorm:"column:membership_end_time;comment:发放会员结束时间快照" json:"membership_end_time"`
	CreatedAt           time.Time  `gorm:"autoCreateTime;comment:生成时间" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`
}

// ResolveChargeMode 解析有效访问档位：单集覆盖 > 视频默认 > free
func ResolveChargeMode(videoChargeMode string, episodeChargeMode *string) string {
	if episodeChargeMode != nil {
		mode := strings.TrimSpace(*episodeChargeMode)
		if mode != "" {
			return mode
		}
	}
	mode := strings.TrimSpace(videoChargeMode)
	if mode == "" {
		return ChargeModeFree
	}
	return mode
}

// 管理员角色。管理后台账号与前台 users 分离，权限由 role 决定。
const (
	AdminRoleSuper    = "super"    // 超级管理员
	AdminRoleEditor   = "editor"   // 内容编辑
	AdminRoleOperator = "operator" // 运营
	AdminRoleViewer   = "viewer"   // 只读
)

// 管理后台权限点
const (
	PermVideoRead     = "video:read"      // 查看视频和剧集
	PermVideoWrite    = "video:write"     // 修改视频和剧集
	PermUserRead      = "user:read"       // 查看前台用户
	PermMemberRead    = "member:read"     // 查看会员
	PermMemberWrite   = "member:write"    // 管理会员/兑换码
	PermFeedbackRead  = "feedback:read"   // 查看用户反馈
	PermFeedbackWrite = "feedback:write"  // 处理用户反馈
	PermPlayRateRead  = "play_rate:read"  // 查看播放封控
	PermPlayRateWrite = "play_rate:write" // 编辑/删除播放封控
	PermLogRead       = "log:read"        // 查看管理员操作日志（仅超级管理员）
	PermAdminManage   = "admin:manage"    // 管理管理员账号
)

// AdminRolePermissions 角色对应的权限
var AdminRolePermissions = map[string][]string{
	AdminRoleSuper:    {PermVideoRead, PermVideoWrite, PermUserRead, PermMemberRead, PermMemberWrite, PermFeedbackRead, PermFeedbackWrite, PermPlayRateRead, PermPlayRateWrite, PermLogRead, PermAdminManage},
	AdminRoleEditor:   {PermVideoRead, PermVideoWrite, PermUserRead, PermMemberRead, PermFeedbackRead, PermFeedbackWrite, PermPlayRateRead},
	AdminRoleOperator: {PermVideoRead, PermUserRead, PermMemberRead, PermMemberWrite, PermFeedbackRead, PermFeedbackWrite, PermPlayRateRead, PermPlayRateWrite},
	AdminRoleViewer:   {PermVideoRead, PermMemberRead, PermFeedbackRead, PermPlayRateRead},
}

// AdminRoleNames 角色中文名
var AdminRoleNames = map[string]string{
	AdminRoleSuper:    "超级管理员",
	AdminRoleEditor:   "内容编辑",
	AdminRoleOperator: "运营",
	AdminRoleViewer:   "只读",
}

// IsValidAdminRole 判断角色是否合法
func IsValidAdminRole(role string) bool {
	_, ok := AdminRolePermissions[role]
	return ok
}

// AdminPermissions 返回角色权限副本
func AdminPermissions(role string) []string {
	perms := AdminRolePermissions[role]
	out := make([]string, len(perms))
	copy(out, perms)
	return out
}

// HasAdminPermission 判断角色是否拥有指定权限
func HasAdminPermission(role, perm string) bool {
	for _, item := range AdminRolePermissions[role] {
		if item == perm {
			return true
		}
	}
	return false
}

// Admin 管理员模型
// 管理后台登录账号，用户名和密码独立于前台用户表
type Admin struct {
	ID          int64      `gorm:"primaryKey;autoIncrement;comment:管理员ID" json:"id"`                                                                            // 管理员ID，主键，自增
	Username    string     `gorm:"size:100;uniqueIndex:uk_admins_username;not null;comment:用户名" json:"username"`                                                // 用户名，唯一索引
	Password    string     `gorm:"column:password;size:255;not null;comment:密码(bcrypt加密存储)" json:"-"`                                                           // 密码哈希，不返回给客户端
	Nickname    string     `gorm:"size:100;comment:昵称" json:"nickname"`                                                                                         // 昵称
	Role        string     `gorm:"size:32;not null;default:viewer;index:idx_admins_role;comment:角色(super:超级管理员,editor:内容编辑,operator:运营,viewer:只读)" json:"role"` // 角色
	Status      int        `gorm:"column:status;not null;default:1;index:idx_admins_status;comment:状态(0:禁用,1:启用)" json:"status"`                                // 状态（0:禁用 1:启用）
	LastLoginAt *time.Time `gorm:"column:last_login_at;comment:最后登录时间" json:"last_login_at"`                                                                    // 最后登录时间
	CreatedAt   time.Time  `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`                                                                               // 创建时间
	UpdatedAt   time.Time  `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`                                                                               // 更新时间
}

// TableName 指定管理员表名
func (Admin) TableName() string {
	return "admins"
}

// 用户反馈来源（与 video_service.feedbacks.source 一致）
const (
	FeedbackSourceFeedback    = "feedback"     // 用户主动纠错反馈
	FeedbackSourceSearch      = "search"       // 搜索无结果自动记录
	FeedbackSourceSearchFuzzy = "search_fuzzy" // 搜索仅模糊命中（精确 LIKE 未命中）
)

// ValidFeedbackSources 合法来源
var ValidFeedbackSources = map[string]string{
	FeedbackSourceFeedback:    "主动反馈",
	FeedbackSourceSearch:      "搜索无结果",
	FeedbackSourceSearchFuzzy: "搜索模糊命中",
}

// IsSearchFeedbackSource 是否为搜索类自动记录（无结果 / 模糊命中）
func IsSearchFeedbackSource(source string) bool {
	return source == FeedbackSourceSearch || source == FeedbackSourceSearchFuzzy
}

// IsValidFeedbackSource 校验来源是否合法
func IsValidFeedbackSource(source string) bool {
	_, ok := ValidFeedbackSources[source]
	return ok
}

// 用户反馈问题类型
const (
	FeedbackTypePlayError      = "play_error"
	FeedbackTypeWrongContent   = "wrong_content"
	FeedbackTypeMissingEpisode = "missing_episode"
	FeedbackTypeMissingVideo   = "missing_video"
	FeedbackTypeAudioError     = "audio_error"
	FeedbackTypeRequestVideo   = "request_video"
	FeedbackTypeOther          = "other"
)

// ValidFeedbackTypes 合法问题类型及其展示文案
var ValidFeedbackTypes = map[string]string{
	FeedbackTypePlayError:      "无法播放/卡顿/花屏",
	FeedbackTypeWrongContent:   "内容错误/不对版",
	FeedbackTypeMissingEpisode: "缺少剧集",
	FeedbackTypeMissingVideo:   "缺少视频",
	FeedbackTypeAudioError:     "音画不同步/无声",
	FeedbackTypeRequestVideo:   "求片",
	FeedbackTypeOther:          "其他",
}

// IsValidFeedbackType 校验问题类型是否合法
func IsValidFeedbackType(t string) bool {
	_, ok := ValidFeedbackTypes[t]
	return ok
}

// 用户反馈处理状态
const (
	FeedbackStatusPending    = "pending"
	FeedbackStatusProcessing = "processing"
	FeedbackStatusResolved   = "resolved"
	FeedbackStatusRejected   = "rejected"
	FeedbackStatusClosed     = "closed"
)

// ValidFeedbackStatuses 合法处理状态及其展示文案
var ValidFeedbackStatuses = map[string]string{
	FeedbackStatusPending:    "待处理",
	FeedbackStatusProcessing: "处理中",
	FeedbackStatusResolved:   "已上架",
	FeedbackStatusRejected:   "已驳回",
	FeedbackStatusClosed:     "已关闭",
}

// IsValidFeedbackStatus 校验处理状态是否合法
func IsValidFeedbackStatus(status string) bool {
	_, ok := ValidFeedbackStatuses[status]
	return ok
}

// VideoFeedback 用户视频纠错/搜索无结果反馈（与 video_service 共用 feedbacks 表）
type VideoFeedback struct {
	ID            int64      `gorm:"primaryKey;autoIncrement;comment:反馈ID" json:"id"`
	UserID        int64      `gorm:"column:user_id;not null;index:idx_feedbacks_user_created,priority:1;comment:反馈/搜索用户ID" json:"user_id"`
	Source        string     `gorm:"size:20;not null;default:feedback;index:idx_feedbacks_source_created,priority:1;comment:来源方式(feedback:主动反馈,search:搜索无结果,search_fuzzy:搜索模糊命中)" json:"source"`
	VideoID       *int64     `gorm:"column:video_id;index:idx_feedbacks_video_id;comment:视频ID(缺少视频/搜索无结果时可空)" json:"video_id"`
	EpisodeID     *int64     `gorm:"column:episode_id;comment:剧集ID(可选)" json:"episode_id"`
	EpisodeNumber *int64     `gorm:"column:episode_number;comment:集数编号(可选)" json:"episode_number"`
	VideoTitle    string     `gorm:"size:255;comment:视频标题快照或缺失/搜索视频名称" json:"video_title"`
	SearchKeyword string     `gorm:"column:search_keyword;size:255;index:idx_feedbacks_search_keyword;comment:搜索关键词(source=search/search_fuzzy时填写)" json:"search_keyword"`
	ProblemType   string     `gorm:"size:32;not null;index:idx_feedbacks_type_status,priority:1;comment:问题类型" json:"problem_type"`
	Content       string     `gorm:"type:text;not null;comment:问题描述或搜索说明" json:"content"`
	Contact       string     `gorm:"size:100;comment:联系方式(可选)" json:"contact"`
	Status        string     `gorm:"size:20;not null;default:pending;index:idx_feedbacks_status_created,priority:1;index:idx_feedbacks_type_status,priority:2;comment:处理状态" json:"status"`
	AdminRemark   string     `gorm:"type:text;comment:管理员备注" json:"admin_remark"`
	HandledBy     *int64     `gorm:"column:handled_by;comment:处理人管理员ID" json:"handled_by"`
	HandledAt     *time.Time `gorm:"column:handled_at;comment:处理时间" json:"handled_at"`
	ClientDevice  string     `gorm:"column:client_device;size:100;comment:客户端设备信息" json:"client_device"`
	ClientIP      string     `gorm:"column:client_ip;size:45;comment:客户端IP" json:"client_ip"`
	CreatedAt     time.Time  `gorm:"autoCreateTime;index:idx_feedbacks_user_created,priority:2;index:idx_feedbacks_status_created,priority:2;index:idx_feedbacks_source_created,priority:2;comment:创建时间(反馈/搜索时间)" json:"created_at"`
	UpdatedAt     time.Time  `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`
}

// TableName 指定用户反馈表名
func (VideoFeedback) TableName() string {
	return "feedbacks"
}

// 用户站内信类型
const (
	UserMessageTypeFeedbackHandled = "feedback_handled" // 反馈/搜索无结果已处理通知
)

// IsFeedbackTerminalStatus 是否为反馈终态（可触发站内信）
func IsFeedbackTerminalStatus(status string) bool {
	return status == FeedbackStatusResolved ||
		status == FeedbackStatusRejected ||
		status == FeedbackStatusClosed
}

// UserMessage 用户站内信（个人定向，与 video_service 共用 user_messages 表）
type UserMessage struct {
	ID            int64     `gorm:"primaryKey;autoIncrement;comment:消息ID" json:"id"`
	UserID        int64     `gorm:"column:user_id;not null;index:idx_user_messages_user_created,priority:1;index:idx_user_messages_user_read,priority:1;comment:接收用户ID" json:"user_id"`
	Title         string    `gorm:"size:120;not null;comment:消息标题" json:"title"`
	Content       string    `gorm:"type:text;not null;comment:消息内容" json:"content"`
	Type          string    `gorm:"size:32;not null;default:feedback_handled;comment:消息类型(feedback_handled等)" json:"type"`
	RefFeedbackID *int64    `gorm:"column:ref_feedback_id;index:idx_user_messages_ref_feedback;comment:关联反馈ID(可选)" json:"ref_feedback_id"`
	IsRead        bool      `gorm:"column:is_read;not null;default:0;index:idx_user_messages_user_read,priority:2;comment:是否已读(0未读/1已读)" json:"is_read"`
	CreatedAt     time.Time `gorm:"autoCreateTime;index:idx_user_messages_user_created,priority:2;comment:创建时间" json:"created_at"`
	UpdatedAt     time.Time `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`
}

// TableName 指定用户站内信表名
func (UserMessage) TableName() string {
	return "user_messages"
}

// AdminOperationLog 管理员操作日志（增删改审计）
type AdminOperationLog struct {
	ID            int64     `gorm:"primaryKey;autoIncrement;comment:日志ID" json:"id"`
	AdminID       int64     `gorm:"column:admin_id;not null;index:idx_admin_op_logs_admin_created,priority:1;comment:操作人管理员ID" json:"admin_id"`
	AdminUsername string    `gorm:"column:admin_username;size:100;not null;comment:操作人用户名" json:"admin_username"`
	Action        string    `gorm:"size:20;not null;index:idx_admin_op_logs_action_created,priority:1;comment:操作类型(create/update/delete)" json:"action"`
	ObjectType    string    `gorm:"column:object_type;size:32;not null;index:idx_admin_op_logs_object,priority:1;comment:操作对象类型" json:"object_type"`
	ObjectID      string    `gorm:"column:object_id;size:64;index:idx_admin_op_logs_object,priority:2;comment:操作对象ID" json:"object_id"`
	ObjectName    string    `gorm:"column:object_name;size:255;comment:操作对象名称" json:"object_name"`
	BeforeData    string    `gorm:"column:before_data;type:longtext;comment:操作前关键数据(JSON)" json:"before_data"`
	AfterData     string    `gorm:"column:after_data;type:longtext;comment:操作后关键数据(JSON)" json:"after_data"`
	Result        string    `gorm:"size:20;not null;default:success;index:idx_admin_op_logs_result_created,priority:1;comment:操作结果(success/failure)" json:"result"`
	ErrorMsg      string    `gorm:"column:error_msg;size:500;comment:失败原因" json:"error_msg"`
	ClientIP      string    `gorm:"column:client_ip;size:45;comment:操作IP" json:"client_ip"`
	CreatedAt     time.Time `gorm:"autoCreateTime;index:idx_admin_op_logs_admin_created,priority:2;index:idx_admin_op_logs_action_created,priority:2;index:idx_admin_op_logs_result_created,priority:2;comment:操作时间" json:"created_at"`
}

// TableName 指定管理员操作日志表名
func (AdminOperationLog) TableName() string {
	return "admin_operation_logs"
}

// 系统配置键
const (
	SettingKeyMembershipEnabled = "membership_enabled" // 会员功能总开关：1开 0关
)

// SystemSetting 系统配置（键值）
type SystemSetting struct {
	ID        int64     `gorm:"primaryKey;autoIncrement;comment:主键" json:"id"`
	Key       string    `gorm:"column:setting_key;size:64;uniqueIndex;not null;comment:配置键" json:"setting_key"`
	Value     string    `gorm:"column:setting_value;size:512;not null;comment:配置值" json:"setting_value"`
	UpdatedAt time.Time `gorm:"autoUpdateTime;comment:更新时间" json:"updated_at"`
	CreatedAt time.Time `gorm:"autoCreateTime;comment:创建时间" json:"created_at"`
}

func (SystemSetting) TableName() string {
	return "system_settings"
}
