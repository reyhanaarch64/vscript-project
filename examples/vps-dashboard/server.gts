import std from "std:fs";
import std from "std:json";
import std from "std:os";
import std from "std:string";
import std from "std:httpServer";

function readFileMetric(path) {
    try {
        return { "value": std.fs.readFile(path), "error": null };
    } catch (error) {
        return { "value": null, "error": error.message };
    }
}

function readCommandMetric(program, args) {
    try {
        let result = std.os.run(program, args);
        if result.exitCode != 0 {
            return {
                "value": null,
                "error": result.stderr
            };
        }
        return { "value": result.stdout, "error": null };
    } catch (error) {
        return { "value": null, "error": error.message };
    }
}

function getStatus() {
    return {
        "host": readCommandMetric("hostname", []),
        "load": readFileMetric("/proc/loadavg"),
        "memory": readFileMetric("/proc/meminfo"),
        "uptime": readFileMetric("/proc/uptime"),
        "disk": readCommandMetric("df", ["-B1", "--output=size,used,avail,pcent", "/"]),
        "platform": std.os.platform,
        "architecture": std.os.arch
    };
}

let page = std.fs.readFile("index.html");

function handle(request) {
    if request.method != "GET" {
        return {
            "status": 405,
            "headers": { "allow": "GET" },
            "body": "method not allowed"
        };
    }

    if request.path == "/" {
        return {
            "status": 200,
            "headers": { "content-type": "text/html; charset=utf-8" },
            "body": page
        };
    }

    if request.path == "/api/status" {
        return {
            "status": 200,
            "headers": {
                "content-type": "application/json; charset=utf-8",
                "cache-control": "no-store"
            },
            "body": std.json.encode(getStatus())
        };
    }

    if request.path == "/healthz" {
        return {
            "status": 200,
            "headers": { "content-type": "text/plain; charset=utf-8" },
            "body": "ok"
        };
    }

    return {
        "status": 404,
        "headers": { "content-type": "text/plain; charset=utf-8" },
        "body": "not found"
    };
}

let server = std.HttpServer(8088, handle, "0.0.0.0");
print("Geats VPS dashboard listening at http://" + server.address + ":8088");
print("Read-only metrics are available at /api/status");
