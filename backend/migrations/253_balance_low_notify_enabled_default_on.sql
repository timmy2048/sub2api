-- 余额不足提醒的全局开关。未写入 settings 时按开启处理，并在这里落成 true，
-- 这样管理后台读到的是已存储的开启，而不是表单初值 false 在下次保存时写回去。
-- 已有行（包括管理员显式关闭）保持不变。用户个人开关 balance_notify_enabled 不在此列。
INSERT INTO settings (key, value, updated_at)
VALUES ('balance_low_notify_enabled', 'true', NOW())
ON CONFLICT (key) DO NOTHING;
