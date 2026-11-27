-- 用户站内信（个人定向）
-- 管理端处理 feedbacks 后写入，C 端拉取/已读
-- 与 video_service 共用同一张表；本脚本可用于手动建表或存量环境

CREATE TABLE IF NOT EXISTS `user_messages` (
  `id` bigint NOT NULL AUTO_INCREMENT COMMENT '消息ID',
  `user_id` bigint NOT NULL COMMENT '接收用户ID',
  `title` varchar(120) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '消息标题',
  `content` text CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL COMMENT '消息内容',
  `type` varchar(32) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT 'feedback_handled' COMMENT '消息类型(feedback_handled等)',
  `ref_feedback_id` bigint DEFAULT NULL COMMENT '关联反馈ID(可选)',
  `is_read` tinyint(1) NOT NULL DEFAULT 0 COMMENT '是否已读(0未读/1已读)',
  `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
  `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_user_messages_user_created` (`user_id`,`created_at`) USING BTREE,
  KEY `idx_user_messages_user_read` (`user_id`,`is_read`) USING BTREE,
  KEY `idx_user_messages_ref_feedback` (`ref_feedback_id`) USING BTREE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC COMMENT='用户站内信';
