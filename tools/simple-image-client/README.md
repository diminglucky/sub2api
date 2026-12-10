# 简单图片生成器

一个不依赖第三方 Python 包的本地网页工具。用户填写 OpenAI 兼容 API 地址、API Key、模型和提示词后即可生成图片。

## 启动

要求 Python 3.10 或更高版本。

Windows 双击：

```text
start.bat
```

或者命令行运行：

```powershell
python image_generator.py --open
```

默认地址：

```text
http://127.0.0.1:8765/
```

## 使用方法

1. 填写 API Base URL，例如 `https://api.superai.sbs/v1`。
2. 填写 API Key。
3. 点击「读取模型」，或手动填写该 Key 可用的图片模型。
4. 输入提示词，选择尺寸、质量、数量和返回格式。
5. 点击「生成图片」。

Base URL 可以填写：

```text
https://api.example.com
https://api.example.com/v1
https://api.example.com/v1/images/generations
```

程序会自动整理为正确的 `/v1/images/generations` 端点。

## 可选环境变量

```powershell
$env:IMAGE_API_BASE_URL="https://api.superai.sbs/v1"
$env:IMAGE_MODEL="gpt-image-2.6"
python image_generator.py --open
```

API Key 不会从环境变量预填，也不会写入磁盘。页面只把 API Key 发送到本机运行的 Python 服务，再由本机服务请求图片 API。

## 支持范围

- OpenAI 风格 `POST /v1/images/generations`
- 返回 `b64_json` 或图片 URL
- 从 `/v1/models` 读取并优先展示图片模型
- 本地预览、打开和下载结果
- 使用系统代理环境变量，例如 `HTTPS_PROXY`

暂不支持：

- 图生图 `/images/edits`
- 异步任务专有协议
- 将本工具作为公网服务部署

## 安全说明

- 服务默认只监听 `127.0.0.1`，不要随意改成局域网或公网地址。
- 本工具会把用户填写的 URL 当作请求目标；如果暴露给其他人，可能产生 SSRF 风险。
- API Key 不写入日志、不写入配置文件，也不会嵌入返回的 HTML。

## 测试

```powershell
python -m unittest -v test_image_generator.py
```

测试包含：

- Base URL 自动补全
- 请求体校验
- 鉴权头和请求参数
- Base64 与 URL 图片解析
- 上游错误信息
- 模型列表读取
- 本地 HTTP API 和首页
