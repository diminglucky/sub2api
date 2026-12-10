import argparse
import base64
import json
import os
import re
import sys
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import PurePosixPath
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit, urlunsplit
from urllib.request import Request, urlopen

class UpstreamError(RuntimeError):
    def __init__(self, message: str, status: int | None = None):
        super().__init__(message)
        self.status = status


def normalize_images_endpoint(base_url: str) -> str:
    value = base_url.strip().rstrip("/")
    parsed = urlsplit(value)
    if parsed.scheme not in {"http", "https"} or not parsed.netloc:
        raise ValueError("API 地址必须是 http:// 或 https:// 开头的完整 URL")
    path = parsed.path.rstrip("/")
    if path.endswith("/images/generations") or path.endswith("/images/edits"):
        return urlunsplit((parsed.scheme, parsed.netloc, path, "", ""))
    if not path.endswith("/v1"):
        path = f"{path}/v1"
    return urlunsplit((parsed.scheme, parsed.netloc, f"{path}/images/generations", "", ""))


def normalize_models_endpoint(base_url: str) -> str:
    value = base_url.strip().rstrip("/")
    parsed = urlsplit(value)
    if parsed.scheme not in {"http", "https"} or not parsed.netloc:
        raise ValueError("API 地址必须是 http:// 或 https:// 开头的完整 URL")
    path = parsed.path.rstrip("/")
    for suffix in ("/images/generations", "/images/edits"):
        if path.endswith(suffix):
            path = path[: -len(suffix)]
            break
    if not path.endswith("/v1"):
        path = f"{path}/v1"
    return urlunsplit((parsed.scheme, parsed.netloc, f"{path}/models", "", ""))


def build_image_payload(
    model: str,
    prompt: str,
    size: str,
    quality: str,
    count: int,
    response_format: str,
) -> dict:
    prompt = prompt.strip()
    model = model.strip()
    if not model:
        raise ValueError("请填写图片模型")
    if not prompt:
        raise ValueError("请填写提示词")
    count = int(count)
    if count < 1 or count > 4:
        raise ValueError("图片数量必须在 1 到 4 之间")
    payload = {
        "model": model,
        "prompt": prompt,
        "n": count,
        "response_format": response_format,
    }
    if size.strip():
        payload["size"] = size.strip()
    if quality.strip():
        payload["quality"] = quality.strip()
    return payload


def detect_image_type(data: bytes) -> tuple[str, str]:
    if data.startswith(b"\x89PNG\r\n\x1a\n"):
        return "image/png", "png"
    if data.startswith(b"\xff\xd8\xff"):
        return "image/jpeg", "jpg"
    if data.startswith((b"GIF87a", b"GIF89a")):
        return "image/gif", "gif"
    if data.startswith(b"RIFF") and data[8:12] == b"WEBP":
        return "image/webp", "webp"
    if data.startswith(b"<svg") or b"<svg" in data[:512].lower():
        return "image/svg+xml", "svg"
    return "image/png", "png"


def extract_images(payload: dict) -> list[dict]:
    items = payload.get("data")
    if not isinstance(items, list):
        raise ValueError("上游响应中没有 data 图片列表")
    images = []
    for index, item in enumerate(items, start=1):
        if not isinstance(item, dict):
            continue
        b64_value = item.get("b64_json") or item.get("b64")
        if isinstance(b64_value, str) and b64_value.strip():
            value = b64_value.strip()
            if value.startswith("data:"):
                images.append({"src": value, "filename": f"image-{index}.png"})
                continue
            try:
                raw = base64.b64decode(value, validate=True)
            except ValueError as exc:
                raise ValueError(f"第 {index} 张图片的 base64 数据无效") from exc
            mime, extension = detect_image_type(raw)
            images.append(
                {
                    "src": f"data:{mime};base64,{value}",
                    "filename": f"image-{index}.{extension}",
                }
            )
            continue
        url = item.get("url") or item.get("image_url")
        if isinstance(url, str) and url.strip():
            url = url.strip()
            suffix = PurePosixPath(urlsplit(url).path).suffix.lower().lstrip(".")
            extension = suffix if suffix in {"png", "jpg", "jpeg", "webp", "gif", "svg"} else "png"
            images.append({"src": url, "filename": f"image-{index}.{extension}"})
    if not images:
        raise ValueError("上游没有返回可显示的图片")
    return images


