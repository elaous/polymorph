"""A local stand-in for S3 PutObject. Prints its port, then serves."""

import hashlib
import io
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DENIED = b"<Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>"


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_PUT(self) -> None:
        data = self.body()
        path = self.path.partition("?")[0]
        if path.startswith("/denied/"):
            self.reply(403, DENIED, {"Content-Type": "application/xml"})
        else:
            etag = hashlib.md5(path.encode() + b"\n" + data).hexdigest()
            self.reply(200, b"", {"ETag": f'"{etag}"'})

    def body(self) -> bytes:
        """Reads the body, undoing HTTP and AWS chunking."""
        if self.headers.get("Transfer-Encoding", "").lower() == "chunked":
            data = b""
            while size := int(self.rfile.readline().split(b";")[0], 16):
                data += self.rfile.read(size)
                self.rfile.readline()
            while self.rfile.readline().strip():
                pass
        else:
            data = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if "aws-chunked" not in self.headers.get("Content-Encoding", ""):
            return data
        stream, out = io.BytesIO(data), b""
        while size := int(stream.readline().split(b";")[0], 16):
            out += stream.read(size)
            stream.readline()
        return out

    def reply(self, status: int, body: bytes, headers: dict[str, str]) -> None:
        self.send_response(status)
        for name, value in headers.items():
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args: object) -> None:
        pass


server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
print(server.server_address[1], flush=True)
server.serve_forever()
