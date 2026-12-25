-- 管理员自定义登录密码：在 Web 设置页修改后覆盖启动配置中的默认密码
-- 仅存储 bcrypt 散列，不保存明文；删除记录即回退使用 config.yaml 的默认密码。

CREATE TABLE IF NOT EXISTS admin_credentials (
  username TEXT PRIMARY KEY,
  password_hash TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  updated_by TEXT NOT NULL DEFAULT ''
);