def extract_error_message(body: bytes, status: int) -> str:
    text = body.decode("utf-8", errors="replace").strip()
    try:
        payload = json.loads(text)
    except json.JSONDecodeError:
        return text[:1000] or f"图片 API 返回 HTTP {status}"
    error = payload.get("error") if isinstance(payload, dict) else None
    if isinstance(error, dict):
        message = error.get("message")
        if message:
            return str(message)
    if isinstance(error, str) and error:
        return error
    if isinstance(payload, dict) and payload.get("message"):
        return str(payload["message"])
    return text[:1000] or f"图片 API 返回 HTTP {status}"


def _request_json(request: Request, timeout: int, action: str) -> dict:
    try:
        with urlopen(request, timeout=timeout) as response:
            body = response.read()
    except HTTPError as exc:
        message = extract_error_message(exc.read(), exc.code)
        raise UpstreamError(f"{action}失败：{message}", exc.code) from exc
    except URLError as exc:
        raise UpstreamError(f"无法连接图片 API：{exc.reason}") from exc
    except TimeoutError as exc:
        raise UpstreamError("图片 API 请求超时，请检查网络或代理设置") from exc
    try:
        return json.loads(body.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise UpstreamError(f"{action}失败：图片 API 返回的不是有效 JSON") from exc


def fetch_models(base_url: str, api_key: str, timeout: int = 30) -> list[str]:
    api_key = api_key.strip()
    if not api_key:
        raise ValueError("请填写 API Key")
    request = Request(
        normalize_models_endpoint(base_url),
        headers={
            "Authorization": f"Bearer {api_key}",
            "Accept": "application/json",
            "User-Agent": "simple-image-client/1.0",
        },
        method="GET",
    )
    result = _request_json(request, timeout, "读取模型")
    items = result.get("data")
    if not isinstance(items, list):
        raise UpstreamError("模型列表响应中没有 data 数组")
    names = []
    seen = set()
    for item in items:
        if not isinstance(item, dict):
            continue
        name = str(item.get("id") or "").strip()
        if name and name not in seen:
            names.append(name)
            seen.add(name)
    image_hint = re.compile(
        r"(image|imagine|banana|flux|dall-e|midjourney|seedream|recraft|ideogram)",
        re.IGNORECASE,
    )
    return [name for name in names if image_hint.search(name)] + [
        name for name in names if not image_hint.search(name)
    ]


def generate_images(
    *,
    base_url: str,
    api_key: str,
    model: str,
    prompt: str,
    size: str,
    quality: str,
    count: int,
    response_format: str,
    timeout: int = 300,
) -> list[dict]:
    api_key = api_key.strip()
    if not api_key:
        raise ValueError("请填写 API Key")
    endpoint = normalize_images_endpoint(base_url)
    payload = build_image_payload(model, prompt, size, quality, count, response_format)
    request = Request(
        endpoint,
        data=json.dumps(payload, ensure_ascii=False).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
            "Accept": "application/json",
            "User-Agent": "simple-image-client/1.0",
        },
        method="POST",
    )
    result = _request_json(request, timeout, "图片生成")
    return extract_images(result)



