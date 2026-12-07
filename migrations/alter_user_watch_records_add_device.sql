-- user_watch_records 新增最后观看设备字段
-- 来源：已登录请求的 token 绑定 device（/video/play、/user/watch-progress）
ALTER TABLE `user_watch_records`
  ADD COLUMN `device` varchar(100) DEFAULT NULL COMMENT '最后观看设备' AFTER `last_position_ms`;
