#!/usr/bin/env python3
"""Local counted provider fixture. No credentials or external network needed."""
import argparse
import json
import socket
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Fixture(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, address, delay=0, events=1, gap=0):
        self.counter = 0
        self.connections = 0
        self.lock = threading.Lock()
        self.delay, self.events, self.gap = delay, events, gap
        self.entered, self.cancelled = threading.Event(), threading.Event()
        super().__init__(address, Handler)

    def get_request(self):
        conn,address=super().get_request()
        conn.setsockopt(socket.IPPROTO_TCP,socket.TCP_NODELAY,1)
        with self.lock:
            self.connections+=1
        return conn,address


class Handler(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *_):
        pass

    def reply(self, body, status=200):
        encoded = json.dumps(body, separators=(',', ':')).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(encoded)))
        self.end_headers()
        self.wfile.write(encoded)

    def chunk(self, data):
        data = data.encode()
        self.wfile.write(f'{len(data):x}\r\n'.encode() + data + b'\r\n')
        self.wfile.flush()

    def do_GET(self):
        if self.path!='/fixture-stats':
            self.reply({},501)
            return
        with self.server.lock:
            stats={'requests':self.server.counter,'connections':self.server.connections}
        self.reply(stats)

    def do_POST(self):
        try:
            doc = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
            with self.server.lock:
                self.server.counter += 1
            if self.path not in ('/mock/chat', '/v1/chat/completions', '/api/chat'):
                self.reply({}, 404)
                return
            prompt = doc['messages'][-1]['content']
            ndjson = self.path == '/api/chat'
            if self.path == '/v1/chat/completions':
                if self.headers.get('Authorization') != 'Bearer local-wire-only' or doc.get('store') is not False:
                    self.reply({}, 401)
                    return
            if prompt in ('fixture status 503','fixture status 429'):
                self.reply({'error': 'synthetic'}, int(prompt.rsplit(' ',1)[1]))
                return
            if prompt == 'fixture drop':
                self.close_connection=True
                return
            if prompt == 'fixture header stall':
                time.sleep(2)
                self.close_connection=True
                return
            if self.server.delay:
                time.sleep(self.server.delay)
            usage = {'prompt_tokens': 8, 'completion_tokens': 4, 'total_tokens': 12}
            output = 'gateway fixture response'.ljust(1024, '.')
            if not doc.get('stream'):
                if ndjson:
                    self.reply({'message': {'role': 'assistant', 'content': output}, 'done': True,
                                'done_reason': 'stop', 'prompt_eval_count': 8, 'eval_count': 4})
                else:
                    self.reply({'choices': [{'index': 0, 'message': {'role': 'assistant', 'content': output},
                                             'finish_reason': 'stop'}], 'usage': usage})
                return
            self.send_response(200)
            self.send_header('Content-Type', 'application/x-ndjson' if ndjson else 'text/event-stream')
            self.send_header('Transfer-Encoding', 'chunked')
            self.end_headers()
            for _ in range(self.server.events):
                text = 'fixture text'.ljust(64, '.')
                if ndjson:
                    self.chunk(json.dumps({'message': {'role': 'assistant', 'content': text}, 'done': False}) + '\n')
                else:
                    self.chunk('data: '+json.dumps({'choices': [{'index': 0, 'delta': {'content': text}}]})+'\n\n')
                if self.server.gap:
                    time.sleep(self.server.gap)
            self.server.entered.set()
            if prompt == 'fixture stall stream':
                # Real transport closure is observed, without a fixture-owned unbounded wait.
                self.connection.settimeout(3)
                if self.connection.recv(1) == b'':
                    self.server.cancelled.set()
                self.close_connection = True
                return
            if prompt != 'fixture truncate stream':
                if ndjson:
                    self.chunk(json.dumps({'message': {'role': 'assistant', 'content': ''},
                                           'done': True, 'done_reason': 'stop',
                                           'prompt_eval_count': 8, 'eval_count': 4})+'\n')
                else:
                    self.chunk('data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}\n\n')
                    self.chunk('data: '+json.dumps({'choices': [], 'usage': usage})+'\n\n')
                    self.chunk('data: [DONE]\n\n')
            self.wfile.write(b'0\r\n\r\n')
            self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, TimeoutError):
            self.server.cancelled.set()
            self.close_connection = True


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--port', type=int, default=18080)
    parser.add_argument('--delay-ms', type=int, default=0)
    parser.add_argument('--events', type=int, default=1)
    parser.add_argument('--gap-ms', type=int, default=0)
    args = parser.parse_args()
    with Fixture(('127.0.0.1', args.port), args.delay_ms/1000, args.events, args.gap_ms/1000) as server:
        server.serve_forever()