APP_HTML = r'''<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>图片生成器</title>
  <style>
    :root {
      color-scheme: light;
      --bg: #f5f1eb;
      --panel: rgba(255, 255, 255, 0.88);
      --line: #e5ddd3;
      --text: #27231f;
      --muted: #786f66;
      --accent: #e45d2c;
      --accent-dark: #b9441c;
      --error-bg: #fff0ed;
      --error: #b42318;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      font-family: "Segoe UI", "Microsoft YaHei", sans-serif;
      color: var(--text);
      background:
        radial-gradient(circle at 10% 0%, rgba(255, 191, 142, .45), transparent 32rem),
        radial-gradient(circle at 95% 10%, rgba(174, 210, 255, .42), transparent 30rem),
        var(--bg);
    }
    main {
      width: min(1120px, calc(100% - 32px));
      margin: 0 auto;
      padding: 36px 0 64px;
    }
    header { margin-bottom: 22px; }
    h1 { margin: 0 0 8px; font-size: clamp(28px, 4vw, 42px); letter-spacing: -.04em; }
    header p { margin: 0; color: var(--muted); line-height: 1.7; }
    .layout { display: grid; grid-template-columns: minmax(320px, 420px) 1fr; gap: 20px; align-items: start; }
    .panel {
      border: 1px solid var(--line);
      border-radius: 20px;
      background: var(--panel);
      box-shadow: 0 18px 55px rgba(77, 54, 37, .08);
      backdrop-filter: blur(12px);
    }
    form { padding: 22px; }
    .field { margin-bottom: 15px; }
    label { display: block; margin-bottom: 7px; font-size: 13px; font-weight: 700; }
    .hint { margin: 6px 0 0; color: var(--muted); font-size: 12px; line-height: 1.5; }
    input, select, textarea {
      width: 100%;
      border: 1px solid var(--line);
      border-radius: 12px;
      background: #fff;
      color: var(--text);
      font: inherit;
      outline: none;
      transition: border-color .15s, box-shadow .15s;
    }
    input, select { height: 44px; padding: 0 12px; }
    textarea { min-height: 132px; padding: 12px; resize: vertical; line-height: 1.6; }
    input:focus, select:focus, textarea:focus {
      border-color: var(--accent);
      box-shadow: 0 0 0 3px rgba(228, 93, 44, .13);
    }
    .row { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
    .model-row { display: grid; grid-template-columns: 1fr auto; gap: 10px; }
    button {
      border: 0;
      border-radius: 12px;
      font: inherit;
      font-weight: 750;
      cursor: pointer;
      transition: transform .15s, opacity .15s, background .15s;
    }
    button:hover:not(:disabled) { transform: translateY(-1px); }
    button:disabled { cursor: not-allowed; opacity: .55; }
    .secondary { padding: 0 16px; border: 1px solid var(--line); background: #fff; }
    .primary {
      width: 100%;
      min-height: 50px;
      margin-top: 6px;
      color: #fff;
      background: linear-gradient(135deg, var(--accent), var(--accent-dark));
      box-shadow: 0 10px 26px rgba(228, 93, 44, .24);
    }
    .status { min-height: 22px; margin: 13px 0 0; color: var(--muted); font-size: 13px; line-height: 1.55; }
    .status.error {
      padding: 10px 12px;
      border-radius: 10px;
      color: var(--error);
      background: var(--error-bg);
    }
    .results { min-height: 480px; padding: 22px; }
    .empty {
      display: grid;
      min-height: 430px;
      place-items: center;
      text-align: center;
      color: var(--muted);
      line-height: 1.8;
    }
    .empty-mark {
      display: grid;
      width: 72px;
      height: 72px;
      margin: 0 auto 12px;
      place-items: center;
      border: 1px solid var(--line);
      border-radius: 22px;
      background: linear-gradient(145deg, #fff, #f3ebe2);
      font-size: 30px;
    }
    .gallery { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
    .card { overflow: hidden; border: 1px solid var(--line); border-radius: 16px; background: #fff; }
    .card img { display: block; width: 100%; aspect-ratio: 1 / 1; object-fit: contain; background: #f0ebe5; }
    .card-footer { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 10px 12px; }
    .card-footer span { overflow: hidden; color: var(--muted); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
    .link {
      flex: 0 0 auto;
      color: var(--accent-dark);
      font-size: 13px;
      font-weight: 700;
      text-decoration: none;
    }
    @media (max-width: 820px) {
      main { width: min(100% - 20px, 680px); padding-top: 20px; }
      .layout { grid-template-columns: 1fr; }
      .results { min-height: 320px; }
      .empty { min-height: 260px; }
    }
    @media (max-width: 520px) {
      .row, .gallery { grid-template-columns: 1fr; }
      form, .results { padding: 16px; }
    }
  </style>
</head>
<body>
<main>
  <header>
    <h1>图片生成器</h1>
    <p>填写 OpenAI 兼容接口地址、API Key、模型和提示词。API Key 只发送到本机服务，不会写入磁盘。</p>
  </header>
  <div class="layout">
    <section class="panel">
      <form id="generate-form">
        <div class="field">
          <label for="base-url">API Base URL</label>
          <input id="base-url" name="base_url" placeholder="https://api.example.com/v1" required>
          <p class="hint">可填根地址或 /v1 地址，程序会自动补全 /v1/images/generations。</p>
        </div>
        <div class="field">
          <label for="api-key">API Key</label>
          <input id="api-key" name="api_key" type="password" placeholder="sk-..." autocomplete="new-password" required>
        </div>
        <div class="field">
          <label for="model">图片模型</label>
          <div class="model-row">
            <input id="model" name="model" list="model-options" placeholder="点击右侧读取，或手动填写" required>
            <button id="load-models" class="secondary" type="button">读取模型</button>
          </div>
          <datalist id="model-options"></datalist>
          <p class="hint">必须使用该 Key 的 /v1/models 返回的模型 ID。</p>
        </div>
        <div class="field">
          <label for="prompt">提示词</label>
          <textarea id="prompt" name="prompt" placeholder="例如：一只趴在桌上的橘猫，柔和窗边自然光，电影感，极简背景" required></textarea>
        </div>
        <div class="row">
          <div class="field">
            <label for="size">尺寸</label>
            <input id="size" name="size" list="size-options" value="1024x1024" placeholder="auto 或 1024x1024">
            <datalist id="size-options">
              <option value="auto"></option>
              <option value="1024x1024"></option>
              <option value="1536x1024"></option>
              <option value="1024x1536"></option>
              <option value="2048x2048"></option>
            </datalist>
          </div>
          <div class="field">
            <label for="quality">质量</label>
            <select id="quality" name="quality">
              <option value="auto">自动</option>
              <option value="low">低</option>
              <option value="medium">中</option>
              <option value="high">高</option>
            </select>
          </div>
        </div>
        <div class="row">
          <div class="field">
            <label for="count">数量</label>
            <input id="count" name="count" type="number" min="1" max="4" value="1">
          </div>
          <div class="field">
            <label for="response-format">返回格式</label>
            <select id="response-format" name="response_format">
              <option value="b64_json">Base64</option>
              <option value="url">URL</option>
            </select>
          </div>
        </div>
        <button id="generate" class="primary" type="submit">生成图片</button>
        <p id="status" class="status" role="status"></p>
      </form>
    </section>
    <section class="panel results">
      <div id="empty" class="empty">
        <div>
          <div class="empty-mark">✦</div>
          <strong>等待生成</strong><br>
          结果会显示在这里，并支持打开或下载
        </div>
      </div>
      <div id="gallery" class="gallery" hidden></div>
    </section>
  </div>
</main>
<script>
  const defaults = __DEFAULTS__;
  const baseUrlInput = document.getElementById("base-url");
  const apiKeyInput = document.getElementById("api-key");
  const modelInput = document.getElementById("model");
  const promptInput = document.getElementById("prompt");
  const sizeInput = document.getElementById("size");
  const qualityInput = document.getElementById("quality");
  const countInput = document.getElementById("count");
  const responseFormatInput = document.getElementById("response-format");
  const modelOptions = document.getElementById("model-options");
  const form = document.getElementById("generate-form");
  const generateButton = document.getElementById("generate");
  const loadModelsButton = document.getElementById("load-models");
  const status = document.getElementById("status");
  const empty = document.getElementById("empty");
  const gallery = document.getElementById("gallery");

  baseUrlInput.value = defaults.baseUrl || "";
  modelInput.value = defaults.model || "";

  function setStatus(text, isError = false) {
    status.textContent = text;
    status.classList.toggle("error", isError);
  }

  async function readJSON(response) {
    const data = await response.json().catch(() => null);
    if (!response.ok) throw new Error(data?.error || `请求失败 (${response.status})`);
    return data;
  }

  loadModelsButton.addEventListener("click", async () => {
    if (!baseUrlInput.value.trim() || !apiKeyInput.value.trim()) {
      setStatus("请先填写 API Base URL 和 API Key。", true);
      return;
    }
    loadModelsButton.disabled = true;
    setStatus("正在读取模型...");
    try {
      const response = await fetch("/api/models", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ base_url: baseUrlInput.value, api_key: apiKeyInput.value }),
      });
      const data = await readJSON(response);
      modelOptions.replaceChildren(...data.models.map((name) => {
        const option = document.createElement("option");
        option.value = name;
        return option;
      }));
      if (!modelInput.value && data.models.length) modelInput.value = data.models[0];
      setStatus(`已读取 ${data.models.length} 个模型${data.models.length ? "，图片模型已排在前面" : ""}。`);
    } catch (error) {
      setStatus(error.message, true);
    } finally {
      loadModelsButton.disabled = false;
    }
  });

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    generateButton.disabled = true;
    setStatus("正在请求图片，最长可能需要数分钟...");
    try {
      const response = await fetch("/api/generate", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          base_url: baseUrlInput.value,
          api_key: apiKeyInput.value,
          model: modelInput.value,
          prompt: promptInput.value,
          size: sizeInput.value,
          quality: qualityInput.value,
          count: Number(countInput.value || 1),
          response_format: responseFormatInput.value,
        }),
      });
      const data = await readJSON(response);
      renderImages(data.images);
      setStatus(`生成完成，共 ${data.images.length} 张图片。`);
    } catch (error) {
      setStatus(error.message, true);
    } finally {
      generateButton.disabled = false;
    }
  });

  function renderImages(images) {
    gallery.replaceChildren(...images.map((image, index) => {
      const card = document.createElement("article");
      card.className = "card";
      const img = document.createElement("img");
      img.src = image.src;
      img.alt = `生成结果 ${index + 1}`;
      img.loading = "lazy";
      const footer = document.createElement("div");
      footer.className = "card-footer";
      const name = document.createElement("span");
      name.textContent = image.filename || `image-${index + 1}`;
      const link = document.createElement("a");
      link.className = "link";
      link.href = image.src;
      link.textContent = "打开/下载";
      link.target = "_blank";
      link.rel = "noopener";
      link.download = image.filename || `image-${index + 1}.png`;
      footer.append(name, link);
      card.append(img, footer);
      return card;
    }));
    empty.hidden = true;
    gallery.hidden = false;
  }

  promptInput.addEventListener("keydown", (event) => {
    if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
      event.preventDefault();
      form.requestSubmit();
    }
  });
</script>
</body>
</html>'''


