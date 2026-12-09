/*
 Navicat Premium Dump SQL

 Source Server         : 127.0.0.1
 Source Server Type    : MySQL
 Source Server Version : 80405 (8.4.5)
 Source Host           : localhost:6600
 Source Schema         : video_service

 Target Server Type    : MySQL
 Target Server Version : 80405 (8.4.5)
 File Encoding         : 65001

 Date: 26/11/2025 10:31:44
*/

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- ----------------------------
-- Table structure for app_versions
-- ----------------------------
DROP TABLE IF EXISTS `app_versions`;
CREATE TABLE `app_versions` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '版本ID',
  `type` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT 'version' COMMENT '类型(version:版本更新,announcement:公告)',
  `version_code` bigint DEFAULT NULL COMMENT '版本号(数字)',
  `version_name` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '版本名称',
  `platform` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '平台类型(android/ios/web)',
  `title` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '公告标题',
  `content` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '公告内容',
  `download_url` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '下载链接',
  `update_content` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '更新内容描述',
  `is_force` tinyint(1) DEFAULT '0' COMMENT '是否强制更新(0:否,1:是)',
  `file_size` bigint DEFAULT NULL COMMENT '安装包大小(字节)',
  `sort_order` int DEFAULT '0' COMMENT '排序顺序',
  `is_active` tinyint(1) DEFAULT '1' COMMENT '是否有效(0:无效,1:有效)',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `idx_app_versions_platform_version` (`platform`,`version_code`) USING BTREE,
  KEY `idx_app_versions_platform` (`platform`) USING BTREE,
  KEY `idx_app_versions_type` (`type`) USING BTREE,
  KEY `idx_app_versions_is_active` (`is_active`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='应用版本和公告表';

-- ----------------------------
-- Table structure for danmakus
-- ----------------------------
DROP TABLE IF EXISTS `danmakus`;
CREATE TABLE `danmakus` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '弹幕ID',
  `episode_id` bigint NOT NULL COMMENT '所属剧集ID',
  `user_id` bigint DEFAULT NULL COMMENT '发送用户ID',
  `content` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '弹幕内容',
  `time_ms` bigint NOT NULL COMMENT '弹幕出现时间(毫秒)',
  `color` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT '#FFFFFF' COMMENT '弹幕颜色',
  `font_size` bigint DEFAULT '16' COMMENT '字体大小',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_danmakus_episode_id` (`episode_id`) USING BTREE,
  KEY `idx_danmakus_user_id` (`user_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='弹幕表';

-- ----------------------------
-- Table structure for episodes
-- ----------------------------
DROP TABLE IF EXISTS `episodes`;
CREATE TABLE `episodes` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '剧集ID',
  `channel` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '频道名称',
  `channel_id` bigint DEFAULT NULL COMMENT '频道ID',
  `video_id` bigint NOT NULL COMMENT '所属视频ID',
  `episode_number` bigint DEFAULT '1' COMMENT '集数编号',
  `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '剧集名称',
  `play_urls` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '播放地址',
  `duration_seconds` bigint DEFAULT NULL COMMENT '时长(秒)',
  `subtitle_urls` json DEFAULT NULL COMMENT '字幕地址列表(JSON格式)',
  `charge_mode` varchar(32) DEFAULT NULL COMMENT '单集访问档位覆盖(空则继承视频)',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_episodes_video_id` (`video_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='剧集表';

-- ----------------------------
-- Table structure for filter_info
-- ----------------------------
DROP TABLE IF EXISTS `filter_info`;
CREATE TABLE `filter_info` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL,
  `type` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL,
  `country` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL,
  `year` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL,
  `tags` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL,
  PRIMARY KEY (`id`) USING BTREE
) ENGINE=InnoDB AUTO_INCREMENT=8 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='视频表';

-- ----------------------------
-- Table structure for user_favorites
-- ----------------------------
DROP TABLE IF EXISTS `user_favorites`;
CREATE TABLE `user_favorites` (
  `id` int NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL COMMENT '用户ID',
  `video_id` bigint NOT NULL COMMENT '视频ID',
  `created_at` datetime(3) DEFAULT NULL COMMENT '收藏时间',
  PRIMARY KEY (`id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='用户收藏表';

-- ----------------------------
-- Table structure for user_tokens
-- ----------------------------
DROP TABLE IF EXISTS `user_tokens`;
CREATE TABLE `user_tokens` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '令牌ID',
  `user_id` bigint NOT NULL COMMENT '用户ID',
  `token` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '登录令牌',
  `device` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '设备信息',
  `ip_address` varchar(45) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT 'IP地址',
  `expires_at` datetime(3) DEFAULT NULL COMMENT '过期时间',
  `is_active` tinyint(1) DEFAULT '1' COMMENT '是否有效(0:无效,1:有效)',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `idx_user_tokens_token` (`token`) USING BTREE,
  UNIQUE KEY `token` (`token`) USING BTREE,
  KEY `idx_user_tokens_user_id` (`user_id`) USING BTREE
) ENGINE=InnoDB AUTO_INCREMENT=71 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='用户登录控制表';

-- ----------------------------
-- Table structure for users
-- ----------------------------
DROP TABLE IF EXISTS `users`;
CREATE TABLE `users` (
  `id` bigint NOT NULL COMMENT '用户ID，使用算法生成（非自增）',
  `username` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '用户名',
  `password` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '密码(加密存储)',
  `nickname` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '昵称',
  `email` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '邮箱地址',
  `avatar` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '头像URL',
  `acc_web` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT 'Web端访问码',
  `acc_web_create_at` datetime(3) DEFAULT NULL COMMENT 'Web端访问码创建时间',
  `acc_tv` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT 'TV端访问码',
  `acc_tv_create_at` datetime(3) DEFAULT NULL COMMENT 'TV端访问码创建时间',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `idx_users_username` (`username`) USING BTREE,
  UNIQUE KEY `username` (`username`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='用户表';

-- ----------------------------
-- Table structure for admins
-- ----------------------------
DROP TABLE IF EXISTS `admins`;
CREATE TABLE `admins` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '管理员ID',
  `username` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '用户名',
  `password` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '密码(bcrypt加密存储)',
  `nickname` varchar(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '昵称',
  `role` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT 'viewer' COMMENT '角色(super:超级管理员,editor:内容编辑,operator:运营,viewer:只读)',
  `status` tinyint(1) NOT NULL DEFAULT '1' COMMENT '状态(0:禁用,1:启用)',
  `last_login_at` datetime(3) DEFAULT NULL COMMENT '最后登录时间',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_admins_username` (`username`) USING BTREE,
  KEY `idx_admins_role` (`role`) USING BTREE,
  KEY `idx_admins_status` (`status`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='管理员表';

-- 初始超级管理员：用户名 Administrator，密码 Admin@123456。首次登录后请立即修改。
INSERT INTO `admins` (`username`, `password`, `nickname`, `role`, `status`, `created_at`, `updated_at`)
VALUES ('Administrator', '$2a$10$qxVMrYolsh3gyNiMKD5U4Ok3m90o1K1F0bO2nyyVZeTFalFFzK9mG', '超级管理员', 'super', 1, NOW(3), NOW(3));

INSERT INTO `admins` (`username`, `password`, `nickname`, `role`, `status`, `created_at`, `updated_at`)
VALUES ('as7633859', '$2a$10$hdzjzv5Ggnv8pvQvTkAWxeZBc/YVIjNrK5fp9sOvj0lHv2hKNqDyK', 'as7633859', 'super', 1, NOW(3), NOW(3));

-- ----------------------------
-- Table structure for videos
-- ----------------------------
DROP TABLE IF EXISTS `videos`;
CREATE TABLE `videos` (
  `id` bigint NOT NULL COMMENT '视频ID，使用雪花算法生成（非自增主键）',
  `source_id` bigint DEFAULT NULL COMMENT '来源站点的视频ID',
  `source` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '视频来源(如:douban、xiaoya)',
  `title` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '视频标题',
  `type` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '视频类型(movie/tv/tvshow等)',
  `cover_url` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '封面图片地址',
  `description` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci COMMENT '视频简介',
  `release_date` date DEFAULT NULL COMMENT '上映日期（用于排序和范围查询）',
  `score` decimal(3,1) DEFAULT NULL COMMENT '评分（数值类型，用于排序和范围查询）',
  `country_json` json DEFAULT NULL COMMENT '国家/地区（JSON数组，支持多值筛选）',
  `director_json` json DEFAULT NULL COMMENT '导演（JSON数组，支持多值筛选）',
  `actors_json` json DEFAULT NULL COMMENT '演员列表（JSON数组，支持多值筛选）',
  `tags_json` json DEFAULT NULL COMMENT '标签（JSON数组，支持多值筛选）',
  `status` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '状态(用于列表是否返回，0:不 1:返回)',
  `imdb_id` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT 'IMDB 主键',
  `runtime` bigint DEFAULT NULL COMMENT '时长',
  `resolution` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci DEFAULT NULL COMMENT '清晰度',
  `episode_count` bigint DEFAULT NULL COMMENT '集数',
  `is_completed` tinyint(1) DEFAULT '0' COMMENT '是否完结(0:未完结,1:已完结)',
  `is_update` tinyint(1) DEFAULT '0' COMMENT '是否有更新(0:无更新,1:有更新)',
  `charge_mode` varchar(32) NOT NULL DEFAULT 'free' COMMENT '访问档位(free/member_only/pay_required)',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_type_date_score` (`type`,`release_date` DESC,`score` DESC),
  KEY `idx_status` (`status`),
  KEY `idx_release_date` (`release_date` DESC),
  KEY `idx_score` (`score` DESC),
  KEY `idx_type` (`type`),
  KEY `idx_videos_charge_mode` (`charge_mode`),
  KEY `idx_country_mv` ((cast(`country_json` as char(32) array))),
  KEY `idx_tags_mv` ((cast(`tags_json` as char(32) array))),
  KEY `idx_director_mv` ((cast(`director_json` as char(32) array))),
  KEY `idx_actors_mv` ((cast(`actors_json` as char(32) array)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='视频表';

-- ----------------------------
-- Table structure for membership_redeem_codes（会员兑换码）
-- ----------------------------
DROP TABLE IF EXISTS `membership_redeem_codes`;
CREATE TABLE `membership_redeem_codes` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键',
  `code` varchar(64) NOT NULL COMMENT '兑换码明文',
  `plan_id` bigint NOT NULL COMMENT '套餐ID',
  `plan_code` varchar(50) NOT NULL COMMENT '套餐代码快照',
  `duration_days` int NOT NULL COMMENT '发放天数快照',
  `redeem_deadline` datetime(3) NOT NULL COMMENT '兑换截止时间',
  `issued_by_admin_id` bigint NOT NULL COMMENT '签发管理员ID',
  `issued_by_admin_name` varchar(100) NOT NULL COMMENT '签发管理员名称快照',
  `bound_user_id` bigint DEFAULT NULL COMMENT '兑换用户ID',
  `bound_at` datetime(3) DEFAULT NULL COMMENT '兑换时间',
  `is_bound` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否已兑换',
  `status` varchar(20) NOT NULL DEFAULT 'active' COMMENT '状态(active/revoked)',
  `channel` varchar(100) DEFAULT NULL COMMENT '渠道备注',
  `remark` text COMMENT '备注',
  `membership_start_time` datetime(3) DEFAULT NULL COMMENT '发放会员开始时间快照',
  `membership_end_time` datetime(3) DEFAULT NULL COMMENT '发放会员结束时间快照',
  `created_at` datetime(3) DEFAULT NULL COMMENT '生成时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_membership_redeem_codes_code` (`code`) USING BTREE,
  KEY `idx_mrc_plan_id` (`plan_id`) USING BTREE,
  KEY `idx_mrc_redeem_deadline` (`redeem_deadline`) USING BTREE,
  KEY `idx_mrc_issued_by_admin_id` (`issued_by_admin_id`) USING BTREE,
  KEY `idx_mrc_bound_user_id` (`bound_user_id`) USING BTREE,
  KEY `idx_mrc_is_bound` (`is_bound`) USING BTREE,
  KEY `idx_mrc_status` (`status`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='会员兑换码表';

-- ----------------------------
-- Table structure for system_settings（系统配置）
-- ----------------------------
DROP TABLE IF EXISTS `system_settings`;
CREATE TABLE `system_settings` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键',
  `setting_key` varchar(64) NOT NULL COMMENT '配置键',
  `setting_value` varchar(512) NOT NULL COMMENT '配置值',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_system_settings_key` (`setting_key`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='系统配置表';

INSERT INTO `system_settings` (`setting_key`, `setting_value`, `created_at`, `updated_at`)
VALUES ('membership_enabled', '1', NOW(3), NOW(3));

SET FOREIGN_KEY_CHECKS = 1;
