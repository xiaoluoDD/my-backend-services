# ERP 采购品进度对接协议

由本服务定义，ERP 按协议推送。一个工番号对应一个项目。

## 接口

- **URL**：`POST /api/integrations/erp/procurement-progress`
- **Header**
  - `Content-Type: application/json`
  - `X-Api-Key: ProjectShow-ERP-2026`（可用环境变量 `ERP_API_KEY` 覆盖；未设置时用此默认值）
- **Body**

```json
{
  "work_no": "GW25095",
  "progress": 80
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `work_no` | string | 工番号，去首尾空格后与看板精确匹配 |
| `progress` | int | 采购品进度，0–100 整数；重复推送覆盖写入 |

## 响应

成功 `200`：

```json
{
  "ok": true,
  "msg": "采购品进度已更新",
  "project_id": 123,
  "work_no": "GW25095",
  "progress": 80
}
```

| HTTP | 含义 |
|------|------|
| 200 | 已写入「采购品进度」列 |
| 400 | 缺字段或 progress 非法 |
| 401 | API Key 无效 |
| 404 | 未找到工番号 |
| 405 | 非 POST |
| 503 | 服务未配置 `ERP_API_KEY` |

## 联调示例

```bash
curl -X POST "https://<host>/api/integrations/erp/procurement-progress" \
  -H "Content-Type: application/json" \
  -H "X-Api-Key: ProjectShow-ERP-2026" \
  -d "{\"work_no\":\"GW25095\",\"progress\":80}"
```

## 服务端配置

默认密钥已定为 **`ProjectShow-ERP-2026`**，一般无需再配。若要改，在 `wecom/.env` 写：

```bash
ERP_API_KEY=ProjectShow-ERP-2026
```

改完重启后端生效。