def _script_json(value: str) -> str:
    return json.dumps(value, ensure_ascii=False).replace("</", "<\\/")


def render_index() -> str:
    defaults = {
        "baseUrl": os.environ.get("IMAGE_API_BASE_URL", "https://api.superai.sbs/v1"),
        "model": os.environ.get("IMAGE_MODEL", ""),
    }
    return APP_HTML.replace("__DEFAULTS__", _script_json(defaults))


class LocalImageClientHandler(BaseHTTPRequestHandler):
    server_version = "SimpleImageClient/1.0"

    def _read_json(self) -> dict:
        try:
            length = int(self.headers.get("Content-Length", "0"))
        except ValueError as exc:
            raise ValueError("请求长度无效") from exc
        if length <= 0 or length > 2_000_000:
            raise ValueError("请求体为空或过大")
        try:
            payload = json.loads(self.rfile.read(length).decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as exc:
            raise ValueError("请求体不是有效 JSON") from exc
        if not isinstance(payload, dict):
            raise ValueError("请求体必须是 JSON 对象")
        return payload

    def _send_json(self, status: int, payload: dict) -> None:
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def _send_html(self, html: str) -> None:
        body = html.encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self) -> None:
        if self.path.split("?", 1)[0] == "/":
            self._send_html(render_index())
            return
        if self.path == "/health":
            self._send_json(200, {"ok": True})
            return
        self._send_json(404, {"error": "页面不存在"})

    def do_POST(self) -> None:
        try:
            payload = self._read_json()
            if self.path == "/api/models":
                models = fetch_models(
                    str(payload.get("base_url") or ""),
                    str(payload.get("api_key") or ""),
                )
                self._send_json(200, {"models": models})
                return
            if self.path == "/api/generate":
                images = generate_images(
                    base_url=str(payload.get("base_url") or ""),
                    api_key=str(payload.get("api_key") or ""),
                    model=str(payload.get("model") or ""),
                    prompt=str(payload.get("prompt") or ""),
                    size=str(payload.get("size") or ""),
                    quality=str(payload.get("quality") or ""),
                    count=int(payload.get("count") or 1),
                    response_format=str(payload.get("response_format") or "b64_json"),
                )
                self._send_json(200, {"images": images})
                return
            self._send_json(404, {"error": "接口不存在"})
        except (ValueError, TypeError) as exc:
            self._send_json(400, {"error": str(exc)})
        except UpstreamError as exc:
            status = exc.status if exc.status and 400 <= exc.status <= 599 else 502
            self._send_json(status, {"error": str(exc)})
        except Exception as exc:
            print(f"本地服务内部错误: {type(exc).__name__}: {exc}", file=sys.stderr)
            self._send_json(500, {"error": "本地服务内部错误，请查看运行窗口"})

    def log_message(self, fmt: str, *args) -> None:
        return


class LocalImageClientServer(ThreadingHTTPServer):
    daemon_threads = True


def create_server(host: str = "127.0.0.1", port: int = 0) -> LocalImageClientServer:
    return LocalImageClientServer((host, port), LocalImageClientHandler)


def main() -> int:
    parser = argparse.ArgumentParser(description="本地图片生成器")
    parser.add_argument("--host", default="127.0.0.1", help="监听地址，默认仅本机")
    parser.add_argument("--port", type=int, default=8765, help="监听端口，默认 8765")
    parser.add_argument("--open", action="store_true", help="启动后自动打开浏览器")
    args = parser.parse_args()
    if args.host not in {"127.0.0.1", "localhost", "::1"}:
        print("警告：服务未绑定到本机地址，局域网用户都可能访问。", file=sys.stderr)
    server = create_server(args.host, args.port)
    host, port = server.server_address[:2]
    url = f"http://{'127.0.0.1' if host in {'0.0.0.0', '::'} else host}:{port}/"
    print(f"图片生成器已启动：{url}")
    print("按 Ctrl+C 停止服务。")
    if args.open:
        webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n正在停止...")
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())



