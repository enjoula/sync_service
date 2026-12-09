/*
 会员访问档位迁移 + 兑换码表
 Date: 2026-03-08

 用途：已有库增量升级。
 全新库请直接使用 init.sql（已合并同等结构），无需再执行本脚本。
*/

SET NAMES utf8mb4;

-- videos 默认访问档位
ALTER TABLE `videos`
  ADD COLUMN `charge_mode` varchar(32) NOT NULL DEFAULT 'free' COMMENT '访问档位(free/member_only/pay_required)' AFTER `play_count`,
  ADD KEY `idx_videos_charge_mode` (`charge_mode`);

-- episodes 单集覆盖档位
ALTER TABLE `episodes`
  ADD COLUMN `charge_mode` varchar(32) DEFAULT NULL COMMENT '单集访问档位覆盖(空则继承视频)' AFTER `subtitle_urls`;

-- 从历史 content_pricings 迁移视频档位
UPDATE `videos` v
INNER JOIN `content_pricings` cp ON cp.video_id = v.id AND cp.is_active = 1
SET v.charge_mode = cp.charge_mode
WHERE cp.charge_mode IS NOT NULL AND cp.charge_mode <> '';

-- 内容订单增加 episode_id
ALTER TABLE `content_orders`
  ADD COLUMN `episode_id` bigint DEFAULT NULL COMMENT '剧集ID(scope=episode建议填写)' AFTER `scope`,
  ADD KEY `idx_content_orders_episode_id` (`episode_id`);

-- 内容权益增加 episode_id，并尽量回填
ALTER TABLE `user_content_entitlements`
  ADD COLUMN `episode_id` bigint DEFAULT NULL COMMENT '剧集ID(scope=episode建议填写)' AFTER `scope`,
  ADD KEY `idx_uce_episode_id` (`episode_id`);

UPDATE `user_content_entitlements` uce
INNER JOIN `episodes` e
  ON e.video_id = uce.video_id
 AND e.episode_number = uce.episode_number
SET uce.episode_id = e.id
WHERE uce.scope = 'episode' AND uce.episode_id IS NULL AND uce.episode_number IS NOT NULL;

UPDATE `content_orders` co
INNER JOIN `episodes` e
  ON e.video_id = co.video_id
 AND e.episode_number = co.episode_number
SET co.episode_id = e.id
WHERE co.scope = 'episode' AND co.episode_id IS NULL AND co.episode_number IS NOT NULL;

-- 会员兑换码表
CREATE TABLE IF NOT EXISTS `membership_redeem_codes` (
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

CREATE TABLE IF NOT EXISTS `system_settings` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '主键',
  `setting_key` varchar(64) NOT NULL COMMENT '配置键',
  `setting_value` varchar(512) NOT NULL COMMENT '配置值',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_system_settings_key` (`setting_key`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='系统配置表';

INSERT INTO `system_settings` (`setting_key`, `setting_value`, `created_at`, `updated_at`)
VALUES ('membership_enabled', '1', NOW(3), NOW(3))
ON DUPLICATE KEY UPDATE `setting_key` = `setting_key`;
