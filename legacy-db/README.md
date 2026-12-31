# 旧版数据库快照（已脱敏）

- 文件：`my_aur_helper.db.gz`，来自 `~/.config/com.zxp19821005.aur-helper/my_aur_helper.db`（2026-12-31 快照，4.5MB 压缩为约 859KB）。
- **已脱敏**：`settings` 表中 `github_token`、`gitee_token`、`gitlab_token` 已清空，并执行 `VACUUM`。
- 含真实业务数据：`software_info` 2030 行、`upstream_info` 1983 行、`github_tag_cache` 1213 行、`backup_software` 514 行等。
- 恢复/使用：`gzip -dc legacy-db/my_aur_helper.db.gz > /tmp/my_aur_helper.db`，新项目 POC 请只读打开副本，勿与旧版同时写入。
