import base64
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import HTTPError
from urllib.request import Request, urlopen

from image_generator import (
    UpstreamError,
    build_image_payload,
    create_server,
    extract_images,
    fetch_models,
    generate_images,
    normalize_images_endpoint,
)

class EndpointTests(unittest.TestCase):
    def test_v1_base_url_appends_images_generations(self):
        self.assertEqual(
            normalize_images_endpoint("https://api.example.com/v1"),
            "https://api.example.com/v1/images/generations",
        )

    def test_root_url_adds_v1_and_images_generations(self):
        self.assertEqual(
            normalize_images_endpoint("https://api.example.com/"),
            "https://api.example.com/v1/images/generations",
        )

    def test_full_generation_endpoint_is_kept(self):
        self.assertEqual(
            normalize_images_endpoint("https://api.example.com/v1/images/generations?x=1"),
            "https://api.example.com/v1/images/generations",
        )

    def test_non_http_url_is_rejected(self):
        with self.assertRaises(ValueError):
            normalize_images_endpoint("file:///tmp/image")


class PayloadTests(unittest.TestCase):
    def test_payload_contains_only_supported_optional_values(self):
        payload = build_image_payload(
            model="gpt-image-test",
            prompt="  一只橘猫  ",
            size="1024x1024",
            quality="high",
            count=2,
            response_format="b64_json",
        )
        self.assertEqual(
            payload,
            {
                "model": "gpt-image-test",
                "prompt": "一只橘猫",
                "size": "1024x1024",
                "quality": "high",
                "n": 2,
                "response_format": "b64_json",
            },
        )

    def test_payload_rejects_empty_prompt(self):
        with self.assertRaises(ValueError):
            build_image_payload("gpt-image-test", "  ", "", "", 1, "b64_json")

    def test_payload_rejects_count_outside_one_to_four(self):
        with self.assertRaises(ValueError):
            build_image_payload("gpt-image-test", "cat", "", "", 5, "b64_json")


class ImageParsingTests(unittest.TestCase):
    def test_b64_png_is_converted_to_data_url(self):
        png = b"\x89PNG\r\n\x1a\n" + b"fake-image"
        images = extract_images({"data": [{"b64_json": base64.b64encode(png).decode()}]})
        self.assertEqual(len(images), 1)
        self.assertTrue(images[0]["src"].startswith("data:image/png;base64,"))
        self.assertEqual(images[0]["filename"], "image-1.png")

    def test_url_image_is_preserved(self):
        images = extract_images({"data": [{"url": "https://cdn.example.com/a.webp"}]})
        self.assertEqual(images[0]["src"], "https://cdn.example.com/a.webp")
        self.assertEqual(images[0]["filename"], "image-1.webp")

    def test_missing_images_is_an_error(self):
        with self.assertRaises(ValueError):
            extract_images({"data": []})


class _UpstreamHandler(BaseHTTPRequestHandler):
    last_headers = None
    last_body = None

    def do_GET(self):
        type(self).last_headers = dict(self.headers.items())
        if self.path == "/v1/models":
            body = json.dumps(
                {
                    "data": [
                        {"id": "gpt-5.6-sol"},
                        {"id": "gpt-image-test"},
                        {"id": "gemini-2.5-flash-image"},
                    ]
                }
            ).encode()
            self.send_response(200)
        else:
            body = b"not found"
            self.send_response(404)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        type(self).last_headers = dict(self.headers.items())
        type(self).last_body = json.loads(self.rfile.read(length))
        if self.path.startswith("/error/"):
            body = json.dumps({"error": {"message": "key rejected"}}).encode()
            self.send_response(401)
        else:
            png = b"\x89PNG\r\n\x1a\n" + b"fake-image"
            body = json.dumps(
                {"data": [{"b64_json": base64.b64encode(png).decode()}]}
            ).encode()
            self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


class GenerateTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), _UpstreamHandler)
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()
        cls.base_url = f"http://127.0.0.1:{cls.server.server_port}/v1"

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def test_generate_sends_auth_and_payload(self):
        images = generate_images(
            base_url=self.base_url,
            api_key="sk-test",
            model="test-image",
            prompt="一只橘猫",
            size="1024x1024",
            quality="high",
            count=1,
            response_format="b64_json",
            timeout=5,
        )
        self.assertEqual(_UpstreamHandler.last_headers["Authorization"], "Bearer sk-test")
        self.assertEqual(_UpstreamHandler.last_body["model"], "test-image")
        self.assertEqual(_UpstreamHandler.last_body["prompt"], "一只橘猫")
        self.assertEqual(len(images), 1)

    def test_generate_surfaces_upstream_error_message(self):
        with self.assertRaises(UpstreamError) as raised:
            generate_images(
                base_url=f"http://127.0.0.1:{self.server.server_port}/error/v1",
                api_key="sk-test",
                model="test-image",
                prompt="一只橘猫",
                size="",
                quality="",
                count=1,
                response_format="b64_json",
                timeout=5,
            )
        self.assertEqual(raised.exception.status, 401)
        self.assertIn("key rejected", str(raised.exception))

    def test_fetch_models_sorts_image_models_first(self):
        models = fetch_models(self.base_url, "sk-test", timeout=5)
        self.assertEqual(models[:2], ["gpt-image-test", "gemini-2.5-flash-image"])
        self.assertIn("gpt-5.6-sol", models)
        self.assertEqual(_UpstreamHandler.last_headers["Authorization"], "Bearer sk-test")


class WebAppTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.upstream = ThreadingHTTPServer(("127.0.0.1", 0), _UpstreamHandler)
        cls.upstream_thread = threading.Thread(target=cls.upstream.serve_forever, daemon=True)
        cls.upstream_thread.start()
        cls.app = create_server("127.0.0.1", 0)
        cls.app_thread = threading.Thread(target=cls.app.serve_forever, daemon=True)
        cls.app_thread.start()
        cls.app_url = f"http://127.0.0.1:{cls.app.server_port}"
        cls.upstream_url = f"http://127.0.0.1:{cls.upstream.server_port}/v1"

    @classmethod
    def tearDownClass(cls):
        cls.app.shutdown()
        cls.app.server_close()
        cls.upstream.shutdown()
        cls.upstream.server_close()

    def post_json(self, path, payload):
        request = Request(
            f"{self.app_url}{path}",
            data=json.dumps(payload).encode(),
            headers={"Content-Type": "application/json"},
            method="POST",
        )
        with urlopen(request, timeout=5) as response:
            return response.status, json.loads(response.read().decode())

    def test_index_serves_form(self):
        with urlopen(f"{self.app_url}/", timeout=5) as response:
            html = response.read().decode("utf-8")
        self.assertEqual(response.status, 200)
        self.assertIn("图片生成器", html)
        self.assertIn("API Key", html)

    def test_models_endpoint_returns_ids(self):
        status, payload = self.post_json(
            "/api/models", {"base_url": self.upstream_url, "api_key": "sk-test"}
        )
        self.assertEqual(status, 200)
        self.assertIn("gpt-image-test", payload["models"])

    def test_generate_endpoint_returns_images(self):
        status, payload = self.post_json(
            "/api/generate",
            {
                "base_url": self.upstream_url,
                "api_key": "sk-test",
                "model": "test-image",
                "prompt": "一只橘猫",
                "size": "1024x1024",
                "quality": "high",
                "count": 1,
                "response_format": "b64_json",
            },
        )
        self.assertEqual(status, 200)
        self.assertEqual(len(payload["images"]), 1)
        self.assertTrue(payload["images"][0]["src"].startswith("data:image/png;base64,"))

    def test_generate_endpoint_returns_400_for_missing_prompt(self):
        request = Request(
            f"{self.app_url}/api/generate",
            data=json.dumps(
                {
                    "base_url": self.upstream_url,
                    "api_key": "sk-test",
                    "model": "test-image",
                    "prompt": "",
                }
            ).encode(),
            headers={"Content-Type": "application/json"},
            method="POST",
        )
        with self.assertRaises(HTTPError) as raised:
            urlopen(request, timeout=5)
        payload = json.loads(raised.exception.read().decode())
        self.assertEqual(raised.exception.code, 400)
        self.assertIn("提示词", payload["error"])
if __name__ == "__main__":
    unittest.main()




