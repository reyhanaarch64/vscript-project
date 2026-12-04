# geats

geats adalah bahasa scripting general-purpose yang ringan, ditulis dengan go. geats punya variable, function, array, object, conditional, loop, serta standard library untuk math, filesystem, json, environment variable, dan http request.

## build

butuh go 1.23 atau lebih baru.

```sh
./build.sh
```

binary dibuat di `dist/geats`. geats tidak membutuhkan ffmpeg, freetype, clang, atau dependency native.

## jalankan program

```sh
./dist/geats examples/hello.gts
```

atau langsung dengan go:

```sh
go run ./cmd/geats examples/hello.gts
```

file source geats menggunakan ekstensi `.gts`.

## contoh

```geats
import std from "std:io";

function greet(name) {
    return "halo, " + name;
}

let names = ["rei", "hana"];
for i in 0..1 {
    std.io.print(greet(names[i]));
}
```

contoh lainnya tersedia di direktori [`examples`](examples).

## modules

module lokal dapat mengekspor variable/function, lalu nama yang dibutuhkan di-import secara eksplisit:

```geats
import std from "std:io";
import { add as sum } from "./math.gts";

std.io.print(sum(2, 3));
```

```geats
// math.gts
export function add(a, b) {
    return a + b;
}
```

path import relatif terhadap file yang meng-import; ekstensi `.gts` boleh dihilangkan. module dijalankan sekali per program dan hasil export-nya di-cache. nama yang tidak di-export bersifat private. import non-relative seperti nama package belum didukung; package manager/registry direncanakan terpisah. runtime menyediakan `ModuleResolver` agar kelak strategi resolusi package dapat ditambahkan tanpa mengubah syntax atau evaluator utama.

## standard library

fungsi standard library perlu di-import sebelum dipakai. module dapat digabung di namespace `std`:

```geats
import std from "std:io";
import std from "std:math";
import std from "std:HttpReq";
import std from "std:httpServer";

std.io.print("hasil:", std.math.sqrt(81));
let response = std.HttpReq("GET", "http://127.0.0.1:8080/");
```

module yang tersedia: `std:io`, `std:math`, `std:fs`, `std:path`, `std:json`, `std:env`, `std:time`, `std:os`, `std:HttpReq`, `std:httpServer`, dan gabungan HTTP `std:http`. akses filesystem melalui `std.fs.*`, path melalui `std.path.join`, JSON encode melalui `std.json.encode`, environment melalui `std.env.get`, waktu melalui `std.time.now`, dan fitur proses/sistem melalui `std.os.*`.

### proses dan sistem operasi

`std.os.run(program, args, options?)` menjalankan executable secara synchronous tanpa shell. `args` harus berupa array string; hasilnya object dengan `exitCode`, `stdout`, dan `stderr`. opsi yang tersedia adalah `cwd`. kegagalan menjalankan executable menghasilkan error, sedangkan exit code non-zero tetap dikembalikan di result.

```geats
import std from "std:io";
import std from "std:os";

let result = std.os.run("program", ["--version"]);
std.io.print(result.exitCode, result.stdout, result.stderr);
std.os.args();
std.os.cwd();
std.os.platform;
std.os.arch;
```

`std.os.chdir(path)` mengubah working directory proses geats.

### server HTTP lokal

`std.HttpServer(port, handler, host?)` memulai HTTP server secara asynchronous. host default-nya `127.0.0.1`; gunakan host lain secara eksplisit jika memang ingin menerima koneksi dari luar mesin. handler menerima object request (`method`, `path`, `rawQuery`, `query`, `headers`, `body`, `remoteAddr`) dan mengembalikan string atau response object. response object mendukung `status`, `headers`, dan `body`.

```geats
import std from "std:io";
import std from "std:httpServer";

function home(request) {
    return {
        "status": 200,
        "headers": { "content-type": "text/plain" },
        "body": "halo dari " + request.path
    };
}

let server = std.HttpServer(8080, home);
std.io.print("server jalan di http://" + server.address);
```

server menyediakan `address`, `port`, dan `close()`. kalau script selesai saat server masih aktif, proses tetap berjalan sampai `SIGINT`/`SIGTERM`, lalu server ditutup dengan graceful shutdown. ukuran request body dibatasi 1 MiB.
